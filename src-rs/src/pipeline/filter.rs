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
