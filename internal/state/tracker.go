package state

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"bspp/internal/storage"
	"bspp/internal/types"
)

// Tracker 追踪合约存储变量的变化
type Tracker struct {
	rpcURL string
	client *http.Client
	db     *storage.DB
	// 监控列表：contract -> []WatchedVar
	watches map[string][]WatchedVar
}

// WatchedVar 要追踪的存储变量定义
type WatchedVar struct {
	VariableName string   // 人类可读变量名，如 "balanceOf"
	SlotKeys     []string // 要追踪的 slot key 列表（mapping 的键）
}

// NewTracker 创建状态追踪器
func NewTracker(rpcURL string, client *http.Client, db *storage.DB) *Tracker {
	return &Tracker{
		rpcURL:  rpcURL,
		client:  client,
		db:      db,
		watches: make(map[string][]WatchedVar),
	}
}

// Watch 注册要追踪的合约存储变量
func (t *Tracker) Watch(contractAddr string, vars []WatchedVar) {
	t.watches[strings.ToLower(contractAddr)] = vars
}

// SyncAtBlock 在指定区块高度同步所有被追踪的存储变量
func (t *Tracker) SyncAtBlock(ctx context.Context, blockNumber uint64) error {
	blockHex := fmt.Sprintf("0x%x", blockNumber)

	for contract, vars := range t.watches {
		for _, wv := range vars {
			for _, slotKey := range wv.SlotKeys {
				value, err := t.getStorageAt(ctx, contract, slotKey, blockHex)
				if err != nil {
					return fmt.Errorf("getStorageAt(%s, %s) at block %d: %w",
						contract, slotKey, blockNumber, err)
				}

				sv := &types.StorageVar{
					ContractAddr: contract,
					VariableName: wv.VariableName,
					SlotKey:      slotKey,
					Value:        value,
					BlockNumber:  blockNumber,
				}

				if err := t.db.UpsertStorageVar(ctx, sv); err != nil {
					return fmt.Errorf("upsert storage var: %w", err)
				}
			}
		}
	}

	return nil
}

// TrackFromAccessList 从交易的 accessList 中读取存储变量并返回，由调用方统一写入 batch 事务
func (t *Tracker) TrackFromAccessList(ctx context.Context, accessList []types.AccessListEntry, blockNumber uint64) ([]*types.StorageVar, error) {
	blockHex := fmt.Sprintf("0x%x", blockNumber)
	var vars []*types.StorageVar

	for _, entry := range accessList {
		addr := strings.ToLower(entry.Address)
		for _, key := range entry.StorageKeys {
			value, err := t.getStorageAt(ctx, addr, key, blockHex)
			if err != nil {
				return nil, fmt.Errorf("getStorageAt(%s, %s): %w", addr, key, err)
			}
			vars = append(vars, &types.StorageVar{
				ContractAddr: addr,
				VariableName: "slot",
				SlotKey:      key,
				Value:        value,
				BlockNumber:  blockNumber,
			})
		}
	}

	return vars, nil
}

// getStorageAt 调用 eth_getStorageAt RPC
func (t *Tracker) getStorageAt(ctx context.Context, addr, slot, blockTag string) (string, error) {
	payload := map[string]interface{}{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "eth_getStorageAt",
		"params":  []interface{}{addr, slot, blockTag},
	}

	data, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", t.rpcURL, bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := t.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	var rpcResp struct {
		Result string `json:"result"`
		Error  *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}

	if err := json.Unmarshal(body, &rpcResp); err != nil {
		return "", err
	}
	if rpcResp.Error != nil {
		return "", fmt.Errorf("RPC error %d: %s", rpcResp.Error.Code, rpcResp.Error.Message)
	}

	return rpcResp.Result, nil
}
