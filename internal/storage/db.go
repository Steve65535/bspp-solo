package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"bspp/internal/schema"
	"bspp/internal/types"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DB 封装 PostgreSQL 连接池
type DB struct {
	pool      *pgxpool.Pool
	addrCache sync.Map // 地址 LRU 缓存：address -> id
}

// NewDB 初始化数据库连接
func NewDB(ctx context.Context, dsn string) (*DB, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("connect to database: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		return nil, fmt.Errorf("ping database: %w", err)
	}

	return &DB{pool: pool}, nil
}

// Migrate 执行数据库迁移
func (db *DB) Migrate(ctx context.Context) error {
	_, err := db.pool.Exec(ctx, schema.MigrationSQL)
	return err
}

// Close 关闭数据库连接池
func (db *DB) Close() {
	db.pool.Close()
}

// GetOrCreateAddressID 获取或创建地址映射，返回自增 ID
func (db *DB) GetOrCreateAddressID(ctx context.Context, address string) (int64, error) {
	// 先查缓存
	if id, ok := db.addrCache.Load(address); ok {
		return id.(int64), nil
	}

	// UPSERT 到数据库
	var id int64
	err := db.pool.QueryRow(ctx,
		`INSERT INTO address_map(address) VALUES($1)
         ON CONFLICT(address) DO UPDATE SET address = EXCLUDED.address
         RETURNING id`,
		address,
	).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("get or create address %s: %w", address, err)
	}

	// 写入缓存
	db.addrCache.Store(address, id)
	return id, nil
}

// InsertNativeTx 写入原生交易
func (db *DB) InsertNativeTx(ctx context.Context, tx *types.NativeTx) error {
	fromID, err := db.GetOrCreateAddressID(ctx, tx.From)
	if err != nil {
		return err
	}

	var toID *int64
	if tx.To != "" {
		id, err := db.GetOrCreateAddressID(ctx, tx.To)
		if err != nil {
			return err
		}
		toID = &id
	}

	_, err = db.pool.Exec(ctx,
		`INSERT INTO native_txs(hash, block_number, tx_index, from_id, to_id, value, gas, gas_price, nonce, tx_type, status, gas_used, timestamp)
         VALUES($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
         ON CONFLICT(hash) DO UPDATE SET status=EXCLUDED.status, gas_used=EXCLUDED.gas_used`,
		tx.Hash, tx.BlockNumber, tx.TxIndex, fromID, toID,
		tx.Value, tx.Gas, tx.GasPrice, tx.Nonce, tx.TxType, tx.Status, tx.GasUsed, tx.Timestamp,
	)
	return err
}

// InsertContractTx 写入合约交互交易
func (db *DB) InsertContractTx(ctx context.Context, tx *types.ContractTx) error {
	fromID, err := db.GetOrCreateAddressID(ctx, tx.From)
	if err != nil {
		return err
	}

	contractID, err := db.GetOrCreateAddressID(ctx, tx.Contract)
	if err != nil {
		return err
	}

	// 将 DecodedInput 序列化为 JSON
	var decodedJSON []byte
	if tx.DecodedInput != nil {
		decodedJSON, _ = json.Marshal(tx.DecodedInput)
	}

	_, err = db.pool.Exec(ctx,
		`INSERT INTO contract_txs(hash, block_number, tx_index, from_id, contract_id, method_sig, input_data, decoded_input, value, gas, gas_price, nonce, tx_type, status, gas_used, timestamp)
         VALUES($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
         ON CONFLICT(hash) DO UPDATE SET status=EXCLUDED.status, gas_used=EXCLUDED.gas_used, decoded_input=EXCLUDED.decoded_input`,
		tx.Hash, tx.BlockNumber, tx.TxIndex, fromID, contractID,
		tx.MethodSig, tx.InputData, decodedJSON, tx.Value, tx.Gas, tx.GasPrice,
		tx.Nonce, tx.TxType, tx.Status, tx.GasUsed, tx.Timestamp,
	)
	return err
}

