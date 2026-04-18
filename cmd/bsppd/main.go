package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"bspp/internal/config"
	"bspp/internal/decoder"
	"bspp/internal/ingest"
	"bspp/internal/pipeline"
	"bspp/internal/state"
	"bspp/internal/storage"
)

func main() {
	// 确定配置文件路径
	cfgPath := "configs/config.json"
	if len(os.Args) > 1 {
		cfgPath = os.Args[1]
	}

	// 加载配置
	cfg, err := config.LoadFromFile(cfgPath)
	if err != nil {
		log.Fatal("load config error:", err)
	}

	fmt.Println("╔══════════════════════════════════════╗")
	fmt.Println("║   BSPP - Block Stream Processing     ║")
	fmt.Println("╚══════════════════════════════════════╝")
	fmt.Println("RPC URL: ", cfg.RPCURL)
	fmt.Println("DB DSN:  ", maskDSN(cfg.DBDSN))
	fmt.Printf("Workers: %d  Batch: %d  Start: %d\n", cfg.WorkerCount, cfg.BatchSize, cfg.StartBlock)

	// 可优雅退出的 context
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// 监听退出信号
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		sig := <-sigCh
		log.Printf("Received signal %v, shutting down...", sig)
		cancel()
	}()

	// 初始化数据库
	db, err := storage.NewDB(ctx, cfg.DBDSN)
	if err != nil {
		log.Fatal("database connection error:", err)
	}
	defer db.Close()

	// 执行数据库迁移
	if err := db.Migrate(ctx); err != nil {
		log.Fatal("database migration error:", err)
	}
	log.Println("Database migration completed")

	// 加载 ABI 注册表
	registry := decoder.NewABIRegistry()
	if err := registry.LoadDir("configs/abis"); err != nil {
		log.Printf("Warning: load ABI dir: %v", err)
	}
	log.Printf("ABI registry loaded: %d methods", registry.MethodCount())

	// 创建 RPC 数据源
	rpc := &ingest.RPCSource{
		URL: cfg.RPCURL,
		Client: &http.Client{
			Timeout: 60 * time.Second,
			Transport: &http.Transport{
				TLSHandshakeTimeout: 20 * time.Second,
				MaxIdleConns:        20,
				IdleConnTimeout:     30 * time.Second,
			},
		},
	}

	// 创建状态追踪器
	tracker := state.NewTracker(cfg.RPCURL, rpc.Client, db)

	// 启动管道
	orch := pipeline.NewOrchestrator(rpc, db, tracker, registry, cfg)

	log.Println("Starting pipeline...")
	if err := orch.Run(ctx, cfg.StartBlock); err != nil {
		if ctx.Err() != nil {
			log.Println("Pipeline stopped by user")
		} else {
			log.Fatal("Pipeline error:", err)
		}
	}
}

// maskDSN 对 DSN 中的密码做脱敏处理（D-12）
func maskDSN(dsn string) string {
	u, err := url.Parse(dsn)
	if err != nil || u.User == nil {
		return "***"
	}
	pwd, hasPassword := u.User.Password()
	if !hasPassword {
		return dsn
	}
	// 直接替换原始密码字符串，避免 url.String() percent-encoding *** 的问题
	return strings.Replace(dsn, ":"+pwd+"@", ":***@", 1)
}
