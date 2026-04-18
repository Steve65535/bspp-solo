# BSPP - Block Stream Processing Pipeline

[中文文档](./README_CN.md) | English

BSPP is a high-performance, high-reliability blockchain data ETL pipeline designed for enterprise auditing, real-time reporting, and smart contract architecture management. As the core data-layer companion to [FSCA-CLI](https://github.com/Steve65535/fsca-framework), it provides an end-to-end transformation of raw on-chain data into business-readable intelligence.

---

## 📖 Table of Contents
- [Core Features](#core-features)
- [Architecture](#architecture)
- [Pipeline Modes](#pipeline-modes)
- [Technical Deep Dive](#technical-deep-dive)
  - [Recursive ABI Decoding](#recursive-abi-decoding)
  - [Real-time State Tracking](#real-time-state-tracking)
  - [Reorganization (Reorg) Handling](#reorganization-reorg-handling)
- [Getting Started](#getting-started)
- [Configuration Reference](#configuration-reference)
- [Performance Benchmarks](#performance-benchmarks)
- [Synergy with FSCA-CLI](#synergy-with-fsca-cli)

---

## 🚀 Core Features

- **Diamond-Level Reliability**
  - **Atomic Block Writes**: Every block's native txs, contract txs, storage vars, filtered refs, and cursor update are committed in a single `pgx.Batch` transaction — all or nothing.
  - **Crash-Safe Reorg Rollback**: On chain reorganization, `RollbackBlock` atomically deletes all affected rows and rewinds `sync_cursor` in the same transaction. A crash at any point leaves the database consistent.
  - **Receipt-Level Validation**: Fetches full Transaction Receipts (`eth_getBlockReceipts`) to distinguish `Success` from `Reverted` transactions and record exact Gas consumption.
  - **Upsert Semantics**: Both single-write and batch-write paths use `ON CONFLICT DO UPDATE` — retrying a block always refreshes `status`, `gas_used`, and `decoded_input` rather than silently skipping.

- **Deep Data Resolution**
  - **Recursive ABI Decoding**: Recursively unpacks nested `bytes` parameters found in Multicall3, UniversalRouter, and other complex protocols, up to depth 5.
  - **Storage Slot Tracking**: Captures contract storage ground-truth via `accessList` + `eth_getStorageAt`. Storage vars are now collected inside the block batch transaction for full atomicity.
  - **Reorg Detection**: Validates `parentHash` chain on every block; millisecond-level rollback on fork swap.

- **Dual Pipeline Modes**
  - **All Listening Mode**: Every transaction is classified, decoded, and persisted — full historical record.
  - **Filter Mode**: All data is still written to the main tables; additionally, transactions matching your filter conditions are indexed in a dedicated `filtered_txs` table for fast lookup.

- **Industrial Performance**
  - ABI decoding throughput exceeding 200,000 transactions/second.
  - Worker-Pool parallel block fetching to saturate enterprise-grade network I/O.
  - Response body size cap (32 MB) prevents OOM from malicious or oversized RPC payloads.

---

## 🏗️ Architecture

```mermaid
graph TD
    A[Blockchain RPC] -->|Parallel Fetch| B[Ingest Layer]
    B -->|eth_getBlockByNumber| C[Pipeline Orchestrator]
    C -->|eth_getBlockReceipts| D[Receipt Enrichment]
    C -->|Classify + Decode| E[ABI Decoder]
    C -->|accessList + eth_getStorageAt| F[State Tracker]
    C -->|Filter Matching| G[TxFilter]
    D & E & F & G -->|pgx.Batch Atomic Commit| H[(PostgreSQL)]
    H --> I[native_txs]
    H --> J[contract_txs]
    H --> K[storage_vars]
    H --> L[filtered_txs]
    H --> M[sync_cursor]
```

**Package layout:**

| Package | Responsibility |
|---------|----------------|
| `cmd/bsppd` | Daemon entry point, signal handling, startup |
| `cmd/benchmark` | Single-block benchmark tool |
| `internal/pipeline` | Orchestrator loop, reorg detection, `TxFilter` |
| `internal/ingest` | `BlockSource` interface + `RPCSource` (fetch blocks & receipts) |
| `internal/decoder` | Tx classification, recursive ABI decoding, ABI registry |
| `internal/state` | Storage slot tracker (`TrackFromAccessList` returns vars for batch) |
| `internal/storage` | PostgreSQL layer, `ProcessBlockBatch`, `RollbackBlock` |
| `internal/schema` | Embedded `migrations.sql` (DDL run at startup) |
| `internal/config` | JSON config loader with validation |
| `internal/types` | Domain types: `RawBlock`, `NativeTx`, `ContractTx`, `StorageVar`, `FilteredTxRef` |

---

## 🔀 Pipeline Modes

### All Listening Mode (default)

Every transaction in every block is processed and written to `native_txs` and `contract_txs`. No filtering applied.

```json
{
  "mode": "all"
}
```

### Filter Mode

All transactions are still written to the main tables. Additionally, transactions matching your filter conditions are written to `filtered_txs` as lightweight hash references for fast querying.

Filter conditions use **AND logic** — a transaction must satisfy all configured conditions to be indexed in `filtered_txs`. An empty list for any condition means that condition is skipped.

```json
{
  "mode": "filter",
  "filter_addresses": ["0xdAC17F958D2ee523a2206206994597C13D831ec7"],
  "filter_contracts": ["0x7a250d5630B4cF539739dF2C5dAcb4c659F2488D"],
  "filter_selectors": ["0xa9059cbb"]
}
```

| Filter Field | Matches | Logic |
|---|---|---|
| `filter_addresses` | `from` OR `to` matches any address in list | OR within field |
| `filter_contracts` | `to` (contract address) matches any in list | OR within field |
| `filter_selectors` | First 4 bytes of `input` matches any selector | OR within field |
| Multiple fields | All configured fields must match | AND across fields |

Query filtered results:
```sql
SELECT f.hash, f.tx_type, c.*
FROM filtered_txs f
LEFT JOIN contract_txs c ON c.hash = f.hash
WHERE f.block_number > 20000000;
```

---

## 🔍 Technical Deep Dive

### Recursive ABI Decoding

When processing Uniswap V3 Multi-hop or Multicall3 transactions, parameters are often packed inside `bytes`. BSPP recursively scans the payload using the ABI registry:

```
Multicall.aggregate
  └─ call[0]: transfer(address, uint256)
  └─ call[1]: exactInputSingle(ExactInputSingleParams)
              └─ nested bytes: swap path
```

All decoded layers are stored as structured `JSONB` in `contract_txs.decoded_input`.

### Real-time State Tracking

1. For each contract tx with a non-empty `accessList`, `TrackFromAccessList` calls `eth_getStorageAt` for every touched slot.
2. The returned `StorageVar` list is collected by the orchestrator and flushed inside the block's `pgx.Batch` — storage writes are now fully atomic with the rest of the block.
3. `SyncAtBlock` provides an explicit watch-based sync path for contracts registered via `Tracker.Watch()`.

### Reorganization (Reorg) Handling

On every block, the orchestrator checks:
```
block.ParentHash == lastProcessedHash
```

**On mismatch**, `RollbackBlock(prevBlock)` runs a single PostgreSQL transaction that:
1. DELETEs from `native_txs`, `contract_txs`, `storage_vars`, `filtered_txs` for the rolled-back block number.
2. UPDATEs `sync_cursor` back to `prevBlock - 1`.

Both steps are in the same transaction — a crash mid-rollback leaves the database in its pre-rollback state, fully recoverable on restart.

---

## 🛠️ Getting Started

### Prerequisites
- **Go**: v1.24+
- **PostgreSQL**: v15+ (JSONB support required)
- **RPC Node**: Must support `eth_getBlockReceipts` (Ankr, QuickNode, or private node)

### Setup

```bash
# Clone and build
git clone <repo>
cd bspp
go build -o bsppd ./cmd/bsppd

# Run tests
go test ./...
```

### Configuration

Edit `configs/config.json` — see [Configuration Reference](#configuration-reference) below.

```bash
./bsppd
# or
go run ./cmd/bsppd/main.go
```

The schema is applied automatically on startup via embedded `migrations.sql`.

---

## ⚙️ Configuration Reference

```json
{
  "rpc_url":          "https://your-node-url",
  "db_dsn":           "postgres://user:pass@localhost:5432/bspp?sslmode=disable",
  "start_block":      24066601,
  "worker_count":     4,
  "batch_size":       10,
  "mode":             "all",
  "filter_addresses": [],
  "filter_contracts": [],
  "filter_selectors": []
}
```

| Field | Type | Required | Default | Description |
|-------|------|----------|---------|-------------|
| `rpc_url` | string | ✅ | — | Ethereum JSON-RPC endpoint |
| `db_dsn` | string | ✅ | — | PostgreSQL connection string |
| `start_block` | uint64 | — | 0 | Starting block number |
| `worker_count` | int | — | 4 | Parallel block fetch goroutines (must be > 0) |
| `batch_size` | int | — | 10 | Blocks per fetch batch (must be > 0) |
| `mode` | string | — | `"all"` | `"all"` or `"filter"` |
| `filter_addresses` | []string | — | [] | From/To address whitelist (filter mode) |
| `filter_contracts` | []string | — | [] | Contract address whitelist (filter mode) |
| `filter_selectors` | []string | — | [] | 4-byte method selectors e.g. `"0xa9059cbb"` (filter mode) |

> In `filter` mode, at least one filter field must be non-empty.

---

## 📊 Performance Benchmarks

| Stage | Throughput |
|:---|:---|
| **RPC Fetch** | Network-bound (parallelized with worker pool) |
| **ABI Decoding** | ~235,756 tx/s |
| **DB Write (pgx.Batch)** | ~2,300 tx/s |
| **State Tracking** | ~0.5ms/slot |

---

## 🤝 Synergy with FSCA-CLI

While FSCA-CLI manages the **definition and deployment** of complex contract architectures, BSPP provides the **lifecycle compliance auditing**:
1. **Auto-Sync**: Contract ABIs from FSCA-CLI deployments can be automatically injected into BSPP's ABI registry.
2. **Architecture Reports**: Generate one-click compliance and audit reports from parsed on-chain data.
3. **Security Alarms**: Use Filter Mode to monitor