// UpsertStorageVar Namespace 去重写入存储变量
func (db *DB) UpsertStorageVar(ctx context.Context, sv *types.StorageVar) error {
	contractID, err := db.GetOrCreateAddressID(ctx, sv.ContractAddr)
	if err != nil {
		return err
	}

	_, err = db.pool.Exec(ctx,
		`INSERT INTO storage_vars(contract_id, variable_name, slot_key, value, block_number)
         VALUES($1, $2, $3, $4, $5)
         ON CONFLICT(contract_id, variable_name, slot_key)
         DO UPDATE SET value = EXCLUDED.value, block_number = EXCLUDED.block_number, updated_at = NOW()`,
		contractID, sv.VariableName, sv.SlotKey, sv.Value, sv.BlockNumber,
	)
	return err
}

// ProcessBlockBatch 使用 pgx.Batch 将整个区块的写入合并为一次数据库往返
// 包含：native_txs + contract_txs + storage_vars + filtered_txs + sync_cursor 更新
// 所有操作在同一个事务中，保证原子性
func (db *DB) ProcessBlockBatch(ctx context.Context, blockNum uint64, blockHash string,
	nativeTxs []*types.NativeTx, contractTxs []*types.ContractTx, storageVars []*types.StorageVar,
	filteredRefs []*types.FilteredTxRef) error {

	// ── 阶段 1: 预解析地址 ID（利用缓存，避免在 batch 中做 RETURNING 查询）──
	for _, ntx := range nativeTxs {
		if _, err := db.GetOrCreateAddressID(ctx, ntx.From); err != nil {
			return err
		}
		if ntx.To != "" {
			if _, err := db.GetOrCreateAddressID(ctx, ntx.To); err != nil {
				return err
			}
		}
	}
	for _, ctxTx := range contractTxs {
		if _, err := db.GetOrCreateAddressID(ctx, ctxTx.From); err != nil {
			return err
		}
		if _, err := db.GetOrCreateAddressID(ctx, ctxTx.Contract); err != nil {
			return err
		}
	}
	for _, sv := range storageVars {
		if _, err := db.GetOrCreateAddressID(ctx, sv.ContractAddr); err != nil {
			return err
		}
	}

	// ── 阶段 2: 构建 Batch（所有 SQL 排入队列，零网络往返）──
	batch := &pgx.Batch{}

	// 原生交易
	for _, ntx := range nativeTxs {
		fromIDVal, ok := db.addrCache.Load(ntx.From)
		if !ok {
			return fmt.Errorf("addr cache miss for from=%s", ntx.From)
		}
		var toID *int64
		if ntx.To != "" {
			idVal, ok := db.addrCache.Load(ntx.To)
			if !ok {
				return fmt.Errorf("addr cache miss for to=%s", ntx.To)
			}
			v := idVal.(int64)
			toID = &v
		}
		batch.Queue(`INSERT INTO native_txs(hash,block_number,tx_index,from_id,to_id,value,gas,gas_price,nonce,tx_type,status,gas_used,timestamp)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
			ON CONFLICT(hash) DO UPDATE SET status=EXCLUDED.status, gas_used=EXCLUDED.gas_used`,
			ntx.Hash, ntx.BlockNumber, ntx.TxIndex, fromIDVal.(int64), toID,
			ntx.Value, ntx.Gas, ntx.GasPrice, ntx.Nonce, ntx.TxType, ntx.Status, ntx.GasUsed, ntx.Timestamp)
	}

	// 合约交易
	for _, ctxTx := range contractTxs {
		fromIDVal, ok := db.addrCache.Load(ctxTx.From)
		if !ok {
			return fmt.Errorf("addr cache miss for from=%s", ctxTx.From)
		}
		contractIDVal, ok := db.addrCache.Load(ctxTx.Contract)
		if !ok {
			return fmt.Errorf("addr cache miss for contract=%s", ctxTx.Contract)
		}
		var decodedJSON []byte
		if ctxTx.DecodedInput != nil {
			decodedJSON, _ = json.Marshal(ctxTx.DecodedInput)
		}
		batch.Queue(`INSERT INTO contract_txs(hash,block_number,tx_index,from_id,contract_id,method_sig,input_data,decoded_input,value,gas,gas_price,nonce,tx_type,status,gas_used,timestamp)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)
			ON CONFLICT(hash) DO UPDATE SET status=EXCLUDED.status, gas_used=EXCLUDED.gas_used, decoded_input=EXCLUDED.decoded_input`,
			ctxTx.Hash, ctxTx.BlockNumber, ctxTx.TxIndex, fromIDVal.(int64), contractIDVal.(int64),
			ctxTx.MethodSig, ctxTx.InputData, decodedJSON, ctxTx.Value, ctxTx.Gas, ctxTx.GasPrice,
			ctxTx.Nonce, ctxTx.TxType, ctxTx.Status, ctxTx.GasUsed, ctxTx.Timestamp)
	}

	// 存储变量
	for _, sv := range storageVars {
		contractIDVal, ok := db.addrCache.Load(sv.ContractAddr)
		if !ok {
			return fmt.Errorf("addr cache miss for storage var contract %s", sv.ContractAddr)
		}
		batch.Queue(`INSERT INTO storage_vars(contract_id,variable_name,slot_key,value,block_number)
			VALUES($1,$2,$3,$4,$5)
			ON CONFLICT(contract_id,variable_name,slot_key)
			DO UPDATE SET value=EXCLUDED.value, block_number=EXCLUDED.block_number, updated_at=NOW()`,
			contractIDVal.(int64), sv.VariableName, sv.SlotKey, sv.Value, sv.BlockNumber)
	}

	// 过滤结果引用
	for _, ref := range filteredRefs {
		batch.Queue(`INSERT INTO filtered_txs(hash,block_number,tx_type) VALUES($1,$2,$3) ON CONFLICT(hash) DO NOTHING`,
			ref.Hash, ref.BlockNumber, ref.TxType)
	}

	// 游标更新
	batch.Queue(`UPDATE sync_cursor SET last_block=$1, last_hash=$2, updated_at=NOW() WHERE id=1`,
		blockNum, blockHash)

	// ── 阶段 3: 在单个事务中发送 Batch ──
	tx, err := db.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin batch tx: %w", err)
	}
	defer tx.Rollback(ctx)

	br := tx.SendBatch(ctx, batch)
	for i := 0; i < batch.Len(); i++ {
		if _, err := br.Exec(); err != nil {
			br.Close()
			return fmt.Errorf("batch statement %d: %w", i, err)
		}
	}
	if err := br.Close(); err != nil {
		return fmt.Errorf("close batch: %w", err)
	}

	return tx.Commit(ctx)
}

