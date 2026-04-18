use serde::{Deserialize, Serialize};

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct RawBlock {
    pub number: u64,
    pub hash: String,
    pub parent_hash: String,
    pub timestamp: u64,
    pub transactions: serde_json::Value,
}

impl Default for RawBlock {
    fn default() -> Self {
        RawBlock {
            number: 0,
            hash: String::new(),
            parent_hash: String::new(),
            timestamp: 0,
            transactions: serde_json::Value::Null,
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize, Default)]
pub struct AccessListEntry {
    pub address: String,
    #[serde(rename = "storageKeys")]
    pub storage_keys: Vec<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct RawTx {
    pub hash: String,
    pub from: String,
    pub to: Option<String>,
    pub value: String,
    pub input: String,
    pub gas: String,
    #[serde(rename = "gasPrice")]
    pub gas_price: String,
    pub nonce: String,
    #[serde(rename = "transactionIndex")]
    pub transaction_index: String,
    #[serde(default)]
    pub r#type: String,
    #[serde(rename = "blockNumber")]
    pub block_number: String,
    #[serde(default, rename = "accessList")]
    pub access_list: Vec<AccessListEntry>,
}

impl Default for RawTx {
    fn default() -> Self {
        RawTx {
            hash: String::new(),
            from: String::new(),
            to: None,
            value: String::new(),
            input: String::new(),
            gas: String::new(),
            gas_price: String::new(),
            nonce: String::new(),
            transaction_index: String::new(),
            r#type: String::new(),
            block_number: String::new(),
            access_list: Vec::new(),
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct NativeTx {
    pub hash: String,
    pub block_number: u64,
    pub tx_index: i32,
    pub from: String,
    pub to: String,
    pub value: String,
    pub gas: u64,
    pub gas_price: String,
    pub nonce: u64,
    pub tx_type: i32,
    pub status: i32,
    pub gas_used: u64,
    pub timestamp: u64,
}

impl Default for NativeTx {
    fn default() -> Self {
        NativeTx {
            hash: String::new(),
            block_number: 0,
            tx_index: 0,
            from: String::new(),
            to: String::new(),
            value: String::new(),
            gas: 0,
            gas_price: String::new(),
            nonce: 0,
            tx_type: 0,
            status: 0,
            gas_used: 0,
            timestamp: 0,
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct ContractTx {
    pub hash: String,
    pub block_number: u64,
    pub tx_index: i32,
    pub from: String,
    pub contract: String,
    pub method_sig: String,
    pub input_data: String,
    pub value: String,
    pub gas: u64,
    pub gas_price: String,
    pub nonce: u64,
    pub tx_type: i32,
    pub status: i32,
    pub gas_used: u64,
    pub timestamp: u64,
    pub access_list: Vec<AccessListEntry>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub decoded_input: Option<serde_json::Value>,
}

impl Default for ContractTx {
    fn default() -> Self {
        ContractTx {
            hash: String::new(),
            block_number: 0,
            tx_index: 0,
            from: String::new(),
            contract: String::new(),
            method_sig: String::new(),
            input_data: String::new(),
            value: String::new(),
            gas: 0,
            gas_price: String::new(),
            nonce: 0,
            tx_type: 0,
            status: 0,
            gas_used: 0,
            timestamp: 0,
            access_list: Vec::new(),
            decoded_input: None,
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize, Default)]
pub struct FilteredTxRef {
    pub hash: String,
    pub block_number: u64,
    pub tx_type: String,
}

#[derive(Debug, Clone, Serialize, Deserialize, Default)]
pub struct StorageVar {
    pub contract_addr: String,
    pub variable_name: String,
    pub slot_key: String,
    pub value: String,
    pub block_number: u64,
}

#[derive(Debug, Clone, Serialize, Deserialize, Default)]
pub struct TxReceipt {
    #[serde(rename = "transactionHash")]
    pub tx_hash: String,
    pub status: String,
    #[serde(rename = "gasUsed")]
    pub gas_used: String,
}

#[derive(Debug, Clone)]
pub struct BlockData {
    pub raw_block: RawBlock,
    pub native_txs: Vec<NativeTx>,
    pub contract_txs: Vec<ContractTx>,
    pub storage_vars: Vec<StorageVar>,
    pub filtered_refs: Vec<FilteredTxRef>,
}

impl RawTx {
    pub fn is_native_transfer(&self) -> bool {
        if self.to.is_none() {
            return false;
        }
        self.input.is_empty() || self.input == "0x"
    }
    
    pub fn extract_method_sig(&self) -> String {
        if self.input.len() < 10 {
            return String::new();
        }
        self.input[..10].to_string()
    }
}

pub fn parse_hex_u64(hex: &str) -> u64 {
    let hex = hex.trim_start_matches("0x");
    if hex.is_empty() {
        return 0;
    }
    u64::from_str_radix(hex, 16).unwrap_or(0)
}

pub fn parse_hex_i32(hex: &str) -> i32 {
    parse_hex_u64(hex) as i32
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn test_parse_hex_u64() {
        assert_eq!(parse_hex_u64("0x1"), 1);
        assert_eq!(parse_hex_u64("0x10"), 16);
        assert_eq!(parse_hex_u64("0x0"), 0);
        assert_eq!(parse_hex_u64(""), 0);
        assert_eq!(parse_hex_u64("1a"), 26);
    }

    #[test]
    fn test_parse_hex_i32() {
        assert_eq!(parse_hex_i32("0x1"), 1);
        assert_eq!(parse_hex_i32("0x0"), 0);
    }

    #[test]
    fn test_is_native_transfer() {
        let tx_without_input = RawTx {
            input: "0x".to_string(),
            to: Some("0xaddr".to_string()),
            ..Default::default()
        };
        assert!(tx_without_input.is_native_transfer());

        let tx_empty_input = RawTx {
            input: "".to_string(),
            to: Some("0xaddr".to_string()),
            ..Default::default()
        };
        assert!(tx_empty_input.is_native_transfer());

        let tx_with_input = RawTx {
            input: "0xa9059cbb".to_string(),
            to: Some("0xaddr".to_string()),
            ..Default::default()
        };
        assert!(!tx_with_input.is_native_transfer());

        let tx_contract_creation = RawTx {
            input: "0x".to_string(),
            to: None,
            ..Default::default()
        };
        assert!(!tx_contract_creation.is_native_transfer());
    }

    #[test]
    fn test_extract_method_sig() {
        let tx = RawTx {
            input: "0xa9059cbb000000000000".to_string(),
            ..Default::default()
        };
        assert_eq!(tx.extract_method_sig(), "0xa9059cbb");

        let tx_short_input = RawTx {
            input: "0x123456".to_string(),
            ..Default::default()
        };
        assert_eq!(tx_short_input.extract_method_sig(), "");

        let tx_empty = RawTx {
            input: "".to_string(),
            ..Default::default()
        };
        assert_eq!(tx_empty.extract_method_sig(), "");
    }

    #[test]
    fn test_default_rawtx() {
        let tx = RawTx::default();
        assert!(tx.from.is_empty());
        assert!(tx.to.is_none());
        assert!(tx.input.is_empty());
        assert!(tx.access_list.is_empty());
    }

    #[test]
    fn test_default_nativetx() {
        let tx = NativeTx::default();
        assert_eq!(tx.block_number, 0);
        assert_eq!(tx.gas, 0);
        assert_eq!(tx.status, 0);
    }

    #[test]
    fn test_default_contracttx() {
        let tx = ContractTx::default();
        assert!(tx.contract.is_empty());
        assert!(tx.method_sig.is_empty());
        assert!(tx.decoded_input.is_none());
    }
}