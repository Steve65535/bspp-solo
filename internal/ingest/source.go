package ingest

import (
	"bspp/internal/types"
	"context"
)

type BlockSource interface {
	LatestBlockNumber(ctx context.Context) (uint64, error)
	BlockByNumber(ctx context.Context, number uint64) (*types.RawBlock, error)
	GetBlockReceipts(ctx context.Context, blockNumber uint64) (map[string]*types.TxReceipt, error)
}
