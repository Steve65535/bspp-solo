use serde::{Deserialize, Serialize};
use thiserror::Error;
use std::path::Path;

#[derive(Debug, Error)]
pub enum ConfigError {
    #[error("IO error: {0}")]
    Io(#[from] std::io::Error),
    #[error("JSON parse error: {0}")]
    Json(#[from] serde_json::Error),
    #[error("rpc_url is required")]
    RpcUrlRequired,
    #[error("db_dsn is required")]
    DbDsnRequired,
    #[error("worker_count must be > 0")]
    WorkerCountInvalid,
    #[error("batch_size must be > 0")]
    BatchSizeInvalid,
    #[error("mode must be \"all\" or \"filter\", got {0}")]
    InvalidMode(String),
    #[error("filter mode requires at least one filter condition")]
    FilterModeNoConditions,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct Config {
    #[serde(rename = "rpc_url")]
    pub rpc_url: String,
    #[serde(rename = "db_dsn")]
    pub db_dsn: String,
    #[serde(rename = "start_block", default)]
    pub start_block: u64,
    #[serde(rename = "worker_count", default = "default_worker_count")]
    pub worker_count: i32,
    #[serde(rename = "batch_size", default = "default_batch_size")]
    pub batch_size: i32,
    #[serde(default = "default_mode")]
    pub mode: String,
    #[serde(rename = "filter_addresses", default)]
    pub filter_addresses: Vec<String>,
    #[serde(rename = "filter_contracts", default)]
    pub filter_contracts: Vec<String>,
    #[serde(rename = "filter_selectors", default)]
    pub filter_selectors: Vec<String>,
}

fn default_worker_count() -> i32 { 4 }
fn default_batch_size() -> i32 { 10 }
fn default_mode() -> String { "all".to_string() }

impl Default for Config {
    fn default() -> Self {
        Config {
            rpc_url: String::new(),
            db_dsn: String::new(),
            start_block: 0,
            worker_count: default_worker_count(),
            batch_size: default_batch_size(),
            mode: default_mode(),
            filter_addresses: Vec::new(),
            filter_contracts: Vec::new(),
            filter_selectors: Vec::new(),
        }
    }
}

impl Config {
    pub fn load_from_file<P: AsRef<Path>>(path: P) -> Result<Self, ConfigError> {
        let data = std::fs::read_to_string(path)?;
        let mut cfg: Config = serde_json::from_str(&data)?;
        
        if cfg.worker_count == 0 {
            cfg.worker_count = default_worker_count();
        }
        if cfg.batch_size == 0 {
            cfg.batch_size = default_batch_size();
        }
        if cfg.mode.is_empty() {
            cfg.mode = default_mode();
        }
        
        cfg.validate()?;
        Ok(cfg)
    }
    
    pub fn validate(&self) -> Result<(), ConfigError> {
        if self.rpc_url.is_empty() {
            return Err(ConfigError::RpcUrlRequired);
        }
        if self.db_dsn.is_empty() {
            return Err(ConfigError::DbDsnRequired);
        }
        if self.worker_count <= 0 {
            return Err(ConfigError::WorkerCountInvalid);
        }
        if self.batch_size <= 0 {
            return Err(ConfigError::BatchSizeInvalid);
        }
        if self.mode != "all" && self.mode != "filter" {
            return Err(ConfigError::InvalidMode(self.mode.clone()));
        }
        if self.mode == "filter" 
            && self.filter_addresses.is_empty() 
            && self.filter_contracts.is_empty() 
            && self.filter_selectors.is_empty() {
            return Err(ConfigError::FilterModeNoConditions);
        }
        Ok(())
    }
}
