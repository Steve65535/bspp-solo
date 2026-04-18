use crate::types::{RawBlock, TxReceipt, parse_hex_u64};
use anyhow::{Result, anyhow};
use async_trait::async_trait;
use reqwest::Client;
use serde::{Deserialize, Serialize};
use std::sync::Arc;
use std::time::Duration;

#[async_trait]
pub trait BlockSource: Send + Sync {
    async fn block_by_number(&self, number: u64) -> Result<RawBlock>;
    async fn latest_block_number(&self) -> Result<u64>;
    async fn get_block_receipts(&self, block_number: u64) -> Result<std::collections::HashMap<String, TxReceipt>>;
}

#[derive(Debug, Clone)]
pub struct RPCSource {
    url: String,
    client: Arc<Client>,
}

#[derive(Debug, Serialize)]
struct RpcRequest {
    jsonrpc: String,
    method: String,
    params: Vec<serde_json::Value>,
    id: i32,
}

#[derive(Debug, Deserialize)]
struct RpcResponse {
    #[allow(dead_code)]
    jsonrpc: String,
    #[allow(dead_code)]
    id: i32,
    result: Option<serde_json::Value>,
    error: Option<RpcError>,
}

#[derive(Debug, Deserialize)]
struct RpcError {
    code: i32,
    message: String,
}

impl RPCSource {
    pub fn new(url: String) -> Self {
        let client = Client::builder()
            .timeout(Duration::from_secs(60))
            .pool_max_idle_per_host(20)
            .build()
            .expect("Failed to create HTTP client");
        
        RPCSource {
            url,
            client: Arc::new(client),
        }
    }
    
    pub fn with_client(url: String, client: Client) -> Self {
        RPCSource {
            url,
            client: Arc::new(client),
        }
    }
    
    async fn call_rpc(&self, method: &str, params: Vec<serde_json::Value>) -> Result<serde_json::Value> {
        let request = RpcRequest {
            jsonrpc: "2.0".to_string(),
            method: method.to_string(),
            params,
            id: 1,
        };
        
        let response: RpcResponse = self.client
            .post(&self.url)
            .json(&request)
            .send()
            .await?
            .json()
            .await?;
        
        if let Some(error) = response.error {
            return Err(anyhow!("RPC error: {} {}", error.code, error.message));
        }
        
        response.result.ok_or_else(|| anyhow!("No result in RPC response"))
    }
}

#[async_trait]
impl BlockSource for RPCSource {
    async fn block_by_number(&self, number: u64) -> Result<RawBlock> {
        let hex_num = format!("0x{:x}", number);
        
        let result = self.call_rpc(
            "eth_getBlockByNumber",
            vec![serde_json::json!(hex_num), serde_json::json!(true)]
        ).await?;
        
        #[derive(Debug, Deserialize)]
        struct BlockResult {
            number: String,
            hash: String,
            #[serde(rename = "parentHash")]
            parent_hash: String,
            timestamp: String,
            transactions: serde_json::Value,
        }
        
        let blk: BlockResult = serde_json::from_value(result)?;
        
        let num = parse_hex_u64(&blk.number);
        let ts = parse_hex_u64(&blk.timestamp);
        
        Ok(RawBlock {
            number: num,
            hash: blk.hash,
            parent_hash: blk.parent_hash,
            timestamp: ts,
            transactions: blk.transactions,
        })
    }
    
    async fn latest_block_number(&self) -> Result<u64> {
        let result = self.call_rpc("eth_blockNumber", vec![]).await?;
        
        let hex_str: String = serde_json::from_value(result)?;
        Ok(parse_hex_u64(&hex_str))
    }
    
    async fn get_block_receipts(&self, block_number: u64) -> Result<std::collections::HashMap<String, TxReceipt>> {
        let hex_num = format!("0x{:x}", block_number);
        
        let result = self.call_rpc(
            "eth_getBlockReceipts",
            vec![serde_json::json!(hex_num)]
        ).await?;
        
        let receipts: Vec<TxReceipt> = serde_json::from_value(result)?;
        
        let mut result_map = std::collections::HashMap::new();
        for receipt in receipts {
            result_map.insert(receipt.tx_hash.to_lowercase(), receipt);
        }
        
        Ok(result_map)
    }
}
