use crate::config::Config;
use crate::decoder::{self, ABIRegistry};
use crate::ingest::BlockSource;
use crate::pipeline::filter::TxFilter;
use crate::state::Tracker;
use crate::storage::DB;
use crate::types::{FilteredTxRef, StorageVar, parse_hex_i32, parse_hex_u64};
use anyhow::{Result, anyhow};
use std::sync::Arc;
use std::time::Duration;
use tokio::sync::Semaphore;
use tokio::time::sleep;
use tracing::{info, warn, error};

pub struct Orchestrator {
    source: Arc<dyn BlockSource>,
    db: Arc<DB>,
    tracker: Option<Arc<Tracker>>,
    registry: Option<Arc<ABIRegistry>>,
    worker_count: usize,
    batch_size: usize,
    filter: TxFilter,
}

impl Orchestrator {
    pub fn new(
        source: Arc<dyn BlockSource>,
        db: Arc<DB>,
        tracker: Option<Arc<Tracker>>,
        registry: Option<Arc<ABIRegistry>>,
        cfg: &Config,
    ) -> Self {
        Orchestrator {
            source,
            db,
            tracker,
            registry,
            worker_count: cfg.worker_count as usize,
            batch_size: cfg.batch_size as usize,
            filter: TxFilter::new(cfg),
        }
    }
    
    pub async fn run(&self, start_block: u64) -> Result<()> {
        let (cursor, last_hash) = match self.db.get_sync_cursor().await {
            Ok((c, h)) => (c, h),
            Err(e) => {
                warn!("Could not read sync cursor, starting from config: {}", e);
                (start_block, String::new())
            }
        };
        
        let mut current = if cursor > start_block {
            cursor + 1
        } else {
            start_block
        };
        let mut current_hash = last_hash;
        
        info!("Pipeline starting from block {}", current);
        
        loop {
            let latest = match self.source.latest_block_number().await {
                Ok(l) => l,
                Err(e) => {
                    error!("Failed to get latest block: {}, retrying in 5s...", e);
                    sleep(Duration::from_secs(5)).await;
                    continue;
                }
            };
            
            if current > latest {
                info!("Caught up to block {}, waiting for new blocks...", latest);
                sleep(Duration::from_secs(3)).await;
                continue;
            }
            
            let end = current + self.batch_size as u64 - 1;
            let end = if end > latest { latest } else { end };
            
            info!("Processing blocks {} ~ {} (latest: {})", current, end, latest);
            
            let blocks = match self.fetch_blocks(current, end).await {
                Ok(b) => b,
                Err(e) => {
                    error!("Fetch error: {}, retrying in 3s...", e);
                    sleep(Duration::from_secs(3)).await;
                    continue;
                }
            };
            
            for blk in blocks {
                let trimmed_hash = current_hash.trim();
                if !trimmed_hash.is_empty() && blk.parent_hash != trimmed_hash {
                    warn!(
                        "Reorg detected at block {}: expected parent {}..., got {}...",
                        blk.number,
                        &current_hash[..std::cmp::min(10, current_hash.len())],
                        &blk.parent_hash[..std::cmp::min(10, blk.parent_hash.len())]
                    );
                    
                    let prev_block = blk.number - 1;
                    if let Err(e) = self.db.rollback_block(prev_block).await {
                        warn!("Warning: rollback block {}: {}", prev_block, e);
                    }
                    
                    info!("Rolled back block {}, re-fetching...", prev_block);
                    current = prev_block;
                    current_hash = String::new();
                    break;
                }
                
                if let Err(e) = self.process_block(&blk).await {
                    error!("Process block {} error: {}", blk.number, e);
                    return Err(e);
                }
                
                current_hash = blk.hash.clone();
                current = blk.number + 1;
            }
        }
    }
    
    async fn fetch_blocks(&self, from: u64, to: u64) -> Result<Vec<crate::types::RawBlock>> {
        let count = (to - from + 1) as usize;
        let semaphore = Arc::new(Semaphore::new(self.worker_count));
        let mut handles = Vec::with_capacity(count);
        
        for i in 0..count {
            let block_num = from + i as u64;
            let source = self.source.clone();
            let sem = semaphore.clone();
            
            let handle = tokio::spawn(async move {
                let _permit = sem.acquire().await?;
                source.block_by_number(block_num).await
            });
            handles.push(handle);
        }
        
        let mut blocks = Vec::with_capacity(count);
        for handle in handles {
            blocks.push(handle.await??);
        }
        
        Ok(blocks)
    }
    
