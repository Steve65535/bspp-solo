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
    #[serde(rename = "rpc_url", default)]
    pub rpc_url: String,
    #[serde(rename = "db_dsn", default)]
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
        let cfg: Config = serde_json::from_str(&data)?;
        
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

#[cfg(test)]
mod tests {
    use super::*;
    use std::fs::File;
    use std::io::Write;
    use tempfile::TempDir;

    fn write_config(content: &str) -> (TempDir, std::path::PathBuf) {
        let dir = TempDir::new().unwrap();
        let path = dir.path().join("config.json");
        let mut f = File::create(&path).unwrap();
        f.write_all(content.as_bytes()).unwrap();
        (dir, path)
    }

    #[test]
    fn test_load_from_file_valid() {
        let (_dir, path) = write_config(r#"{
            "rpc_url": "http://localhost:8545",
            "db_dsn": "postgres://user:pass@localhost/db",
            "worker_count": 2,
            "batch_size": 5
        }"#);
        
        let cfg = Config::load_from_file(path).unwrap();
        assert_eq!(cfg.mode, "all");
        assert_eq!(cfg.rpc_url, "http://localhost:8545");
        assert_eq!(cfg.worker_count, 2);
        assert_eq!(cfg.batch_size, 5);
    }

    #[test]
    fn test_load_from_file_missing_rpc_url() {
        let (_dir, path) = write_config(r#"{
            "db_dsn": "postgres://x",
            "worker_count": 1,
            "batch_size": 1
        }"#);
        
        let result = Config::load_from_file(path);
        assert!(matches!(result, Err(ConfigError::RpcUrlRequired)));
    }

    #[test]
    fn test_load_from_file_missing_db_dsn() {
        let (_dir, path) = write_config(r#"{
            "rpc_url": "http://localhost:8545",
            "worker_count": 1,
            "batch_size": 1
        }"#);
        
        let result = Config::load_from_file(path);
        assert!(matches!(result, Err(ConfigError::DbDsnRequired)));
    }

    #[test]
    fn test_load_from_file_zero_worker_count() {
        let (_dir, path) = write_config(r#"{
            "rpc_url": "http://localhost:8545",
            "db_dsn": "postgres://x",
            "worker_count": 0,
            "batch_size": 5
        }"#);
        
        let result = Config::load_from_file(path);
        assert!(matches!(result, Err(ConfigError::WorkerCountInvalid)));
    }

    #[test]
    fn test_load_from_file_zero_batch_size() {
        let (_dir, path) = write_config(r#"{
            "rpc_url": "http://localhost:8545",
            "db_dsn": "postgres://x",
            "worker_count": 2,
            "batch_size": 0
        }"#);
        
        let result = Config::load_from_file(path);
        assert!(matches!(result, Err(ConfigError::BatchSizeInvalid)));
    }

    #[test]
    fn test_load_from_file_invalid_mode() {
        let (_dir, path) = write_config(r#"{
            "rpc_url": "http://localhost:8545",
            "db_dsn": "postgres://x",
            "worker_count": 2,
            "batch_size": 5,
            "mode": "invalid"
        }"#);
        
        let result = Config::load_from_file(path);
        assert!(matches!(result, Err(ConfigError::InvalidMode(_))));
    }

    #[test]
    fn test_load_from_file_filter_mode_no_conditions() {
        let (_dir, path) = write_config(r#"{
            "rpc_url": "http://localhost:8545",
            "db_dsn": "postgres://x",
            "worker_count": 2,
            "batch_size": 5,
            "mode": "filter"
        }"#);
        
        let result = Config::load_from_file(path);
        assert!(matches!(result, Err(ConfigError::FilterModeNoConditions)));
    }

    #[test]
    fn test_load_from_file_filter_mode_with_conditions() {
        let (_dir, path) = write_config(r#"{
            "rpc_url": "http://localhost:8545",
            "db_dsn": "postgres://x",
            "worker_count": 2,
            "batch_size": 5,
            "mode": "filter",
            "filter_addresses": ["0xAAAA"]
        }"#);
        
        let cfg = Config::load_from_file(path).unwrap();
        assert_eq!(cfg.mode, "filter");
        assert_eq!(cfg.filter_addresses, vec!["0xAAAA"]);
    }

    #[test]
    fn test_default_values() {
        let (_dir, path) = write_config(r#"{
            "rpc_url": "http://localhost:8545",
            "db_dsn": "postgres://x"
        }"#);
        
        let cfg = Config::load_from_file(path).unwrap();
        assert_eq!(cfg.worker_count, 4);
        assert_eq!(cfg.batch_size, 10);
        assert_eq!(cfg.mode, "all");
        assert_eq!(cfg.start_block, 0);
    }

    #[test]
    fn test_validate_negative_worker_count() {
        let cfg = Config {
            rpc_url: "http://x".to_string(),
            db_dsn: "postgres://x".to_string(),
            worker_count: -1,
            batch_size: 1,
            ..Default::default()
        };
        
        let result = cfg.validate();
        assert!(matches!(result, Err(ConfigError::WorkerCountInvalid)));
    }

    #[test]
    fn test_validate_negative_batch_size() {
        let cfg = Config {
            rpc_url: "http://x".to_string(),
            db_dsn: "postgres://x".to_string(),
            worker_count: 1,
            batch_size: -1,
            ..Default::default()
        };
        
        let result = cfg.validate();
        assert!(matches!(result, Err(ConfigError::BatchSizeInvalid)));
    }
}
