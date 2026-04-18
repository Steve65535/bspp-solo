# BSPP - 区块流处理流水线 (Block Stream Processing Pipeline)

[English](./README.md) | 中文文档

BSPP 是一款高性能、高可靠的区块链数据 ETL 流水线，专为企业级审计、实时报表和智能合约架构管理设计。作为 [FSCA-CLI](https://github.com/Steve65535/fsca-framework) 的核心配套数据层，它提供了从链上原始数据到业务可读数据的完整转化能力。

---

## 📖 目录
- [核心特性](#核心特性)
- [核心架构](#核心架构)
- [流水线模式](#流水线模式)
- [技术深挖](#技术深挖)
- [快速入门](#快速入门)
- [配置参考](#配置参考)
- [性能指标](#性能指标)
- [与 FSCA-CLI 的协同](#与-fsca-cli-的协同)

---

## 🚀 核心特性

- **钻石级可靠性**
  - **原子化区块写入**：每个区块的原生交易、合约交易、存储变量、过滤引用和游标更新全部在同一个 `pgx.Batch` 事务中提交——要么全成功，要么全回滚。
  - **崩溃安全的 Reorg 回滚**：检测到重组时，`RollbackBlock` 在同一事务内原子删除受影响数据并回退 `sync_cursor`，任意时刻崩溃均可自恢复。
  - **回执级确认**：通过 `eth_getBlockReceipts` 准确区分 `Success` / `Reverted` 状态并记录实际 Gas 消耗。
  - **Upsert 语义**：单条写入和批量写入路径均使用 `ON CONFLICT DO UPDATE`，重试区块时会刷新 `status`、`gas_used` 和 `decoded_input`，不会静默跳过。

- **深度数据解析**
  - **递归 ABI 解码**：对嵌套在 `bytes` 中的多级调用（Multicall3、UniversalRouter 等）递归拆解，最深支持 5 层，结构化结果以 `JSONB` 存入数据库。
  - **存储槽追踪**：基于 `accessList` + `eth_getStorageAt` 捕获合约存储的 Ground Truth，存储变量现已纳入 block batch 事务，与主链数据完全原子。
  - **重组检测**：每个区块校验 `parentHash` 链，毫秒级感知分叉并执行回滚。

- **双模式流水线**
  - **全量监听模式（All Listening）**：所有交易均被分类、解码并持久化，保留完整历史记录。
  - **过滤模式（Filter Mode）**：所有数据仍写入主表；同时，符合过滤条件的交易哈希被额外索引到 `filtered_txs` 表，支持快速定向查询。

- **工业级性能**
  - ABI 解码吞吐量超过 20 万次/秒。
  - Worker-Pool 并行拉块，轻松跑满企业级网络 I/O 带宽。
  - RPC 响应体限制 32MB，防止异常节点导致 OOM。

---

## 🏗️ 核心架构

```mermaid
graph TD
    A[Blockchain RPC] -->|并行拉取| B[Ingest Layer]
    B -->|eth_getBlockByNumber| C[Pipeline Orchestrator]
    C -->|eth_getBlockReceipts| D[Receipt 补全]
    C -->|分类 + 递归解码| E[ABI Decoder]
    C -->|accessList + eth_getStorageAt| F[State Tracker]
    C -->|条件匹配| G[TxFilter]
    D & E & F & G -->|pgx.Batch 原子提交| H[(PostgreSQL)]
    H --> I[native_txs]
    H --> J[contract_txs]
    H --> K[storage_vars]
    H --> L[filtered_txs]
    H --> M[sync_cursor]
```

**包结构：**

| 包 | 职责 |
|---|---|
| `cmd/bsppd` | 守护进程入口、信号处理、启动 |
| `cmd/benchmark` | 单区块基准测试工具 |
| `internal/pipeline` | 编排循环、Reorg 检测、`TxFilter` |
| `internal/ingest` | `BlockSource` 接口 + `RPCSource`（拉块与回执） |
| `internal/decoder` | 交易分类、递归 ABI 解码、ABI 注册表 |
| `internal/state` | 存储槽追踪（`TrackFromAccessList` 返回变量供 batch 写入） |
| `internal/storage` | PostgreSQL 层、`ProcessBlockBatch`、`RollbackBlock` |
| `internal/schema` | 内嵌 `migrations.sql`（启动时自动建表） |
| `internal/config` | JSON 配置加载与校验 |
| `internal/types` | 领域类型：`RawBlock`、`NativeTx`、`ContractTx`、`StorageVar`、`FilteredTxRef` |

---

## 🔀 流水线模式

### 全量监听模式（默认）

每个区块的所有交易均被处理并写入 `native_txs` 和 `contract_txs`，不做任何过滤。

```json
{ "mode": "all" }
```

### 过滤模式

所有交易仍写入主表。同时，满足过滤条件的交易被额外写入 `filtered_txs` 作为轻量引用，便于快速定向查询。

多个过滤条件取**交集（AND）**——交易必须同时满足所有已配置条件才会被索引。某个条件列表为空表示该条件不参与过滤。

```json
{
  "mode": "filter",
  "filter_addresses": ["0xdAC17F958D2ee523a2206206994597C13D831ec7"],
  "filter_contracts": ["0x7a250d5630B4cF539739dF2C5dAcb4c659F2488D"],
  "filter_selectors": ["0xa9059cbb"]
}
```

| 过滤字段 | 匹配逻辑 | 字段内部 |
|---|---|---|
| `filter_addresses` | `from` 或 `to` 命中列表中任一地址 | 列表内 OR |
| `filter_contracts` | `to`（合约地址）命中列表中任一 | 列表内 OR |
| `filter_selectors` | `input` 前 4 字节命中任一 selector | 列表内 OR |
| 多字段同时配置 | 所有字段都必须命中 | 字段间 AND |

查询过滤结果：
```sql
SELECT f.hash, f.tx_type, c.decoded_input
FROM filtered_txs f
LEFT JOIN contract_txs c ON c.hash = f.hash
WHERE f.block_number > 20000000;
```

---

## 🔍 技术深挖

### 递归 ABI 解码

处理 Uniswap V3 Multi-hop 或 Multicall3 交易时，参数常被封装在 `bytes` 内。BSPP 基于 ABI 注册表递归扫描 payload：

```
Multicall.aggregate
  └─ call[0]: transfer(address, uint256)
  └─ call[1]: exactInputSingle(ExactInputSingleParams)
              └─ nested bytes: swap path
```

所有层级的解码结果以结构化 `JSONB` 存入 `contract_txs.decoded_input`。

### 状态实时追踪

1. 对每笔含非空 `accessList` 的合约交易，`TrackFromAccessList` 调用 `eth_getStorageAt` 读取每个被访问的槽位。
2. 返回的 `StorageVar` 列表由 orchestrator 收集，统一纳入区块的 `pgx.Batch` 提交——存储写入与主链数据完全原子。
3. `Tracker.Watch()` + `SyncAtBlock()` 提供基于显式注册的定点同步路径。

### 重组（Reorg）自动化处理

每个区块处理前检查：
```
block.ParentHash == lastProcessedHash
```

**失配时**，`RollbackBlock(prevBlock)` 在单个 PostgreSQL 事务中：
1. 删除 `native_txs`、`contract_txs`、`storage_vars`、`filtered_txs` 中该区块的所有行。
2. 将 `sync_cursor` 回退到 `prevBlock - 1`。

两步在同一事务内——回滚中途崩溃，数据库保持回滚前状态，重启后自动恢复。

---

## 🛠️ 快速入门

### 前置要求
- **Go**: v1.24+
- **PostgreSQL**: v15+（需支持 JSONB）
- **RPC 节点**：需支持 `eth_getBlockReceipts`（推荐 Ankr、QuickNode 或私有节点）

### 构建与测试

```bash
git clone <repo>
cd bspp
go build -o bsppd ./cmd/bsppd
go test ./...
```

### 运行

编辑 `configs/config.json`，然后：

```bash
./bsppd
# 或
go run ./cmd/bsppd/main.go
```

Schema 在启动时通过内嵌的 `migrations.sql` 自动建表。

---

## ⚙️ 配置参考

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

| 字段 | 类型 | 必填 | 默认值 | 说明 |
|------|------|------|--------|------|
| `rpc_url` | string | ✅ | — | Ethereum JSON-RPC 节点地址 |
| `db_dsn` | string | ✅ | — | PostgreSQL 连接串 |
| `start_block` | uint64 | — | 0 | 起始区块号 |
| `worker_count` | int | — | 4 | 并行拉块协程数（必须 > 0） |
| `batch_size` | int | — | 10 | 每批拉取区块数（必须 > 0） |
| `mode` | string | — | `"all"` | `"all"` 或 `"filter"` |
| `filter_addresses` | []string | — | [] | From/To 地址白名单（filter 模式） |
| `filter_contracts` | []string | — | [] | 合约地址白名单（filter 模式） |
| `filter_selectors` | []string | — | [] | 4字节方法签名，如 `"0xa9059cbb"`（filter 模式） |

> `filter` 模式下，三个过滤字段至少配置一个。

---

## 📊 性能指标

| 阶段 | 性能 |
|:---|:---|
| **RPC 拉取** | 取决于网络（Worker-Pool 并行） |
| **ABI 解码** | ~235,756 tx/s |
| **DB 写入（pgx.Batch）** | ~2,300 tx/s |
| **状态追踪** | ~0.5ms/slot |

---

## 🤝 与 FSCA-CLI 的协同

FSCA-CLI 用于**定义与部署**复杂合约架构，BSPP 负责**全生命周期合规审计**：
1. **自动同步**：FSCA-CLI 部署的合约 ABI 可自动注入 BSPP 注册表。
2. **架构报表**：基于 BSPP 解析数据一键生成企业级合规审计报表。
3. **安全监控**：使用 Filter Mode 精准监控 FSCA 架构中的关键合约交互，实时触发安全警报。