    async fn process_block(&self, blk: &crate::types::RawBlock) -> Result<()> {
        use std::time::Instant;
        let block_start = Instant::now();
        
        if blk.transactions.is_null() || blk.transactions.as_array().map_or(true, |a| a.is_empty()) {
            return Ok(());
        }
        
        let (mut native_txs, mut contract_txs) = decoder::decode_block_txs(
            &blk.transactions,
            blk.number,
            blk.timestamp,
        )?;
        
        let t_receipt = Instant::now();
        let receipts = self.source.get_block_receipts(blk.number).await
            .map_err(|e| anyhow!("get receipts for block {}: {}", blk.number, e))?;
        let receipt_dur = t_receipt.elapsed();
        
        for tx in &mut native_txs {
            if let Some(r) = receipts.get(&tx.hash.to_lowercase()) {
                tx.status = parse_hex_i32(&r.status);
                tx.gas_used = parse_hex_u64(&r.gas_used);
            }
        }
        for tx in &mut contract_txs {
            if let Some(r) = receipts.get(&tx.hash.to_lowercase()) {
                tx.status = parse_hex_i32(&r.status);
                tx.gas_used = parse_hex_u64(&r.gas_used);
            }
        }
        
        let t_decode = Instant::now();
        let mut decoded_count = 0;
        if let Some(registry) = &self.registry {
            for tx in &mut contract_txs {
                if !tx.input_data.is_empty() {
                    if let Some(result) = decoder::decode_input(registry, &tx.input_data) {
                        tx.decoded_input = Some(result);
                        decoded_count += 1;
                    }
                }
            }
        }
        let decode_dur = t_decode.elapsed();
        
        let t_write = Instant::now();
        let mut storage_vars: Vec<StorageVar> = Vec::new();
        let mut filtered_refs: Vec<FilteredTxRef> = Vec::new();
        
        if self.filter.enabled() {
            for tx in &native_txs {
                if self.filter.match_native(tx) {
                    filtered_refs.push(FilteredTxRef {
                        hash: tx.hash.clone(),
                        block_number: tx.block_number,
                        tx_type: "native".to_string(),
                    });
                }
            }
            for tx in &contract_txs {
                if self.filter.match_contract(tx) {
                    filtered_refs.push(FilteredTxRef {
                        hash: tx.hash.clone(),
                        block_number: tx.block_number,
                        tx_type: "contract".to_string(),
                    });
                }
            }
        }
        
        if let Some(tracker) = &self.tracker {
            for tx in &contract_txs {
                if !tx.access_list.is_empty() {
                    match tracker.track_from_access_list(&tx.access_list, blk.number).await {
                        Ok(vars) => storage_vars.extend(vars),
                        Err(e) => warn!("Warning: track accessList for tx {}: {}", tx.hash, e),
                    }
                }
            }
        }
        
        self.db.process_block_batch(
            blk.number,
            &blk.hash,
            &native_txs,
            &contract_txs,
            &storage_vars,
            &filtered_refs,
        ).await?;
        
        let write_dur = t_write.elapsed();
        
        let total_txs = native_txs.len() + contract_txs.len();
        info!(
            "Block #{} | receipt: {:?} | decode: {:?} | db_batch: {:?} ({} stmts) | native: {} | contract: {}({} decoded) | total: {:?}",
            blk.number,
            receipt_dur,
            decode_dur,
            write_dur,
            total_txs + storage_vars.len() + 1,
            native_txs.len(),
            contract_txs.len(),
            decoded_count,
            block_start.elapsed()
        );
        
        Ok(())
    }
    
    pub async fn process_local_file(&self, file_path: &str) -> Result<()> {
        use tokio::fs;
        let data = fs::read_to_string(file_path).await?;
        
        let blk: crate::types::RawBlock = serde_json::from_str(&data)?;
        self.process_block(&blk).await
    }
}
