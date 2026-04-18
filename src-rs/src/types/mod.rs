use serde::{Deserialize, Serialize};

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct RawBlock {
    pub number: u64,
    pub hash: String,
    pub parent_hash: String,
    pub timestamp: u64,
    pub transactions: serde_json::Value,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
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

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct FilteredTxRef {
    pub hash: String,
    pub block_number: u64,
    pub tx_type: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct StorageVar {
    pub contract_addr: String,
    pub variable_name: String,
    pub slot_key: String,
    pub value: String,
    pub block_number: u64,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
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
