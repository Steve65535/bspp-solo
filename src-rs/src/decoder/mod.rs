use crate::types::{RawTx, NativeTx, ContractTx, parse_hex_u64, parse_hex_i32};
use anyhow::Result;
use serde::Deserialize;
use serde_json::Value;
use std::collections::HashMap;
use std::fs;
use std::path::Path;

pub struct ABIRegistry {
    methods: HashMap<String, ABIMethod>,
}

#[derive(Debug, Clone)]
pub struct ABIMethod {
    pub name: String,
    pub inputs: Vec<ABIParam>,
    pub outputs: Vec<ABIParam>,
    pub state_mutability: Option<String>,
}

#[derive(Debug, Clone)]
pub struct ABIParam {
    pub name: String,
    pub r#type: String,
    pub internal_type: Option<String>,
}

#[derive(Debug, Deserialize)]
struct ABIEntry {
    #[serde(rename = "type")]
    pub entry_type: Option<String>,
    pub name: Option<String>,
    pub inputs: Option<Vec<ABIEntryParam>>,
    pub outputs: Option<Vec<ABIEntryParam>>,
    #[serde(rename = "stateMutability")]
    pub state_mutability: Option<String>,
}

#[derive(Debug, Deserialize)]
struct ABIEntryParam {
    pub name: String,
    #[serde(rename = "type")]
    pub param_type: String,
    #[serde(rename = "internalType")]
    pub internal_type: Option<String>,
}

impl ABIRegistry {
    pub fn new() -> Self {
        ABIRegistry {
            methods: HashMap::new(),
        }
    }
    
    pub fn load_dir<P: AsRef<Path>>(&mut self, dir: P) -> Result<()> {
        let entries = fs::read_dir(dir)?;
        
        for entry in entries {
            let entry = entry?;
            let path = entry.path();
            
            if path.is_dir() {
                continue;
            }
            
            if let Some(ext) = path.extension() {
                if ext == "json" {
                    self.load_file(&path)?;
                }
            }
        }
        
        Ok(())
    }
    
    pub fn load_file<P: AsRef<Path>>(&mut self, path: P) -> Result<()> {
        let data = fs::read_to_string(path)?;
        self.register_abi(&data)
    }
    
    pub fn register_abi(&mut self, abi_json: &str) -> Result<()> {
        let entries: Vec<ABIEntry> = serde_json::from_str(abi_json)?;
        
        for entry in entries {
            if entry.entry_type.as_deref() == Some("function") || entry.entry_type.is_none() {
                if let Some(name) = &entry.name {
                    let method = ABIMethod {
                        name: name.clone(),
                        inputs: entry.inputs.unwrap_or_default().into_iter().map(|p| ABIParam {
                            name: p.name,
                            r#type: p.param_type,
                            internal_type: p.internal_type,
                        }).collect(),
                        outputs: entry.outputs.unwrap_or_default().into_iter().map(|p| ABIParam {
                            name: p.name,
                            r#type: p.param_type,
                            internal_type: p.internal_type,
                        }).collect(),
                        state_mutability: entry.state_mutability,
                    };
                    
                    let selector = compute_selector(name, &method.inputs);
                    self.methods.insert(selector, method);
                }
            }
        }
        
        Ok(())
    }
    
    pub fn lookup(&self, selector: &str) -> Option<&ABIMethod> {
        let selector = selector.trim_start_matches("0x").to_lowercase();
        self.methods.get(&selector)
    }
    
    pub fn method_count(&self) -> usize {
        self.methods.len()
    }
}

fn compute_selector(name: &str, inputs: &[ABIParam]) -> String {
    let types: Vec<String> = inputs.iter().map(|p| p.r#type.clone()).collect();
    let sig = format!("{}({})", name, types.join(","));
    
    use sha3::{Digest, Keccak256};
    let mut hasher = Keccak256::new();
    hasher.update(sig.as_bytes());
    let result = hasher.finalize();
    
    hex::encode(&result[..4])
}

pub fn decode_block_txs(
    raw_txs_json: &Value,
    block_number: u64,
    timestamp: u64,
) -> Result<(Vec<NativeTx>, Vec<ContractTx>)> {
    let raw_txs: Vec<RawTx> = serde_json::from_value(raw_txs_json.clone())?;
    
    let mut native_txs = Vec::new();
    let mut contract_txs = Vec::new();
    
    for raw in raw_txs {
        let tx_index = parse_hex_i32(&raw.transaction_index);
        let gas = parse_hex_u64(&raw.gas);
        let nonce = parse_hex_u64(&raw.nonce);
        let tx_type = parse_hex_i32(&raw.r#type);
        
        let is_native = raw.is_native_transfer();
        
        if is_native {
            let to = raw.to.as_ref().map(|s| s.to_lowercase()).unwrap_or_default();
            
            native_txs.push(NativeTx {
                hash: raw.hash,
                block_number,
                tx_index,
                from: raw.from.to_lowercase(),
                to,
                value: raw.value,
                gas,
                gas_price: raw.gas_price,
                nonce,
                tx_type,
                status: 1,
                gas_used: 0,
                timestamp,
            });
        } else {
            let contract = raw.to.as_ref().map(|s| s.to_lowercase()).unwrap_or_default();
            let method_sig = raw.extract_method_sig();
            
            contract_txs.push(ContractTx {
                hash: raw.hash,
                block_number,
                tx_index,
                from: raw.from.to_lowercase(),
                contract,
                method_sig,
                input_data: raw.input,
                value: raw.value,
                gas,
                gas_price: raw.gas_price,
                nonce,
                tx_type,
                status: 1,
                gas_used: 0,
                timestamp,
                access_list: raw.access_list,
                decoded_input: None,
            });
        }
    }
    
    Ok((native_txs, contract_txs))
}

pub fn decode_input(registry: &ABIRegistry, input_data: &str) -> Option<Value> {
    if input_data.len() < 10 {
        return None;
    }
    
    let selector = &input_data[2..10];
    let method = registry.lookup(selector)?;
    
    let mut result = serde_json::Map::new();
    result.insert("method".to_string(), Value::String(method.name.clone()));
    
    let mut params = Vec::new();
    for (i, input) in method.inputs.iter().enumerate() {
        let mut param = serde_json::Map::new();
        param.insert("name".to_string(), Value::String(input.name.clone()));
        param.insert("type".to_string(), Value::String(input.r#type.clone()));
        param.insert("index".to_string(), Value::Number(serde_json::Number::from(i)));
        params.push(Value::Object(param));
    }
    result.insert("params".to_string(), Value::Array(params));
    
    Some(Value::Object(result))
}
