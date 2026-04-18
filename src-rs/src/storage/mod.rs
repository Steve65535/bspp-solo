use crate::schema::MIGRATION_SQL;
use crate::types::{NativeTx, ContractTx, StorageVar, FilteredTxRef};
use anyhow::{Result, anyhow};
use dashmap::DashMap;
use sqlx::{postgres::PgPoolOptions, PgPool, Row};

pub struct DB {
    pool: PgPool,
    addr_cache: DashMap<String, i64>,
}

impl DB {
    pub async fn new(dsn: &str) -> Result<Self> {
        let pool = PgPoolOptions::new()
            .max_connections(20)
            .connect(dsn)
            .await?;
        
        pool.acquire().await?;
        
        Ok(DB {
            pool,
            addr_cache: DashMap::new(),
        })
    }
    
    pub async fn migrate(&self) -> Result<()> {
        sqlx::query(MIGRATION_SQL)
            .execute(&self.pool)
            .await?;
        Ok(())
    }
    
    pub async fn close(&self) {
        self.pool.close().await;
    }
    
    pub async fn get_or_create_address_id(&self, address: &str) -> Result<i64> {
        let addr = address.to_lowercase();
        
        if let Some(id) = self.addr_cache.get(&addr) {
            return Ok(*id);
        }
        
        let row = sqlx::query(
            r#"INSERT INTO address_map(address) VALUES($1)
               ON CONFLICT(address) DO UPDATE SET address = EXCLUDED.address
               RETURNING id"#,
        )
        .bind(&addr)
        .fetch_one(&self.pool)
        .await?;
        
        let id: i64 = row.get(0);
        self.addr_cache.insert(addr, id);
        Ok(id)
    }
    
