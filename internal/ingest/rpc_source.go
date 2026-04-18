package ingest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"bspp/internal/types"
)

const maxResponseBytes = 32 * 1024 * 1024 // 32 MB — D-13

// RPCSource 用于通过 JSON-RPC 拉取区块
type RPCSource struct {
	URL    string       // RPC 节点地址
	Client *http.Client // HTTP 客户端
}

// NewRPCSource 初始化 RPCSource
func NewRPCSource(url string) *RPCSource {
	return &RPCSource{
		URL: url,
		Client: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

// JSON-RPC 请求结构
type rpcRequest struct {
	JSONRPC string        `json:"jsonrpc"`
	Method  string        `json:"method"`
	Params  []interface{} `json:"params"`
	ID      int           `json:"id"`
}

// JSON-RPC 响应结构（简单版）
type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      int             `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// BlockByNumber 拉取指定高度区块
func (r *RPCSource) BlockByNumber(ctx context.Context, number uint64) (*types.RawBlock, error) {
	hexNum := fmt.Sprintf("0x%x", number)
	reqBody := rpcRequest{
		JSONRPC: "2.0",
		Method:  "eth_getBlockByNumber",
		Params:  []interface{}{hexNum, true}, // true 表示返回完整交易
		ID:      1,
	}

	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", r.URL, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := r.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, err
	}

	var rpcResp rpcResponse
	if err := json.Unmarshal(respBytes, &rpcResp); err != nil {
		return nil, err
	}
	if rpcResp.Error != nil {
		return nil, fmt.Errorf("RPC error: %d %s", rpcResp.Error.Code, rpcResp.Error.Message)
	}

	var blk struct {
		Number       string          `json:"number"`
		Hash         string          `json:"hash"`
		ParentHash   string          `json:"parentHash"`
		Timestamp    string          `json:"timestamp"`
		Transactions json.RawMessage `json:"transactions"`
	}
	if err := json.Unmarshal(rpcResp.Result, &blk); err != nil {
		return nil, err
	}

	num, err := strconv.ParseUint(strings.TrimPrefix(blk.Number, "0x"), 16, 64)
	if err != nil {
		return nil, fmt.Errorf("parse block number %q: %w", blk.Number, err)
	}

	ts, err := strconv.ParseUint(strings.TrimPrefix(blk.Timestamp, "0x"), 16, 64)
	if err != nil {
		return nil, fmt.Errorf("parse block timestamp %q: %w", blk.Timestamp, err)
	}

	return &types.RawBlock{
		Number:       num,
		Hash:         blk.Hash,
		ParentHash:   blk.ParentHash,
		Timestamp:    ts,
		Transactions: blk.Transactions,
	}, nil
}

// LatestBlockNumber 获取最新区块号
func (r *RPCSource) LatestBlockNumber(ctx context.Context) (uint64, error) {
	reqBody := rpcRequest{
		JSONRPC: "2.0",
		Method:  "eth_blockNumber",
		Params:  []interface{}{},
		ID:      1,
	}

	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return 0, err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", r.URL, bytes.NewReader(bodyBytes))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := r.Client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return 0, err
	}

	var rpcResp rpcResponse
	if err := json.Unmarshal(respBytes, &rpcResp); err != nil {
		return 0, err
	}
	if rpcResp.Error != nil {
		return 0, fmt.Errorf("RPC error: %d %s", rpcResp.Error.Code, rpcResp.Error.Message)
	}

	// hex 转 uint64 — Result 是 json.RawMessage，需要先 unmarshal 为 string
	var hexStr string
	if err := json.Unmarshal(rpcResp.Result, &hexStr); err != nil {
		return 0, fmt.Errorf("unmarshal block number: %w", err)
	}

	num, err := strconv.ParseUint(strings.TrimPrefix(hexStr, "0x"), 16, 64)
	if err != nil {
		return 0, err
	}
	return num, nil
}

// GetBlockReceipts 批量获取区块中所有交易的回执
func (r *RPCSource) GetBlockReceipts(ctx context.Context, blockNumber uint64) (map[string]*types.TxReceipt, error) {
	hexNum := fmt.Sprintf("0x%x", blockNumber)
	reqBody := rpcRequest{
		JSONRPC: "2.0",
		Method:  "eth_getBlockReceipts",
		Params:  []interface{}{hexNum},
		ID:      1,
	}

	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", r.URL, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := r.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, err
	}

	var rpcResp rpcResponse
	if err := json.Unmarshal(respBytes, &rpcResp); err != nil {
		return nil, err
	}
	if rpcResp.Error != nil {
		return nil, fmt.Errorf("RPC error: %d %s", rpcResp.Error.Code, rpcResp.Error.Message)
	}

	var receipts []types.TxReceipt
	if err := json.Unmarshal(rpcResp.Result, &receipts); err != nil {
		return nil, fmt.Errorf("unmarshal receipts: %w", err)
	}

	result := make(map[string]*types.TxReceipt, len(receipts))
	for i := range receipts {
		result[strings.ToLower(receipts[i].TxHash)] = &receipts[i]
	}
	return result, nil
}
