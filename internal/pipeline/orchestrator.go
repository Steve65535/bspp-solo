package pipeline

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"bspp/internal/config"
	"bspp/internal/decoder"
	"bspp/internal/ingest"
	"bspp/internal/state"
	"bspp/internal/storage"
	"bspp/internal/types"
)

// Orchestrator 管理区块拉取和处理的主循环
type Orchestrator struct {
	Source      ingest.BlockSource
	DB          *storage.DB
	Tracker     *state.Tracker
	Registry    *decoder.ABIRegistry
	WorkerCount int
	BatchSize   int
	filter      *TxFilter
}

// NewOrchestrator 创建管道编排器
func NewOrchestrator(source ingest.BlockSource, db *storage.DB, tracker *state.Tracker, registry *decoder.ABIRegistry, cfg *config.Config) *Orchestrator {
	return &Orchestrator{
		Source:      source,
		DB:          db,
		Tracker:     tracker,
		Registry:    registry,
		WorkerCount: cfg.WorkerCount,
		BatchSize:   cfg.BatchSize,
		filter:      NewTxFilter(cfg),
	}
}

// Run 启动主循环
func (o *Orchestrator) Run(ctx context.Context, startBlock uint64) error {
	// 从数据库恢复同步进度
	cursor, lastHash, err := o.DB.GetSyncCursor(ctx)
	if err != nil {
		log.Printf("Warning: could not read sync cursor, starting from config: %v", err)
		cursor = startBlock
		lastHash = ""
	}
	if cursor > startBlock {
		startBlock = cursor + 1
	}

	log.Printf("Pipeline starting from block %d", startBlock)

	current := startBlock
	currentHash := lastHash // 用于 reorg 检测

	for {
		select {
		case <-ctx.Done():
			log.Println("Pipeline shutting down gracefully...")
			return ctx.Err()
		default:
		}

		// 获取链上最新区块
		latest, err := o.Source.LatestBlockNumber(ctx)
		if err != nil {
			log.Printf("Failed to get latest block: %v, retrying in 5s...", err)
			time.Sleep(5 * time.Second)
			continue
		}

		if current > latest {
			log.Printf("Caught up to block %d, waiting for new blocks...", latest)
			time.Sleep(3 * time.Second)
			continue
		}

		// 计算本批次处理范围
		end := current + uint64(o.BatchSize) - 1
		if end > latest {
			end = latest
		}

		log.Printf("Processing blocks %d ~ %d (latest: %d)", current, end, latest)

		// 并行拉取区块
		blocks, err := o.fetchBlocks(ctx, current, end)
		if err != nil {
			log.Printf("Fetch error: %v, retrying in 3s...", err)
			time.Sleep(3 * time.Second)
			continue
		}

		// 逐个处理并更新游标（P0-1: 原子性）
		for _, blk := range blocks {
			// P1-2: Reorg 检测（跳过首次运行 — last_hash 为空）
			trimmedHash := strings.TrimSpace(currentHash)
			if len(trimmedHash) > 0 && blk.ParentHash != trimmedHash {
				log.Printf("Reorg detected at block %d: expected parent %.10s..., got %.10s...",
					blk.Number, currentHash, blk.ParentHash)
				// 回滚上一个区块的数据
				prevBlock := blk.Number - 1
				if err := o.DB.RollbackBlock(ctx, prevBlock); err != nil {
					log.Printf("Warning: rollback block %d: %v", prevBlock, err)
				}
				log.Printf("Rolled back block %d, re-fetching...", prevBlock)
				current = prevBlock
				currentHash = "" // 重置，让下一轮重新检测
				break
			}

			if err := o.processBlock(ctx, blk); err != nil {
				log.Printf("Process block %d error: %v", blk.Number, err)
				return err
			}

			// 游标已在 ProcessBlockBatch 内原子更新，此处仅更新内存状态
			currentHash = blk.Hash
			current = blk.Number + 1
		}
	}
}

// fetchBlocks 并行拉取一批区块
func (o *Orchestrator) fetchBlocks(ctx context.Context, from, to uint64) ([]*types.RawBlock, error) {
	count := int(to - from + 1)
	blocks := make([]*types.RawBlock, count)
	errs := make([]error, count)

	var wg sync.WaitGroup
	sem := make(chan struct{}, o.WorkerCount)

	for i := 0; i < count; i++ {
		wg.Add(1)
		go func(idx int, num uint64) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			blk, err := o.Source.BlockByNumber(ctx, num)
			if err != nil {
				errs[idx] = fmt.Errorf("block %d: %w", num, err)
				return
			}
			blocks[idx] = blk
		}(i, from+uint64(i))
	}
	wg.Wait()

	for _, e := range errs {
		if e != nil {
			return nil, e
		}
	}

	return blocks, nil
}

