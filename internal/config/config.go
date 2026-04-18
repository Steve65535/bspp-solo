package config

import (
	"encoding/json"
	"fmt"
	"os"
)

// Config 全局配置
type Config struct {
	RPCURL      string `json:"rpc_url"`
	DBDSN       string `json:"db_dsn"`       // PostgreSQL 连接串
	StartBlock  uint64 `json:"start_block"`  // 起始区块
	WorkerCount int    `json:"worker_count"` // 并行拉取 worker 数
	BatchSize   int    `json:"batch_size"`   // 每批写入数量

	// 监听模式: "all"(全量监听) 或 "filter"(按条件过滤)
	Mode string `json:"mode"`

	// Filter 模式下的过滤条件（多条件取交集，空列表表示该条件不参与过滤）
	FilterAddresses []string `json:"filter_addresses"` // From 或 To 地址白名单
	FilterContracts []string `json:"filter_contracts"` // 合约地址（To 字段）白名单
	FilterSelectors []string `json:"filter_selectors"` // 4字节方法签名，如 "0xa9059cbb"
}

// DefaultConfig 返回默认配置
func DefaultConfig() *Config {
	return &Config{
		WorkerCount: 4,
		BatchSize:   10,
		Mode:        "all",
	}
}

// LoadFromFile 从 JSON 文件加载配置
func LoadFromFile(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config file: %w", err)
	}

	cfg := DefaultConfig()
	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}

	if cfg.RPCURL == "" {
		return nil, fmt.Errorf("rpc_url is required")
	}
	if cfg.DBDSN == "" {
		return nil, fmt.Errorf("db_dsn is required")
	}
	if cfg.WorkerCount <= 0 {
		return nil, fmt.Errorf("worker_count must be > 0")
	}
	if cfg.BatchSize <= 0 {
		return nil, fmt.Errorf("batch_size must be > 0")
	}
	if cfg.Mode != "all" && cfg.Mode != "filter" {
		return nil, fmt.Errorf("mode must be \"all\" or \"filter\", got %q", cfg.Mode)
	}
	if cfg.Mode == "filter" && len(cfg.FilterAddresses) == 0 && len(cfg.FilterContracts) == 0 && len(cfg.FilterSelectors) == 0 {
		return nil, fmt.Errorf("filter mode requires at least one filter condition (filter_addresses, filter_contracts, or filter_selectors)")
	}

	return cfg, nil
}
