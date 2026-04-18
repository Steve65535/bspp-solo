package types

import "encoding/json"

// RawBlock 从 RPC 拉取的原始区块
type RawBlock struct {
	Number       uint64          `json:"Number"`
	Hash         string          `json:"Hash"`
	ParentHash   string          `json:"ParentHash"`
	Timestamp    uint64          `json:"Timestamp"`
	Transactions json.RawMessage `json:"Transactions"`
}

// AccessListEntry 交易 accessList 中的条目
type AccessListEntry struct {
	Address     string   `json:"address"`
	StorageKeys []string `json:"storageKeys"`
}

// RawTx 从 RPC 返回的原始交易（JSON 字段名与链上一致）
type RawTx struct {
	Hash             string            `json:"hash"`
	From             string            `json:"from"`
	To               *string           `json:"to"`
	Value            string            `json:"value"`
	Input            string            `json:"input"`
	Gas              string            `json:"gas"`
	GasPrice         string            `json:"gasPrice"`
	Nonce            string            `json:"nonce"`
	TransactionIndex string            `json:"transactionIndex"`
	Type             string            `json:"type"`
	BlockNumber      string            `json:"blockNumber"`
	AccessList       []AccessListEntry `json:"accessList"`
}

// NativeTx 已解析的原生转账
type NativeTx struct {
	Hash        string
	BlockNumber uint64
	TxIndex     int
	From        string
	To          string
	Value       string // 保持大数字符串
	Gas         uint64
	GasPrice    string
	Nonce       uint64
	TxType      int
	Status      int // 1=成功, 0=revert
	GasUsed     uint64
	Timestamp   uint64
}

// ContractTx 已解析的合约交互
type ContractTx struct {
	Hash         string
	BlockNumber  uint64
	TxIndex      int
	From         string
	Contract     string // to 地址即合约
	MethodSig    string // input 前 4 字节 (0x????????)
	InputData    string
	Value        string
	Gas          uint64
	GasPrice     string
	Nonce        uint64
	TxType       int
	Status       int // 1=成功, 0=revert
	GasUsed      uint64
	Timestamp    uint64
	AccessList   []AccessListEntry // 存储槽访问列表
	DecodedInput interface{}       // 递归 ABI 解码后的结构化数据
}

// FilteredTxRef 在 filter mode 下命中过滤条件的交易引用
type FilteredTxRef struct {
	Hash        string
	BlockNumber uint64
	TxType      string // "native" 或 "contract"
}

type StorageVar struct {
	ContractAddr string
	VariableName string
	SlotKey      string
	Value        string
	BlockNumber  uint64
}
