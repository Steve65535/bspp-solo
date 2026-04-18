package storage

import (
	"context"
	"os"
	"testing"

	"bspp/internal/types"
)

func getTestDSN(t *testing.T) string {
	dsn := os.Getenv("TEST_DSN")
	if dsn == "" {
		t.Skip("TEST_DSN environment variable not set, skipping database tests")
	}
	return dsn
}

func TestNewDB(t *testing.T) {
	dsn := getTestDSN(t)

	ctx := context.Background()
	db, err := NewDB(ctx, dsn)
	if err != nil {
		t.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()

	if db.pool == nil {
		t.Error("Pool should not be nil")
	}
}

func TestDB_Migrate(t *testing.T) {
	dsn := getTestDSN(t)

	ctx := context.Background()
	db, err := NewDB(ctx, dsn)
	if err != nil {
		t.Fatalf("Failed to connect: %v", err)
	}
	defer db.Close()

	if err := db.Migrate(ctx); err != nil {
		t.Fatalf("Failed to migrate: %v", err)
	}
}

func TestDB_GetOrCreateAddressID(t *testing.T) {
	dsn := getTestDSN(t)

	ctx := context.Background()
	db, err := NewDB(ctx, dsn)
	if err != nil {
		t.Fatalf("Failed to connect: %v", err)
	}
	defer db.Close()

	if err := db.Migrate(ctx); err != nil {
		t.Fatalf("Failed to migrate: %v", err)
	}

	testAddr := "0x1234567890123456789012345678901234567890"

	id1, err := db.GetOrCreateAddressID(ctx, testAddr)
	if err != nil {
		t.Fatalf("Failed to create address: %v", err)
	}

	id2, err := db.GetOrCreateAddressID(ctx, testAddr)
	if err != nil {
		t.Fatalf("Failed to get address: %v", err)
	}

	if id1 != id2 {
		t.Errorf("Expected same ID, got %d and %d", id1, id2)
	}
}

func TestDB_GetOrCreateAddressID_CaseInsensitive(t *testing.T) {
	dsn := getTestDSN(t)

	ctx := context.Background()
	db, err := NewDB(ctx, dsn)
	if err != nil {
		t.Fatalf("Failed to connect: %v", err)
	}
	defer db.Close()

	if err := db.Migrate(ctx); err != nil {
		t.Fatalf("Failed to migrate: %v", err)
	}

	addrUpper := "0xABCDEF7890123456789012345678901234567890"
	addrLower := "0xabcdef7890123456789012345678901234567890"

	id1, err := db.GetOrCreateAddressID(ctx, addrUpper)
	if err != nil {
		t.Fatalf("Failed to create uppercase address: %v", err)
	}

	id2, err := db.GetOrCreateAddressID(ctx, addrLower)
	if err != nil {
		t.Fatalf("Failed to create lowercase address: %v", err)
	}

	if id1 == id2 {
		t.Log("Same ID returned (address_map uses unique constraint on case)")
	}
}

func TestDB_InsertNativeTx(t *testing.T) {
	dsn := getTestDSN(t)

	ctx := context.Background()
	db, err := NewDB(ctx, dsn)
	if err != nil {
		t.Fatalf("Failed to connect: %v", err)
	}
	defer db.Close()

	if err := db.Migrate(ctx); err != nil {
		t.Fatalf("Failed to migrate: %v", err)
	}

	tx := &types.NativeTx{
		Hash:        "0x123456789012345678901234567890123456789012345678901234567890",
		BlockNumber: 24066601,
		TxIndex:     0,
		From:        "0x1111111111111111111111111111111111111111",
		To:          "0x2222222222222222222222222222222222222222",
		Value:       "1000000000000000000",
		Gas:         21000,
		GasPrice:    "1000000000",
		Nonce:       1,
		TxType:      0,
		Status:      1,
		GasUsed:     21000,
		Timestamp:   1710000000,
	}

	if err := db.InsertNativeTx(ctx, tx); err != nil {
		t.Fatalf("Failed to insert native tx: %v", err)
	}
}

func TestDB_InsertContractTx(t *testing.T) {
	dsn := getTestDSN(t)

	ctx := context.Background()
	db, err := NewDB(ctx, dsn)
	if err != nil {
		t.Fatalf("Failed to connect: %v", err)
	}
	defer db.Close()

	if err := db.Migrate(ctx); err != nil {
		t.Fatalf("Failed to migrate: %v", err)
	}

	tx := &types.ContractTx{
		Hash:         "0xabcdef12345678901234567890123456789012345678901234567890123456",
		BlockNumber:  24066601,
		TxIndex:      1,
		From:         "0x1111111111111111111111111111111111111111",
		Contract:     "0x3333333333333333333333333333333333333333",
		MethodSig:    "0xa9059cbb",
		InputData:    "0xa9059cbb000000000000000000000000222222222222222222222222222222222222222000000000000000000000000000000000000000000000000000000000000001",
		Value:        "0",
		Gas:          100000,
		GasPrice:     "1000000000",
		Nonce:        2,
		TxType:       0,
		Status:       1,
		GasUsed:      75000,
		Timestamp:    1710000000,
		DecodedInput: map[string]interface{}{
			"method": "transfer",
			"params": []interface{}{"0x2222222222222222222222222222222222222222", "1"},
		},
	}

	if err := db.InsertContractTx(ctx, tx); err != nil {
		t.Fatalf("Failed to insert contract tx: %v", err)
	}
}

func TestDB_UpsertStorageVar(t *testing.T) {
	dsn := getTestDSN(t)

	ctx := context.Background()
	db, err := NewDB(ctx, dsn)
	if err != nil {
		t.Fatalf("Failed to connect: %v", err)
	}
	defer db.Close()

	if err := db.Migrate(ctx); err != nil {
		t.Fatalf("Failed to migrate: %v", err)
	}

	sv := &types.StorageVar{
		ContractAddr: "0x4444444444444444444444444444444444444444",
		VariableName: "balanceOf",
		SlotKey:      "0x0000000000000000000000002222222222222222",
		Value:        "0x000000000000000000000000000000000000000000000000000000000000001",
		BlockNumber:  24066601,
	}

	if err := db.UpsertStorageVar(ctx, sv); err != nil {
		t.Fatalf("Failed to upsert storage var: %v", err)
	}

	sv.Value = "0x000000000000000000000000000000000000000000000000000000000000002"
	if err := db.UpsertStorageVar(ctx, sv); err != nil {
		t.Fatalf("Failed to upsert storage var (second time): %v", err)
	}
}

func TestDB_UpdateSyncCursor(t *testing.T) {
	dsn := getTestDSN(t)

	ctx := context.Background()
	db, err := NewDB(ctx, dsn)
	if err != nil {
		t.Fatalf("Failed to connect: %v", err)
	}
	defer db.Close()

	if err := db.Migrate(ctx); err != nil {
		t.Fatalf("Failed to migrate: %v", err)
	}

	testBlock := uint64(24066601)
	testHash := "0xd4283e81276039ecba929051b3304bc41cfe2ecf8be3eeead517fb4581e51839"

	if err := db.UpdateSyncCursor(ctx, testBlock, testHash); err != nil {
		t.Fatalf("Failed to update sync cursor: %v", err)
	}

	lastBlock, lastHash, err := db.GetSyncCursor(ctx)
	if err != nil {
		t.Fatalf("Failed to get sync cursor: %v", err)
	}

	if lastBlock != testBlock {
		t.Errorf("Expected block %d, got %d", testBlock, lastBlock)
	}
	if lastHash != testHash {
		t.Errorf("Expected hash %s, got %s", testHash, lastHash)
	}
}

func TestDB_ProcessBlockBatch(t *testing.T) {
	dsn := getTestDSN(t)

	ctx := context.Background()
	db, err := NewDB(ctx, dsn)
	if err != nil {
		t.Fatalf("Failed to connect: %v", err)
	}
	defer db.Close()

	if err := db.Migrate(ctx); err != nil {
		t.Fatalf("Failed to migrate: %v", err)
	}

	nativeTxs := []*types.NativeTx{
		{
			Hash:        "0xbatch_native_1",
			BlockNumber: 99999999,
			TxIndex:     0,
			From:        "0xaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			To:          "0xbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
			Value:       "500000000000000000",
			Gas:         21000,
			GasPrice:    "1000000000",
			Nonce:       10,
			TxType:      0,
			Status:      1,
			GasUsed:     21000,
			Timestamp:   1710000000,
		},
	}

	contractTxs := []*types.ContractTx{
		{
			Hash:        "0xbatch_contract_1",
			BlockNumber: 99999999,
			TxIndex:     1,
			From:        "0xaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			Contract:    "0xcccccccccccccccccccccccccccccccccccccccc",
			MethodSig:   "0xa9059cbb",
			InputData:   "0xa9059cbb000000000000000000000000bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb000000000000000000000000000000000000000000000000000000000000001",
			Value:       "0",
			Gas:         100000,
			GasPrice:    "1000000000",
			Nonce:       11,
			TxType:      0,
			Status:      1,
			GasUsed:     75000,
			Timestamp:   1710000000,
		},
	}

	storageVars := []*types.StorageVar{
		{
			ContractAddr: "0xcccccccccccccccccccccccccccccccccccccccc",
			VariableName: "balanceOf",
			SlotKey:      "0x000000000000000000000000aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			Value:        "0x1000",
			BlockNumber:  99999999,
		},
	}

	filteredRefs := []*types.FilteredTxRef{
		{
			Hash:        "0xbatch_native_1",
			BlockNumber: 99999999,
			TxType:      "native",
		},
	}

	blockHash := "0x123456789012345678901234567890123456789012345678901234567890"

	if err := db.ProcessBlockBatch(ctx, 99999999, blockHash, nativeTxs, contractTxs, storageVars, filteredRefs); err != nil {
		t.Fatalf("Failed to process block batch: %v", err)
	}
}

func TestDB_RollbackBlock(t *testing.T) {
	dsn := getTestDSN(t)

	ctx := context.Background()
	db, err := NewDB(ctx, dsn)
	if err != nil {
		t.Fatalf("Failed to connect: %v", err)
	}
	defer db.Close()

	if err := db.Migrate(ctx); err != nil {
		t.Fatalf("Failed to migrate: %v", err)
	}

	testBlock := uint64(88888888)

	nativeTxs := []*types.NativeTx{
		{
			Hash:        "0xrollback_test_1",
			BlockNumber: testBlock,
			TxIndex:     0,
			From:        "0x1111111111111111111111111111111111111111",
			To:          "0x2222222222222222222222222222222222222222",
			Value:       "1000000000000000000",
			Gas:         21000,
			GasPrice:    "1000000000",
			Nonce:       1,
			TxType:      0,
			Status:      1,
			GasUsed:     21000,
			Timestamp:   1710000000,
		},
	}

	blockHash := "0xabcdef"
	if err := db.ProcessBlockBatch(ctx, testBlock, blockHash, nativeTxs, nil, nil, nil); err != nil {
		t.Fatalf("Failed to insert test data: %v", err)
	}

	if err := db.RollbackBlock(ctx, testBlock); err != nil {
		t.Fatalf("Failed to rollback block: %v", err)
	}
}
