use crate::storage::DB;
use crate::types::{AccessListEntry, StorageVar};
use anyhow::{Result, anyhow};
use reqwest::Client;
use serde::{Deserialize, Serialize};
use std::collections::HashMap;
use std::sync::Arc;

pub struct Tracker {
    rpc_url: String,
    client: Arc<Client>,
    db: Arc<DB>,
    watches: HashMap<String, Vec<WatchedVar>>,
}

#[derive(Debug, Clone)]
pub struct WatchedVar {
    pub variable_name: String,
    pub slot_keys: Vec<String>,
}

impl Tracker {
    pub fn new(rpc_url: String, client: Client, db: Arc<DB>) -> Self {
        Tracker {
            rpc_url,
            client: Arc::new(client),
            db,
            watches: HashMap::new(),
        }
    }
    
    pub fn watch(&mut self, contract_addr: String, vars: Vec<WatchedVar>) {
        self.watches.insert(contract_addr.to_lowercase(), vars);
    }
    
    pub async fn sync_at_block(&self, block_number: u64) -> Result<()> {
        let block_hex = format!("0x{:x}", block_number);
        
        for (contract, vars) in &self.watches {
            for wv in vars {
                for slot_key in &wv.slot_keys {
                    let value = self.get_storage_at(contract, slot_key, &block_hex).await?;
                    
                    let sv = StorageVar {
                        contract_addr: contract.clone(),
                        variable_name: wv.variable_name.clone(),
                        slot_key: slot_key.clone(),
                        value,
                        block_number,
                    };
                    
                    self.db.upsert_storage_var(&sv).await?;
                }
            }
        }
        
        Ok(())
    }
    
    pub async fn track_from_access_list(
        &self,
        access_list: &[AccessListEntry],
        block_number: u64,
    ) -> Result<Vec<StorageVar>> {
        let block_hex = format!("0x{:x}", block_number);
        let mut vars = Vec::new();
        
        for entry in access_list {
            let addr = entry.address.to_lowercase();
            for key in &entry.storage_keys {
                let value = self.get_storage_at(&addr, key, &block_hex).await?;
                vars.push(StorageVar {
                    contract_addr: addr.clone(),
                    variable_name: "slot".to_string(),
                    slot_key: key.clone(),
                    value,
                    block_number,
                });
            }
        }
        
        Ok(vars)
    }
    
    async fn get_storage_at(&self, addr: &str, slot: &str, block_tag: &str) -> Result<String> {
        #[derive(Debug, Serialize)]
        struct RpcRequest {
            jsonrpc: String,
            id: i32,
            method: String,
            params: Vec<serde_json::Value>,
        }
        
        #[derive(Debug, Deserialize)]
        struct RpcResponse {
            result: Option<String>,
            error: Option<RpcError>,
        }
        
        #[derive(Debug, Deserialize)]
        struct RpcError {
            code: i32,
            message: String,
        }
        
        let request = RpcRequest {
            jsonrpc: "2.0".to_string(),
            id: 1,
            method: "eth_getStorageAt".to_string(),
            params: vec![
                serde_json::json!(addr),
                serde_json::json!(slot),
                serde_json::json!(block_tag),
            ],
        };
        
        let response: RpcResponse = self.client
            .post(&self.rpc_url)
            .json(&request)
            .send()
            .await?
            .json()
            .await?;
        
        if let Some(error) = response.error {
            return Err(anyhow!("RPC error {}: {}", error.code, error.message));
        }
        
        response.result.ok_or_else(|| anyhow!("No result in eth_getStorageAt response"))
    }
}
