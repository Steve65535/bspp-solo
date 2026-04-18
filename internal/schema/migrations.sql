-- BSPP Schema Migrations
-- 地址映射表：稀疏地址 → 稠密自增 ID
CREATE TABLE IF NOT EXISTS address_map (
    id       BIGSERIAL PRIMARY KEY,
    address  CHAR(42) UNIQUE NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_address_map_address ON address_map(address);

-- 原生交易表（Native Transfers）
CREATE TABLE IF NOT EXISTS native_txs (
    hash         CHAR(66) PRIMARY KEY,
    block_number BIGINT NOT NULL,
    tx_index     INT NOT NULL,
    from_id      BIGINT REFERENCES address_map(id) NOT NULL,
    to_id        BIGINT REFERENCES address_map(id),
    value        NUMERIC NOT NULL,
    gas          BIGINT,
    gas_price    NUMERIC,
    nonce        BIGINT,
    tx_type      INT DEFAULT 0,
    status       SMALLINT DEFAULT 1,    -- 1=成功, 0=revert
    gas_used     BIGINT,
    timestamp    BIGINT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_native_txs_block ON native_txs(block_number);
CREATE INDEX IF NOT EXISTS idx_native_txs_from  ON native_txs(from_id);
CREATE INDEX IF NOT EXISTS idx_native_txs_to    ON native_txs(to_id);

-- 合约交互表（Contract Interactions）
CREATE TABLE IF NOT EXISTS contract_txs (
    hash         CHAR(66) PRIMARY KEY,
    block_number BIGINT NOT NULL,
    tx_index     INT NOT NULL,
    from_id      BIGINT REFERENCES address_map(id) NOT NULL,
    contract_id  BIGINT REFERENCES address_map(id) NOT NULL,
    method_sig   CHAR(10),            -- 4字节 method selector (0x开头)
    input_data   TEXT,
    decoded_input JSONB,              -- 递归 ABI 解码后的结构化数据
    value        NUMERIC,
    gas          BIGINT,
    gas_price    NUMERIC,
    nonce        BIGINT,
    tx_type      INT DEFAULT 0,
    status       SMALLINT DEFAULT 1,    -- 1=成功, 0=revert
    gas_used     BIGINT,
    timestamp    BIGINT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_contract_txs_block    ON contract_txs(block_number);
CREATE INDEX IF NOT EXISTS idx_contract_txs_contract ON contract_txs(contract_id);
CREATE INDEX IF NOT EXISTS idx_contract_txs_method   ON contract_txs(method_sig);

-- 存储变量表（Namespace 去重）
CREATE TABLE IF NOT EXISTS storage_vars (
    id            BIGSERIAL PRIMARY KEY,
    contract_id   BIGINT REFERENCES address_map(id) NOT NULL,
    variable_name TEXT NOT NULL,
    slot_key      TEXT NOT NULL,
    value         TEXT,
    block_number  BIGINT NOT NULL,
    updated_at    TIMESTAMPTZ DEFAULT NOW(),
    UNIQUE (contract_id, variable_name, slot_key)
);
CREATE INDEX IF NOT EXISTS idx_storage_ns ON storage_vars(contract_id, variable_name);

-- 过滤结果表（filter mode 下命中条件的交易引用）
CREATE TABLE IF NOT EXISTS filtered_txs (
    hash         CHAR(66) PRIMARY KEY,
    block_number BIGINT NOT NULL,
    tx_type      TEXT NOT NULL,  -- 'native' 或 'contract'
    matched_at   TIMESTAMPTZ DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_filtered_txs_block ON filtered_txs(block_number);

-- 同步游标表（记录处理进度 + reorg 检测）
CREATE TABLE IF NOT EXISTS sync_cursor (
    id           INT PRIMARY KEY DEFAULT 1,
    last_block   BIGINT NOT NULL DEFAULT 0,
    last_hash    CHAR(66) DEFAULT '',
    updated_at   TIMESTAMPTZ DEFAULT NOW()
);
INSERT INTO sync_cursor(id, last_block, last_hash) VALUES (1, 0, '') ON CONFLICT DO NOTHING;

