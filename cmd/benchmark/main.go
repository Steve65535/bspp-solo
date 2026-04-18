package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"time"

	"bspp/internal/config"
	"bspp/internal/decoder"
	"bspp/internal/ingest"
	"bspp/internal/storage"
)

func main() {
	cfg, err := config.LoadFromFile("configs/config.json")
	if err != nil {
		log.Fatal(err)
	}

	ctx := context.Background()

	// 初始化 DB
	db, err := storage.NewDB(ctx, cfg.DBDSN)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	db.Migrate(ctx)

	// 加载 ABI
	registry := decoder.NewABIRegistry()
	registry.LoadDir("configs/abis")
	fmt.Printf("ABI registry: %d methods\n\n", registry.MethodCount())

	// RPC
	rpc := &ingest.RPCSource{
		URL: cfg.RPCURL,
		Client: &http.Client{
			Timeout: 60 * time.Second,
			Transport: &http.Transport{
				TLSHandshakeTimeout: 20 * time.Second,
				MaxIdleConns:        10,
				IdleConnTimeout:     30 * time.Second,
			},
		},
	}

	blockNum := uint64(24066601)

	// ========= 阶段 1: 拉取区块 =========
	t0 := time.Now()
	blk, err := rpc.BlockByNumber(ctx, blockNum)
	if err != nil {
		log.Fatal("fetch error:", err)
	}
	fetchDuration := time.Since(t0)

	// ========= 阶段 2: 交易分类 =========
	t1 := time.Now()
	nativeTxs, contractTxs, err := decoder.DecodeBlockTxs(blk.Transactions, blk.Number, blk.Timestamp)
	if err != nil {
		log.Fatal("decode error:", err)
	}
	classifyDuration := time.Since(t1)

	// ========= 阶段 3: ABI 递归解码 =========
	t2 := time.Now()
	decodedCount := 0
	for _, tx := range contractTxs {
		result := decoder.DecodeInput(registry, tx.InputData)
		if result != nil {
			tx.DecodedInput = result
			decodedCount++
		}
	}
	abiDuration := time.Since(t2)

	// ========= 阶段 4: 写入数据库 =========
	t3 := time.Now()
	for _, tx := range nativeTxs {
		db.InsertNativeTx(ctx, tx)
	}
	for _, tx := range contractTxs {
		db.InsertContractTx(ctx, tx)
	}
	dbDuration := time.Since(t3)

	totalDuration := time.Since(t0)

	// ========= 输出报告 =========
	fmt.Println("═══════════════════════════════════════════════")
	fmt.Printf("Block #%d 性能报告\n", blockNum)
	fmt.Println("═══════════════════════════════════════════════")
	fmt.Printf("交易总数:     %d native + %d contract = %d\n", len(nativeTxs), len(contractTxs), len(nativeTxs)+len(contractTxs))
	fmt.Printf("ABI 解码:     %d / %d (%.1f%%)\n", decodedCount, len(contractTxs), float64(decodedCount)/float64(len(contractTxs))*100)
	fmt.Println("───────────────────────────────────────────────")
	fmt.Printf("① RPC 拉取:    %v\n", fetchDuration)
	fmt.Printf("② 交易分类:    %v\n", classifyDuration)
	fmt.Printf("③ ABI 递归解码: %v\n", abiDuration)
	fmt.Printf("④ 数据库写入:   %v\n", dbDuration)
	fmt.Println("───────────────────────────────────────────────")
	fmt.Printf("总耗时:        %v\n", totalDuration)
	fmt.Printf("解码吞吐:      %.0f tx/s\n", float64(len(contractTxs))/abiDuration.Seconds())
	fmt.Printf("写入吞吐:      %.0f tx/s\n", float64(len(nativeTxs)+len(contractTxs))/dbDuration.Seconds())
}
