use crate::config::Config;
use crate::types::{NativeTx, ContractTx, RawTx};
use std::collections::HashSet;

pub struct TxFilter {
    enabled: bool,
    addresses: HashSet<String>,
    contracts: HashSet<String>,
    selectors: HashSet<String>,
}

impl TxFilter {
    pub fn new(cfg: &Config) -> Self {
        if cfg.mode != "filter" {
            return TxFilter {
                enabled: false,
                addresses: HashSet::new(),
                contracts: HashSet::new(),
                selectors: HashSet::new(),
            };
        }
        
        let mut addresses = HashSet::new();
        let mut contracts = HashSet::new();
        let mut selectors = HashSet::new();
        
        for a in &cfg.filter_addresses {
            addresses.insert(a.to_lowercase());
        }
        for c in &cfg.filter_contracts {
            contracts.insert(c.to_lowercase());
        }
        for s in &cfg.filter_selectors {
            selectors.insert(s.to_lowercase());
        }
        
        TxFilter {
            enabled: true,
            addresses,
            contracts,
            selectors,
        }
    }
    
    pub fn enabled(&self) -> bool {
        self.enabled
    }
    
    pub fn match_native(&self, tx: &NativeTx) -> bool {
        if !self.enabled {
            return false;
        }
        
        if !self.addresses.is_empty() {
            let from_match = self.addresses.contains(&tx.from.to_lowercase());
            let to_match = self.addresses.contains(&tx.to.to_lowercase());
            if !from_match && !to_match {
                return false;
            }
        }
        
        true
    }
    
    pub fn match_contract(&self, tx: &ContractTx) -> bool {
        if !self.enabled {
            return false;
        }
        
        if !self.addresses.is_empty() {
            let from_match = self.addresses.contains(&tx.from.to_lowercase());
            let contract_match = self.addresses.contains(&tx.contract.to_lowercase());
            if !from_match && !contract_match {
                return false;
            }
        }
        
        if !self.contracts.is_empty() {
            if !self.contracts.contains(&tx.contract.to_lowercase()) {
                return false;
            }
        }
        
        if !self.selectors.is_empty() {
            let sel = tx.method_sig.to_lowercase();
            if !self.selectors.contains(&sel) {
                return false;
            }
        }
        
        true
    }
    
    pub fn r#match(&self, tx: &RawTx) -> bool {
        if !self.enabled {
            return false;
        }
        
        if !self.addresses.is_empty() {
            let from_match = !tx.from.is_empty() && self.addresses.contains(&tx.from.to_lowercase());
            let to_match = tx.to.as_ref()
                .map(|to| self.addresses.contains(&to.to_lowercase()))
                .unwrap_or(false);
            if !from_match && !to_match {
                return false;
            }
        }
        
        if !self.contracts.is_empty() {
            match tx.to.as_ref() {
                Some(to) => {
                    if !self.contracts.contains(&to.to_lowercase()) {
                        return false;
                    }
                }
                None => return false,
            }
        }
        
        if !self.selectors.is_empty() {
            let input = tx.input.to_lowercase();
            if input.len() < 10 {
                return false;
            }
            if !self.selectors.contains(&input[..10]) {
                return false;
            }
        }
        
        true
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::config::Config;

    fn create_config(mode: &str, filter_addresses: Vec<&str>, filter_contracts: Vec<&str>, filter_selectors: Vec<&str>) -> Config {
        Config {
            rpc_url: "http://localhost:8545".to_string(),
            db_dsn: "postgres://x".to_string(),
            mode: mode.to_string(),
            filter_addresses: filter_addresses.iter().map(|s| s.to_string()).collect(),
            filter_contracts: filter_contracts.iter().map(|s| s.to_string()).collect(),
            filter_selectors: filter_selectors.iter().map(|s| s.to_string()).collect(),
            ..Default::default()
        }
    }

    #[test]
    fn test_tx_filter_all_mode() {
        let cfg = create_config("all", vec![], vec![], vec![]);
        let f = TxFilter::new(&cfg);
        assert!(!f.enabled());
    }

