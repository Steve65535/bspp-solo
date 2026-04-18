package types

// TxReceipt 交易回执
type TxReceipt struct {
	TxHash  string `json:"transactionHash"`
	Status  string `json:"status"`  // "0x1" = 成功, "0x0" = 失败
	GasUsed string `json:"gasUsed"` // hex
}
