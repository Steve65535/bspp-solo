package decoder

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"bspp/internal/types"
)

// DecodeBlockTxs 将区块中的原始交易 JSON 解析并分类
// 返回 原生转账列表 和 合约交互列表
func DecodeBlockTxs(rawTxsJSON json.RawMessage, blockNumber, timestamp uint64) ([]*types.NativeTx, []*types.ContractTx, error) {
	var rawTxs []types.RawTx
	if err := json.Unmarshal(rawTxsJSON, &rawTxs); err != nil {
		return nil, nil, fmt.Errorf("unmarshal transactions: %w", err)
	}

	var nativeTxs []*types.NativeTx
	var contractTxs []*types.ContractTx

	for _, raw := range rawTxs {
		txIndex := parseHexInt(raw.TransactionIndex)
		gas := parseHexUint64(raw.Gas)
		nonce := parseHexUint64(raw.Nonce)
		txType := parseHexInt(raw.Type)

		isNative := isNativeTransfer(raw.Input, raw.To)

		if isNative {
			to := ""
			if raw.To != nil {
				to = strings.ToLower(*raw.To)
			}

			nativeTxs = append(nativeTxs, &types.NativeTx{
				Hash:        raw.Hash,
				BlockNumber: blockNumber,
				TxIndex:     txIndex,
				From:        strings.ToLower(raw.From),
				To:          to,
				Value:       raw.Value,
				Gas:         gas,
				GasPrice:    raw.GasPrice,
				Nonce:       nonce,
				TxType:      txType,
				Timestamp:   timestamp,
			})
		} else {
			contract := ""
			if raw.To != nil {
				contract = strings.ToLower(*raw.To)
			}

			methodSig := extractMethodSig(raw.Input)

			contractTxs = append(contractTxs, &types.ContractTx{
				Hash:        raw.Hash,
				BlockNumber: blockNumber,
				TxIndex:     txIndex,
				From:        strings.ToLower(raw.From),
				Contract:    contract,
				MethodSig:   methodSig,
				InputData:   raw.Input,
				Value:       raw.Value,
				Gas:         gas,
				GasPrice:    raw.GasPrice,
				Nonce:       nonce,
				TxType:      txType,
				Timestamp:   timestamp,
				AccessList:  raw.AccessList,
			})
		}
	}

	return nativeTxs, contractTxs, nil
}

// isNativeTransfer 判断是否为原生转账
// 条件：input 为空("0x" 或 "") 且 to 不为 nil
func isNativeTransfer(input string, to *string) bool {
	if to == nil {
		// to == nil 是合约创建，归入合约交互
		return false
	}
	return input == "" || input == "0x"
}

// extractMethodSig 提取 input 前 4 字节作为方法签名
// 例如 "0xa9059cbb..." → "0xa9059cbb"
func extractMethodSig(input string) string {
	if len(input) < 10 {
		return ""
	}
	return input[:10]
}

// parseHexUint64 解析十六进制字符串为 uint64
func parseHexUint64(hex string) uint64 {
	hex = strings.TrimPrefix(hex, "0x")
	if hex == "" {
		return 0
	}
	n, _ := strconv.ParseUint(hex, 16, 64)
	return n
}

// parseHexInt 解析十六进制字符串为 int
func parseHexInt(hex string) int {
	return int(parseHexUint64(hex))
}