// processBlock 解析单个区块并写入数据库（含 receipt + 结构化日志）
func (o *Orchestrator) processBlock(ctx context.Context, blk *types.RawBlock) error {
	blockStart := time.Now()

	if blk.Transactions == nil || string(blk.Transactions) == "null" {
		return nil
	}

	// 阶段 1: 交易分类
	nativeTxs, contractTxs, err := decoder.DecodeBlockTxs(blk.Transactions, blk.Number, blk.Timestamp)
	if err != nil {
		return fmt.Errorf("decode block %d: %w", blk.Number, err)
	}

	// 阶段 2: 拉取 Receipt（P0-2）
	tReceipt := time.Now()
	var receipts map[string]*types.TxReceipt
	var err2 error
	receipts, err2 = o.Source.GetBlockReceipts(ctx, blk.Number)
	if err2 != nil {
		log.Printf("Warning: get receipts for block %d: %v", blk.Number, err2)
	}
	receiptDur := time.Since(tReceipt)

	// 填充 receipt 数据到交易
	if receipts != nil {
		for _, tx := range nativeTxs {
			if r, ok := receipts[strings.ToLower(tx.Hash)]; ok {
				tx.Status = parseHexInt(r.Status)
				tx.GasUsed = parseHexUint64(r.GasUsed)
			}
		}
		for _, tx := range contractTxs {
			if r, ok := receipts[strings.ToLower(tx.Hash)]; ok {
				tx.Status = parseHexInt(r.Status)
				tx.GasUsed = parseHexUint64(r.GasUsed)
			}
		}
	}

	// 阶段 3: ABI 解码
	tDecode := time.Now()
	decodedCount := 0
	for _, tx := range contractTxs {
		if o.Registry != nil && tx.InputData != "" {
			result := decoder.DecodeInput(o.Registry, tx.InputData)
			if result != nil {
				tx.DecodedInput = result
				decodedCount++
			}
		}
	}
	decodeDur := time.Since(tDecode)

	// 阶段 4: 收集存储变量 + 过滤结果 + 批量写入数据库（pgx.Batch 原子提交）
	tWrite := time.Now()
	var storageVars []*types.StorageVar
	var filteredRefs []*types.FilteredTxRef

	if o.filter.Enabled() {
		for _, tx := range nativeTxs {
			if o.filter.MatchNative(tx) {
				filteredRefs = append(filteredRefs, &types.FilteredTxRef{
					Hash: tx.Hash, BlockNumber: tx.BlockNumber, TxType: "native",
				})
			}
		}
		for _, tx := range contractTxs {
			if o.filter.MatchContract(tx) {
				filteredRefs = append(filteredRefs, &types.FilteredTxRef{
					Hash: tx.Hash, BlockNumber: tx.BlockNumber, TxType: "contract",
				})
			}
		}
	}

	for _, tx := range contractTxs {
		if o.Tracker != nil && len(tx.AccessList) > 0 {
			vars, err := o.Tracker.TrackFromAccessList(ctx, tx.AccessList, blk.Number)
			if err != nil {
				log.Printf("Warning: track accessList for tx %s: %v", tx.Hash, err)
			} else {
				storageVars = append(storageVars, vars...)
			}
		}
	}

	// 一次性批量写入（native + contract + storage + filtered + cursor）
	if err := o.DB.ProcessBlockBatch(ctx, blk.Number, blk.Hash, nativeTxs, contractTxs, storageVars, filteredRefs); err != nil {
		return fmt.Errorf("batch write block %d: %w", blk.Number, err)
	}
	writeDur := time.Since(tWrite)

	// 结构化日志
	totalTxs := len(nativeTxs) + len(contractTxs)
	log.Printf("Block #%d | receipt: %v | decode: %v | db_batch: %v (%d stmts) | native: %d | contract: %d(%d decoded) | total: %v",
		blk.Number, receiptDur.Round(time.Millisecond), decodeDur.Round(time.Microsecond),
		writeDur.Round(time.Millisecond), totalTxs+len(storageVars)+1,
		len(nativeTxs), len(contractTxs), decodedCount,
		time.Since(blockStart).Round(time.Millisecond))

	return nil
}

// ProcessLocalFile 处理本地 JSON 区块文件（用于调试/测试）
func (o *Orchestrator) ProcessLocalFile(ctx context.Context, filePath string) error {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("read file %s: %w", filePath, err)
	}

	var blk types.RawBlock
	if err := json.Unmarshal(data, &blk); err != nil {
		return fmt.Errorf("unmarshal block from %s: %w", filePath, err)
	}

	return o.processBlock(ctx, &blk)
}

// parseHexInt 解析 hex 字符串为 int（如 "0x1" → 1）
func parseHexInt(hex string) int {
	hex = strings.TrimPrefix(hex, "0x")
	v, _ := strconv.ParseInt(hex, 16, 64)
	return int(v)
}

// parseHexUint64 解析 hex 字符串为 uint64
func parseHexUint64(hex string) uint64 {
	hex = strings.TrimPrefix(hex, "0x")
	v, _ := strconv.ParseUint(hex, 16, 64)
	return v
}