// GetSyncCursor 获取当前同步进度（含 hash 用于 reorg 检测）
func (db *DB) GetSyncCursor(ctx context.Context) (uint64, string, error) {
	var lastBlock uint64
	var lastHash string
	err := db.pool.QueryRow(ctx, `SELECT last_block, last_hash FROM sync_cursor WHERE id = 1`).Scan(&lastBlock, &lastHash)
	if err != nil {
		return 0, "", err
	}
	return lastBlock, lastHash, nil
}

// UpdateSyncCursor 更新同步进度
func (db *DB) UpdateSyncCursor(ctx context.Context, blockNumber uint64, blockHash string) error {
	_, err := db.pool.Exec(ctx,
		`UPDATE sync_cursor SET last_block = $1, last_hash = $2, updated_at = NOW() WHERE id = 1`,
		blockNumber, blockHash,
	)
	return err
}

// RollbackBlock 回滚指定区块的所有数据（用于 reorg 处理）
// D-05: 所有删除在同一事务中执行，保证原子性
// D-06: 同时回退 sync_cursor，防止 crash 重启后跳过被回滚的区块
func (db *DB) RollbackBlock(ctx context.Context, blockNumber uint64) error {
	tx, err := db.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin rollback tx: %w", err)
	}
	defer tx.Rollback(ctx)

	for _, table := range []string{"native_txs", "contract_txs", "storage_vars", "filtered_txs"} {
		if _, err := tx.Exec(ctx, "DELETE FROM "+table+" WHERE block_number = $1", blockNumber); err != nil {
			return fmt.Errorf("rollback %s: %w", table, err)
		}
	}

	// 同步回退游标到被回滚区块的前一块
	var cursorBlock uint64
	if blockNumber > 0 {
		cursorBlock = blockNumber - 1
	}
	if _, err := tx.Exec(ctx,
		`UPDATE sync_cursor SET last_block=$1, last_hash='', updated_at=NOW() WHERE id=1`,
		cursorBlock); err != nil {
		return fmt.Errorf("rollback sync_cursor: %w", err)
	}

	return tx.Commit(ctx)
}