    #[test]
    fn test_tx_filter_match_address() {
        let cfg = create_config("filter", vec!["0xAAAA"], vec![], vec![]);
        let f = TxFilter::new(&cfg);

        let match_tx = RawTx {
            from: "0xaaaa".to_string(),
            to: Some("0xbbbb".to_string()),
            ..Default::default()
        };
        let no_match_tx = RawTx {
            from: "0xcccc".to_string(),
            to: Some("0xdddd".to_string()),
            ..Default::default()
        };

        assert!(f.r#match(&match_tx));
        assert!(!f.r#match(&no_match_tx));
    }

    #[test]
    fn test_tx_filter_match_selector() {
        let cfg = create_config("filter", vec![], vec![], vec!["0xa9059cbb"]);
        let f = TxFilter::new(&cfg);

        let match_tx = RawTx {
            input: "0xa9059cbb000000".to_string(),
            to: Some("0xcontract".to_string()),
            ..Default::default()
        };
        let no_match_tx = RawTx {
            input: "0xdeadbeef000000".to_string(),
            to: Some("0xcontract".to_string()),
            ..Default::default()
        };

        assert!(f.r#match(&match_tx));
        assert!(!f.r#match(&no_match_tx));
    }

    #[test]
    fn test_tx_filter_combined_and() {
        let cfg = create_config("filter", vec!["0xaaaa"], vec![], vec!["0xa9059cbb"]);
        let f = TxFilter::new(&cfg);

        let tx1 = RawTx {
            from: "0xaaaa".to_string(),
            input: "0xdeadbeef000000".to_string(),
            to: Some("0xcontract".to_string()),
            ..Default::default()
        };
        assert!(!f.r#match(&tx1), "should not match when selector does not match");

        let tx2 = RawTx {
            from: "0xcccc".to_string(),
            input: "0xa9059cbb000000".to_string(),
            to: Some("0xcontract".to_string()),
            ..Default::default()
        };
        assert!(!f.r#match(&tx2), "should not match when address does not match");

        let tx3 = RawTx {
            from: "0xaaaa".to_string(),
            input: "0xa9059cbb000000".to_string(),
            to: Some("0xcontract".to_string()),
            ..Default::default()
        };
        assert!(f.r#match(&tx3), "should match when both conditions satisfied");
    }

    #[test]
    fn test_tx_filter_match_contract() {
        let contract_addr = "0x7a250d5630b4cf539739df2c5dacb4c659f2488d";
        let cfg = create_config("filter", vec![], vec![contract_addr], vec![]);
        let f = TxFilter::new(&cfg);

        let match_tx = ContractTx {
            contract: contract_addr.to_string(),
            method_sig: "0xabc".to_string(),
            ..Default::default()
        };
        let no_match_tx = ContractTx {
            contract: "0xother".to_string(),
            method_sig: "0xabc".to_string(),
            ..Default::default()
        };

        assert!(f.match_contract(&match_tx));
        assert!(!f.match_contract(&no_match_tx));
    }

    #[test]
    fn test_tx_filter_case_insensitive() {
        let cfg = create_config("filter", vec!["0xAAAA"], vec![], vec![]);
        let f = TxFilter::new(&cfg);

        let tx_lower = RawTx {
            from: "0xaaaa".to_string(),
            to: Some("0xbbbb".to_string()),
            ..Default::default()
        };
        let tx_upper = RawTx {
            from: "0xAAAA".to_string(),
            to: Some("0xbbbb".to_string()),
            ..Default::default()
        };

        assert!(f.r#match(&tx_lower));
        assert!(f.r#match(&tx_upper));
    }

    #[test]
    fn test_tx_filter_to_address_match() {
        let cfg = create_config("filter", vec!["0xbbbb"], vec![], vec![]);
        let f = TxFilter::new(&cfg);

        let tx = RawTx {
            from: "0xaaaa".to_string(),
            to: Some("0xbbbb".to_string()),
            ..Default::default()
        };

        assert!(f.r#match(&tx));
    }

    #[test]
    fn test_tx_filter_contracts_no_to() {
        let cfg = create_config("filter", vec![], vec!["0xcontract"], vec![]);
        let f = TxFilter::new(&cfg);

        let tx = RawTx {
            from: "0xaaaa".to_string(),
            to: None,
            ..Default::default()
        };

        assert!(!f.r#match(&tx), "should not match when to is None and contracts filter is set");
    }

    #[test]
    fn test_tx_filter_selectors_too_short() {
        let cfg = create_config("filter", vec![], vec![], vec!["0xa9059cbb"]);
        let f = TxFilter::new(&cfg);

        let tx = RawTx {
            input: "0x123456".to_string(),
            to: Some("0xcontract".to_string()),
            ..Default::default()
        };

        assert!(!f.r#match(&tx), "should not match when input is too short");
    }

    #[test]
    fn test_match_native_tx() {
        let cfg = create_config("filter", vec!["0xaaaa"], vec![], vec![]);
        let f = TxFilter::new(&cfg);

        let match_tx = NativeTx {
            from: "0xaaaa".to_string(),
            to: "0xbbbb".to_string(),
            ..Default::default()
        };
        let no_match_tx = NativeTx {
            from: "0xcccc".to_string(),
            to: "0xdddd".to_string(),
            ..Default::default()
        };

        assert!(f.match_native(&match_tx));
        assert!(!f.match_native(&no_match_tx));
    }

    #[test]
    fn test_filter_disabled_all_match_returns_false() {
        let cfg = create_config("all", vec!["0xaaaa"], vec![], vec![]);
        let f = TxFilter::new(&cfg);

        let tx = RawTx {
            from: "0xaaaa".to_string(),
            to: Some("0xbbbb".to_string()),
            ..Default::default()
        };

        assert!(!f.enabled());
        assert!(!f.r#match(&tx));
    }
}