    pub async fn insert_native_tx(&self, tx: &NativeTx) -> Result<()> {
        let from_id = self.get_or_create_address_id(&tx.from).await?;
        let to_id = if !tx.to.is_empty() {
            Some(self.get_or_create_address_id(&tx.to).await?)
        } else {
            None
        };
        
        sqlx::query(
            r#"INSERT INTO native_txs(hash, block_number, tx_index, from_id, to_id, value, gas, gas_price, nonce, tx_type, status, gas_used, timestamp)
               VALUES($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
               ON CONFLICT(hash) DO UPDATE SET status=EXCLUDED.status, gas_used=EXCLUDED.gas_used"#,
        )
        .bind(&tx.hash)
        .bind(tx.block_number as i64)
        .bind(tx.tx_index)
        .bind(from_id)
        .bind(to_id)
        .bind(&tx.value)
        .bind(tx.gas as i64)
        .bind(&tx.gas_price)
        .bind(tx.nonce as i64)
        .bind(tx.tx_type)
        .bind(tx.status as i16)
        .bind(tx.gas_used as i64)
        .bind(tx.timestamp as i64)
        .execute(&self.pool)
        .await?;
        
        Ok(())
    }
    
    pub async fn insert_contract_tx(&self, tx: &ContractTx) -> Result<()> {
        let from_id = self.get_or_create_address_id(&tx.from).await?;
        let contract_id = self.get_or_create_address_id(&tx.contract).await?;
        
        let decoded_json = tx.decoded_input.as_ref().map(|v| serde_json::to_value(v).unwrap());
        
        sqlx::query(
            r#"INSERT INTO contract_txs(hash, block_number, tx_index, from_id, contract_id, method_sig, input_data, decoded_input, value, gas, gas_price, nonce, tx_type, status, gas_used, timestamp)
               VALUES($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
               ON CONFLICT(hash) DO UPDATE SET status=EXCLUDED.status, gas_used=EXCLUDED.gas_used, decoded_input=EXCLUDED.decoded_input"#,
        )
        .bind(&tx.hash)
        .bind(tx.block_number as i64)
        .bind(tx.tx_index)
        .bind(from_id)
        .bind(contract_id)
        .bind(&tx.method_sig)
        .bind(&tx.input_data)
        .bind(decoded_json)
        .bind(&tx.value)
        .bind(tx.gas as i64)
        .bind(&tx.gas_price)
        .bind(tx.nonce as i64)
        .bind(tx.tx_type)
        .bind(tx.status as i16)
        .bind(tx.gas_used as i64)
        .bind(tx.timestamp as i64)
        .execute(&self.pool)
        .await?;
        
        Ok(())
    }
    
    pub async fn upsert_storage_var(&self, sv: &StorageVar) -> Result<()> {
        let contract_id = self.get_or_create_address_id(&sv.contract_addr).await?;
        
        sqlx::query(
            r#"INSERT INTO storage_vars(contract_id, variable_name, slot_key, value, block_number)
               VALUES($1, $2, $3, $4, $5)
               ON CONFLICT(contract_id, variable_name, slot_key)
               DO UPDATE SET value = EXCLUDED.value, block_number = EXCLUDED.block_number, updated_at = NOW()"#,
        )
        .bind(contract_id)
        .bind(&sv.variable_name)
        .bind(&sv.slot_key)
        .bind(&sv.value)
        .bind(sv.block_number as i64)
        .execute(&self.pool)
        .await?;
        
        Ok(())
    }
    
    pub async fn get_sync_cursor(&self) -> Result<(u64, String)> {
        let row = sqlx::query(
            r#"SELECT last_block, last_hash FROM sync_cursor WHERE id = 1"#,
        )
        .fetch_one(&self.pool)
        .await?;
        
        let last_block: i64 = row.get(0);
        let last_hash: String = row.get(1);
        
        Ok((last_block as u64, last_hash))
    }
    
    pub async fn update_sync_cursor(&self, block_number: u64, block_hash: &str) -> Result<()> {
        sqlx::query(
            r#"UPDATE sync_cursor SET last_block = $1, last_hash = $2, updated_at = NOW() WHERE id = 1"#,
        )
        .bind(block_number as i64)
        .bind(block_hash)
        .execute(&self.pool)
        .await?;
        
        Ok(())
    }
    
    pub async fn rollback_block(&self, block_number: u64) -> Result<()> {
        let mut tx = self.pool.begin().await?;
        
        for table in &["native_txs", "contract_txs", "storage_vars", "filtered_txs"] {
            let query = format!("DELETE FROM {} WHERE block_number = $1", table);
            sqlx::query(&query)
                .bind(block_number as i64)
                .execute(&mut *tx)
                .await?;
        }
        
        let cursor_block = if block_number > 0 { block_number - 1 } else { 0 };
        sqlx::query(
            r#"UPDATE sync_cursor SET last_block=$1, last_hash='', updated_at=NOW() WHERE id=1"#,
        )
        .bind(cursor_block as i64)
        .execute(&mut *tx)
        .await?;
        
        tx.commit().await?;
        Ok(())
    }
    
    pub async fn process_block_batch(
        &self,
        block_num: u64,
        block_hash: &str,
        native_txs: &[NativeTx],
        contract_txs: &[ContractTx],
        storage_vars: &[StorageVar],
        filtered_refs: &[FilteredTxRef],
    ) -> Result<()> {
        for ntx in native_txs {
            self.get_or_create_address_id(&ntx.from).await?;
            if !ntx.to.is_empty() {
                self.get_or_create_address_id(&ntx.to).await?;
            }
        }
        
        for ctx_tx in contract_txs {
            self.get_or_create_address_id(&ctx_tx.from).await?;
            self.get_or_create_address_id(&ctx_tx.contract).await?;
        }
        
        for sv in storage_vars {
            self.get_or_create_address_id(&sv.contract_addr).await?;
        }
        
        let mut tx = self.pool.begin().await?;
        
        for ntx in native_txs {
            let from_id = self.addr_cache.get(&ntx.from.to_lowercase())
                .ok_or_else(|| anyhow!("addr cache miss for from={}", ntx.from))?;
            let to_id = if !ntx.to.is_empty() {
                Some(*self.addr_cache.get(&ntx.to.to_lowercase())
                    .ok_or_else(|| anyhow!("addr cache miss for to={}", ntx.to))?)
            } else {
                None
            };
            
            sqlx::query(
                r#"INSERT INTO native_txs(hash,block_number,tx_index,from_id,to_id,value,gas,gas_price,nonce,tx_type,status,gas_used,timestamp)
                   VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
                   ON CONFLICT(hash) DO UPDATE SET status=EXCLUDED.status, gas_used=EXCLUDED.gas_used"#,
            )
            .bind(&ntx.hash)
            .bind(ntx.block_number as i64)
            .bind(ntx.tx_index)
            .bind(*from_id)
            .bind(to_id)
            .bind(&ntx.value)
            .bind(ntx.gas as i64)
            .bind(&ntx.gas_price)
            .bind(ntx.nonce as i64)
            .bind(ntx.tx_type)
            .bind(ntx.status as i16)
            .bind(ntx.gas_used as i64)
            .bind(ntx.timestamp as i64)
            .execute(&mut *tx)
            .await?;
        }
        
        for ctx_tx in contract_txs {
            let from_id = self.addr_cache.get(&ctx_tx.from.to_lowercase())
                .ok_or_else(|| anyhow!("addr cache miss for from={}", ctx_tx.from))?;
            let contract_id = self.addr_cache.get(&ctx_tx.contract.to_lowercase())
                .ok_or_else(|| anyhow!("addr cache miss for contract={}", ctx_tx.contract))?;
            
            let decoded_json = ctx_tx.decoded_input.as_ref().map(|v| serde_json::to_value(v).unwrap());
            
            sqlx::query(
                r#"INSERT INTO contract_txs(hash,block_number,tx_index,from_id,contract_id,method_sig,input_data,decoded_input,value,gas,gas_price,nonce,tx_type,status,gas_used,timestamp)
                   VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)
                   ON CONFLICT(hash) DO UPDATE SET status=EXCLUDED.status, gas_used=EXCLUDED.gas_used, decoded_input=EXCLUDED.decoded_input"#,
            )
            .bind(&ctx_tx.hash)
            .bind(ctx_tx.block_number as i64)
            .bind(ctx_tx.tx_index)
            .bind(*from_id)
            .bind(*contract_id)
            .bind(&ctx_tx.method_sig)
            .bind(&ctx_tx.input_data)
            .bind(decoded_json)
            .bind(&ctx_tx.value)
            .bind(ctx_tx.gas as i64)
            .bind(&ctx_tx.gas_price)
            .bind(ctx_tx.nonce as i64)
            .bind(ctx_tx.tx_type)
            .bind(ctx_tx.status as i16)
            .bind(ctx_tx.gas_used as i64)
            .bind(ctx_tx.timestamp as i64)
            .execute(&mut *tx)
            .await?;
        }
        
        for sv in storage_vars {
            let contract_id = self.addr_cache.get(&sv.contract_addr.to_lowercase())
                .ok_or_else(|| anyhow!("addr cache miss for storage var contract {}", sv.contract_addr))?;
            
            sqlx::query(
                r#"INSERT INTO storage_vars(contract_id,variable_name,slot_key,value,block_number)
                   VALUES($1,$2,$3,$4,$5)
                   ON CONFLICT(contract_id,variable_name,slot_key)
                   DO UPDATE SET value=EXCLUDED.value, block_number=EXCLUDED.block_number, updated_at=NOW()"#,
            )
            .bind(*contract_id)
            .bind(&sv.variable_name)
            .bind(&sv.slot_key)
            .bind(&sv.value)
            .bind(sv.block_number as i64)
            .execute(&mut *tx)
            .await?;
        }
        
        for r#ref in filtered_refs {
            sqlx::query(
                r#"INSERT INTO filtered_txs(hash,block_number,tx_type) VALUES($1,$2,$3) ON CONFLICT(hash) DO NOTHING"#,
            )
            .bind(&r#ref.hash)
            .bind(r#ref.block_number as i64)
            .bind(&r#ref.tx_type)
            .execute(&mut *tx)
            .await?;
        }
        
        sqlx::query(
            r#"UPDATE sync_cursor SET last_block=$1, last_hash=$2, updated_at=NOW() WHERE id=1"#,
        )
        .bind(block_num as i64)
        .bind(block_hash)
        .execute(&mut *tx)
        .await?;
        
        tx.commit().await?;
        Ok(())
    }
}
