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

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;

    const ERC20_ABI: &str = r#"[
        {"type":"function","name":"transfer","inputs":[{"name":"to","type":"address"},{"name":"value","type":"uint256"}],"outputs":[{"name":"","type":"bool"}]}
    ]"#;

    #[test]
    fn test_compute_selector_erc20_transfer() {
        let inputs = vec![
            ABIParam { name: "to".to_string(), r#type: "address".to_string(), internal_type: None },
            ABIParam { name: "value".to_string(), r#type: "uint256".to_string(), internal_type: None },
        ];
        
        let selector = compute_selector("transfer", &inputs);
        
        assert_eq!(selector, "a9059cbb");
    }

    #[test]
    fn test_abi_registry_register() {
        let mut registry = ABIRegistry::new();
        
        assert_eq!(registry.method_count(), 0);
        
        registry.register_abi(ERC20_ABI).unwrap();
        
        assert_eq!(registry.method_count(), 1);
        
        let method = registry.lookup("0xa9059cbb");
        assert!(method.is_some());
        assert_eq!(method.unwrap().name, "transfer");
    }

    #[test]
    fn test_abi_registry_lookup_case_insensitive() {
        let mut registry = ABIRegistry::new();
        registry.register_abi(ERC20_ABI).unwrap();
        
        assert!(registry.lookup("a9059cbb").is_some());
        assert!(registry.lookup("A9059CBB").is_some());
        assert!(registry.lookup("0xa9059cbb").is_some());
        assert!(registry.lookup("0xA9059CBB").is_some());
    }

    #[test]
    fn test_abi_registry_lookup_not_found() {
        let registry = ABIRegistry::new();
        
        assert!(registry.lookup("0xdeadbeef").is_none());
    }

    #[test]
    fn test_decode_input() {
        let mut registry = ABIRegistry::new();
        registry.register_abi(ERC20_ABI).unwrap();
        
        let input_data = "0xa9059cbb0000000000000000000000001234567890123456789012345678901234567800000000000000000000000000000000000000000000000000000000000064";
        
        let result = decode_input(&registry, input_data);
        
        assert!(result.is_some());
        let result = result.unwrap();
        
        assert_eq!(result["method"], "transfer");
        
        let params = result["params"].as_array().unwrap();
        assert_eq!(params.len(), 2);
        assert_eq!(params[0]["name"], "to");
        assert_eq!(params[0]["type"], "address");
        assert_eq!(params[1]["name"], "value");
        assert_eq!(params[1]["type"], "uint256");
    }

    #[test]
    fn test_decode_input_too_short() {
        let registry = ABIRegistry::new();
        
        let result = decode_input(&registry, "0x1234");
        
        assert!(result.is_none());
    }

    #[test]
    fn test_decode_input_unknown_selector() {
        let registry = ABIRegistry::new();
        
        let result = decode_input(&registry, "0xdeadbeef000000000000000000000000");
        
        assert!(result.is_none());
    }

    #[test]
    fn test_decode_block_txs_native_transfer() {
        let txs = json!([
            {
                "hash": "0x1234",
                "from": "0xALICE",
                "to": "0xBOB",
                "value": "0x100",
                "input": "0x",
                "gas": "0x5208",
                "gasPrice": "0x4a817c800",
                "nonce": "0x1",
                "transactionIndex": "0x0",
                "type": "0x0",
                "blockNumber": "0x100000",
                "accessList": []
            }
        ]);
        
        let (native, contract) = decode_block_txs(&txs, 100000, 1234567890).unwrap();
        
        assert_eq!(native.len(), 1);
        assert_eq!(contract.len(), 0);
        
        assert_eq!(native[0].from, "0xalice");
        assert_eq!(native[0].to, "0xbob");
        assert_eq!(native[0].block_number, 100000);
        assert_eq!(native[0].timestamp, 1234567890);
        assert_eq!(native[0].status, 1);
    }

    #[test]
    fn test_decode_block_txs_contract_interaction() {
        let txs = json!([
            {
                "hash": "0x5678",
                "from": "0xALICE",
                "to": "0xCONTRACT",
                "value": "0x0",
                "input": "0xa9059cbb000000000000",
                "gas": "0x5208",
                "gasPrice": "0x4a817c800",
                "nonce": "0x1",
                "transactionIndex": "0x0",
                "type": "0x0",
                "blockNumber": "0x100000",
                "accessList": []
            }
        ]);
        
        let (native, contract) = decode_block_txs(&txs, 100000, 1234567890).unwrap();
        
        assert_eq!(native.len(), 0);
        assert_eq!(contract.len(), 1);
        
        assert_eq!(contract[0].from, "0xalice");
        assert_eq!(contract[0].contract, "0xcontract");
        assert_eq!(contract[0].method_sig, "0xa9059cbb");
        assert_eq!(contract[0].block_number, 100000);
    }

    #[test]
    fn test_decode_block_txs_contract_creation() {
        let txs = json!([
            {
                "hash": "0x9999",
                "from": "0xDEPLOYER",
                "to": null,
                "value": "0x0",
                "input": "0x60006000f3",
                "gas": "0x5208",
                "gasPrice": "0x4a817c800",
                "nonce": "0x1",
                "transactionIndex": "0x0",
                "type": "0x0",
                "blockNumber": "0x100000",
                "accessList": []
            }
        ]);
        
        let (native, contract) = decode_block_txs(&txs, 100000, 1234567890).unwrap();
        
        assert_eq!(native.len(), 0);
        assert_eq!(contract.len(), 1);
        
        assert_eq!(contract[0].from, "0xdeployer");
        assert_eq!(contract[0].contract, "");
    }

    #[test]
    fn test_decode_block_txs_mixed() {
        let txs = json!([
            {
                "hash": "0xNATIVE",
                "from": "0xALICE",
                "to": "0xBOB",
                "value": "0x100",
                "input": "0x",
                "gas": "0x5208",
                "gasPrice": "0x4a817c800",
                "nonce": "0x1",
                "transactionIndex": "0x0",
                "type": "0x0",
                "blockNumber": "0x100000",
                "accessList": []
            },
            {
                "hash": "0xCONTRACT",
                "from": "0xCHARLIE",
                "to": "0xTOKEN",
                "value": "0x0",
                "input": "0xa9059cbb00000000",
                "gas": "0x5208",
                "gasPrice": "0x4a817c800",
                "nonce": "0x2",
                "transactionIndex": "0x1",
                "type": "0x0",
                "blockNumber": "0x100000",
                "accessList": []
            }
        ]);
        
        let (native, contract) = decode_block_txs(&txs, 100000, 1234567890).unwrap();
        
        assert_eq!(native.len(), 1);
        assert_eq!(contract.len(), 1);
        
        assert_eq!(native[0].from, "0xalice");
        assert_eq!(contract[0].from, "0xcharlie");
    }

    #[test]
    fn test_abi_registry_load_file() {
        use tempfile::TempDir;
        use std::fs::File;
        use std::io::Write;
        
        let dir = TempDir::new().unwrap();
        let path = dir.path().join("erc20.json");
        
        let mut f = File::create(&path).unwrap();
        f.write_all(ERC20_ABI.as_bytes()).unwrap();
        
        let mut registry = ABIRegistry::new();
        registry.load_file(&path).unwrap();
        
        assert_eq!(registry.method_count(), 1);
        assert!(registry.lookup("0xa9059cbb").is_some());
    }

    #[test]
    fn test_abi_registry_load_dir() {
        use tempfile::TempDir;
        use std::fs::File;
        use std::io::Write;
        
        let dir = TempDir::new().unwrap();
        
        let path1 = dir.path().join("erc20.json");
        let mut f1 = File::create(&path1).unwrap();
        f1.write_all(ERC20_ABI.as_bytes()).unwrap();
        
        let mut registry = ABIRegistry::new();
        registry.load_dir(dir.path()).unwrap();
        
        assert_eq!(registry.method_count(), 1);
    }
}
