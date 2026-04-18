import React, { useState, useEffect, useCallback } from 'react';
import { HashRouter, Routes, Route, Link, useLocation } from 'react-router-dom';
import axios from 'axios';

const api = axios.create({
  baseURL: 'http://localhost:8080',
  timeout: 30000,
});

function Navigation({ isConnected, methodCount }) {
  const location = useLocation();
  
  const navLinks = [
    { path: '/', label: '仪表盘', icon: '📊' },
    { path: '/abis', label: 'ABI 管理', icon: '📁' },
    { path: '/mappings', label: '地址映射', icon: '🔗' },
    { path: '/decode', label: '解码测试', icon: '🔍' },
    { path: '/blocks', label: '区块测试', icon: '📦' },
  ];

  return (
    <header className="nav-header">
      <div className="nav-content">
        <div className="logo">
          <span className="logo-icon">🔧</span>
          <span>ABI 管理器</span>
        </div>
        <nav className="nav-links">
          {navLinks.map(link => (
            <Link
              key={link.path}
              to={link.path}
              className={`nav-link ${location.pathname === link.path ? 'active' : ''}`}
            >
              {link.icon} {link.label}
            </Link>
          ))}
        </nav>
        <div className={`status-badge ${isConnected ? 'connected' : 'disconnected'}`}>
          <span className={`status-dot ${isConnected ? 'connected' : 'disconnected'}`}></span>
          <span>{isConnected ? `已连接 (${methodCount} 方法)` : '未连接'}</span>
        </div>
      </div>
    </header>
  );
}

function Dashboard() {
  const [health, setHealth] = useState(null);
  const [abis, setAbis] = useState({});
  const [mappings, setMappings] = useState({});
  const [loading, setLoading] = useState(true);

  const loadData = useCallback(async () => {
    try {
      const [healthRes, abisRes, mappingsRes] = await Promise.all([
        api.get('/health'),
        api.get('/api/abis'),
        api.get('/api/address-mappings'),
      ]);
      setHealth(healthRes.data);
      setAbis(abisRes.data.abis || {});
      setMappings(mappingsRes.data.mappings || {});
    } catch (err) {
      console.error('Failed to load dashboard data:', err);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    loadData();
  }, [loadData]);

  if (loading) {
    return (
      <div className="loading">
        <div className="spinner"></div>
      </div>
    );
  }

  const abiCount = Object.keys(abis).length;
  const mappingCount = Object.keys(mappings).length;

  return (
    <div>
      <h1 className="page-title">仪表盘</h1>
      
      <div className="stats-grid">
        <div className="stat-card">
          <div className="stat-label">已注册方法数</div>
          <div className="stat-value success">{health?.method_count || 0}</div>
        </div>
        <div className="stat-card">
          <div className="stat-label">已加载 ABI 数</div>
          <div className="stat-value">{abiCount}</div>
        </div>
        <div className="stat-card">
          <div className="stat-label">地址映射数</div>
          <div className="stat-value warning">{mappingCount}</div>
        </div>
      </div>

      <div className="card">
        <div className="card-header">
          <span className="card-title">服务状态</span>
        </div>
        <div className="card-body">
          <div className="code-block">
            {JSON.stringify(health, null, 2)}
          </div>
        </div>
      </div>

      {abiCount > 0 && (
        <div className="card">
          <div className="card-header">
            <span className="card-title">已加载的 ABI</span>
          </div>
          <div className="card-body">
            <table className="table">
              <thead>
                <tr>
                  <th>名称</th>
                  <th>来源</th>
                  <th>方法数</th>
                  <th>关联地址</th>
                </tr>
              </thead>
              <tbody>
                {Object.entries(abis).map(([name, abi]) => (
                  <tr key={name}>
                    <td><strong>{name}</strong></td>
                    <td>{abi.source}</td>
                    <td><span className="badge badge-info">{abi.method_count}</span></td>
                    <td>
                      {abi.addresses?.length > 0 ? (
                        abi.addresses.map((addr, i) => (
                          <span key={i} className="badge badge-success" style={{ marginRight: 4 }}>
                            {addr.slice(0, 10)}...
                          </span>
                        ))
                      ) : (
                        <span className="badge badge-warning">无</span>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}
    </div>
  );
}

function ABIManager() {
  const [abis, setAbis] = useState({});
  const [newAbiName, setNewAbiName] = useState('');
  const [newAbiJson, setNewAbiJson] = useState('');
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [success, setSuccess] = useState('');
  const [selectedAbi, setSelectedAbi] = useState(null);

  const loadAbis = useCallback(async () => {
    try {
      const res = await api.get('/api/abis');
      setAbis(res.data.abis || {});
    } catch (err) {
      setError('无法加载 ABI 列表');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    loadAbis();
  }, [loadAbis]);

  const handleAddAbi = async (e) => {
    e.preventDefault();
    setError('');
    setSuccess('');

    if (!newAbiName.trim()) {
      setError('请输入 ABI 名称');
      return;
    }

    if (!newAbiJson.trim()) {
      setError('请输入 ABI JSON');
      return;
    }

    try {
      let parsedAbi;
      try {
        parsedAbi = JSON.parse(newAbiJson);
      } catch (err) {
        setError('ABI JSON 格式无效');
        return;
      }

      await api.post('/api/abi', {
        name: newAbiName.trim(),
        abi: parsedAbi,
      });

      setSuccess('ABI 添加成功！');
      setNewAbiName('');
      setNewAbiJson('');
      loadAbis();
      setTimeout(() => setSuccess(''), 3000);
    } catch (err) {
      setError(err.response?.data?.error || '添加 ABI 失败');
    }
  };

  const handleDeleteAbi = async (name) => {
    if (!window.confirm(`确定要删除 ABI "${name}" 吗？`)) {
      return;
    }

    try {
      await api.delete(`/api/abi?name=${encodeURIComponent(name)}`);
      setSuccess('ABI 删除成功！');
      loadAbis();
      setTimeout(() => setSuccess(''), 3000);
    } catch (err) {
      setError('删除 ABI 失败');
    }
  };

  const formatJson = () => {
    try {
      const parsed = JSON.parse(newAbiJson);
      setNewAbiJson(JSON.stringify(parsed, null, 2));
      setError('');
    } catch (err) {
      setError('JSON 格式无效，无法格式化');
    }
  };

  if (loading) {
    return (
      <div className="loading">
        <div className="spinner"></div>
      </div>
    );
  }

  return (
    <div>
      <h1 className="page-title">ABI 管理</h1>

      {error && <div className="alert alert-error">{error}</div>}
      {success && <div className="alert alert-success">{success}</div>}

      <div className="card">
        <div className="card-header">
          <span className="card-title">添加新 ABI</span>
        </div>
        <div className="card-body">
          <form onSubmit={handleAddAbi}>
            <div className="form-group">
              <label className="form-label">ABI 名称</label>
              <input
                type="text"
                className="form-input"
                value={newAbiName}
                onChange={(e) => setNewAbiName(e.target.value)}
                placeholder="例如: uniswap_v3_router"
              />
            </div>
            <div className="form-group">
              <label className="form-label">ABI JSON</label>
              <div style={{ display: 'flex', gap: 8, marginBottom: 8 }}>
                <button
                  type="button"
                  className="btn btn-secondary btn-sm"
                  onClick={formatJson}
                >
                  格式化 JSON
                </button>
              </div>
              <textarea
                className="form-textarea"
                value={newAbiJson}
                onChange={(e) => setNewAbiJson(e.target.value)}
                placeholder='[{"name":"transfer","type":"function",...}]'
              />
            </div>
            <button type="submit" className="btn btn-primary">
              添加 ABI
            </button>
          </form>
        </div>
      </div>

      <div className="card">
        <div className="card-header">
          <span className="card-title">已注册的 ABI ({Object.keys(abis).length})</span>
        </div>
        <div className="card-body">
          {Object.keys(abis).length === 0 ? (
            <div className="empty-state">
              <div className="empty-state-icon">📁</div>
              <p>暂无已注册的 ABI</p>
            </div>
          ) : (
            <table className="table">
              <thead>
                <tr>
                  <th>名称</th>
                  <th>方法数</th>
                  <th>来源</th>
                  <th>操作</th>
                </tr>
              </thead>
              <tbody>
                {Object.entries(abis).map(([name, abi]) => (
                  <tr key={name}>
                    <td>
                      <strong>{name}</strong>
                    </td>
                    <td>
                      <span className="badge badge-info">{abi.method_count}</span>
                    </td>
                    <td>{abi.source}</td>
                    <td>
                      <div className="btn-group">
                        <button
                          className="btn btn-secondary btn-sm"
                          onClick={() => setSelectedAbi(abi)}
                        >
                          查看
                        </button>
                        <button
                          className="btn btn-danger btn-sm"
                          onClick={() => handleDeleteAbi(name)}
                        >
                          删除
                        </button>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </div>
      </div>

      {selectedAbi && (
        <div className="modal-overlay" onClick={() => setSelectedAbi(null)}>
          <div className="modal" onClick={(e) => e.stopPropagation()}>
            <div className="modal-header">
              <span className="modal-title">ABI 详情</span>
              <button className="modal-close" onClick={() => setSelectedAbi(null)}>
                ×
              </button>
            </div>
            <div className="modal-body">
              <div className="form-group">
                <label className="form-label">方法列表</label>
                <div className="selector-list">
                  {Object.entries(selectedAbi.selectors || {}).map(([sel, method]) => (
                    <div key={sel} className="selector-item">
                      <div className="selector-hex">{sel}</div>
                      <div className="selector-method">{method}</div>
                    </div>
                  ))}
                </div>
              </div>
              <div className="form-group">
                <label className="form-label">原始 ABI JSON</label>
                <div className="code-block json-view">
                  {selectedAbi.raw_abi}
                </div>
              </div>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

function AddressMappings() {
  const [mappings, setMappings] = useState({});
  const [abis, setAbis] = useState({});
  const [newAddress, setNewAddress] = useState('');
  const [selectedAbiName, setSelectedAbiName] = useState('');
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [success, setSuccess] = useState('');

  const loadData = useCallback(async () => {
    try {
      const [mappingsRes, abisRes] = await Promise.all([
        api.get('/api/address-mappings'),
        api.get('/api/abis'),
      ]);
      setMappings(mappingsRes.data.mappings || {});
      setAbis(abisRes.data.abis || {});
    } catch (err) {
      setError('无法加载数据');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    loadData();
  }, [loadData]);

  const handleAddMapping = async (e) => {
    e.preventDefault();
    setError('');
    setSuccess('');

    if (!newAddress.trim()) {
      setError('请输入合约地址');
      return;
    }

    if (!selectedAbiName) {
      setError('请选择 ABI');
      return;
    }

    try {
      await api.post('/api/address-mappings', {
        address: newAddress.trim(),
        abi_name: selectedAbiName,
      });

      setSuccess('地址映射添加成功！');
      setNewAddress('');
      setSelectedAbiName('');
      loadData();
      setTimeout(() => setSuccess(''), 3000);
    } catch (err) {
      setError(err.response?.data?.error || '添加映射失败');
    }
  };

  const handleDeleteMapping = async (address) => {
    if (!window.confirm(`确定要删除地址 "${address}" 的映射吗？`)) {
      return;
    }

    try {
      await api.delete(`/api/address-mappings?address=${encodeURIComponent(address)}`);
      setSuccess('地址映射删除成功！');
      loadData();
      setTimeout(() => setSuccess(''), 3000);
    } catch (err) {
      setError('删除映射失败');
    }
  };

  if (loading) {
    return (
      <div className="loading">
        <div className="spinner"></div>
      </div>
    );
  }

  return (
    <div>
      <h1 className="page-title">地址映射</h1>

      {error && <div className="alert alert-error">{error}</div>}
      {success && <div className="alert alert-success">{success}</div>}

      <div className="card">
        <div className="card-header">
          <span className="card-title">添加新映射</span>
        </div>
        <div className="card-body">
          <form onSubmit={handleAddMapping}>
            <div className="form-group">
              <label className="form-label">合约地址</label>
              <input
                type="text"
                className="form-input"
                value={newAddress}
                onChange={(e) => setNewAddress(e.target.value)}
                placeholder="0x..."
              />
            </div>
            <div className="form-group">
              <label className="form-label">关联 ABI</label>
              <select
                className="form-select"
                value={selectedAbiName}
                onChange={(e) => setSelectedAbiName(e.target.value)}
              >
                <option value="">请选择 ABI</option>
                {Object.entries(abis).map(([name, abi]) => (
                  <option key={name} value={name}>
                    {name} ({abi.method_count} 方法)
                  </option>
                ))}
              </select>
            </div>
            <button type="submit" className="btn btn-primary">
              添加映射
            </button>
          </form>
        </div>
      </div>

      <div className="card">
        <div className="card-header">
          <span className="card-title">已配置的地址映射 ({Object.keys(mappings).length})</span>
        </div>
        <div className="card-body">
          {Object.keys(mappings).length === 0 ? (
            <div className="empty-state">
              <div className="empty-state-icon">🔗</div>
              <p>暂无地址映射</p>
              <p style={{ fontSize: 14, color: '#64748b', marginTop: 8 }}>
                地址映射可以让递归解析器根据目标合约地址选择正确的 ABI
              </p>
            </div>
          ) : (
            <table className="table">
              <thead>
                <tr>
                  <th>合约地址</th>
                  <th>关联的 Selectors</th>
                  <th>操作</th>
                </tr>
              </thead>
              <tbody>
                {Object.entries(mappings).map(([address, selectors]) => (
                  <tr key={address}>
                    <td>
                      <code style={{ background: '#f1f5f9', padding: '4px 8px', borderRadius: 4 }}>
                        {address}
                      </code>
                    </td>
                    <td>
                      {selectors?.slice(0, 3).map((sel, i) => (
                        <span key={i} className="badge badge-info" style={{ marginRight: 4 }}>
                          {sel}
                        </span>
                      ))}
                      {selectors?.length > 3 && (
                        <span className="badge badge-secondary">
                          +{selectors.length - 3} 更多
                        </span>
                      )}
                    </td>
                    <td>
                      <button
                        className="btn btn-danger btn-sm"
                        onClick={() => handleDeleteMapping(address)}
                      >
                        删除
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </div>
      </div>
    </div>
  );
}

function DecodeTester() {
  const [inputData, setInputData] = useState('');
  const [contractAddress, setContractAddress] = useState('');
  const [result, setResult] = useState(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');

  const handleDecode = async (e) => {
    e.preventDefault();
    setError('');
    setResult(null);

    if (!inputData.trim()) {
      setError('请输入 input data');
      return;
    }

    setLoading(true);
    try {
      const res = await api.post('/api/decode', {
        input_data: inputData.trim(),
        contract_address: contractAddress.trim(),
      });
      setResult(res.data);
    } catch (err) {
      setError(err.response?.data?.error || '解码失败');
    } finally {
      setLoading(false);
    }
  };

  const loadExample = () => {
    setInputData('0xa9059cbb00000000000000000000000014eeb09eb677e14008f11a7a0a313b0f5fac1fce0000000000000000000000000000000000000000000000000000000045074644');
    setContractAddress('0xdac17f958d2ee523a2206206994597c13d831ec7');
  };

  return (
    <div>
      <h1 className="page-title">解码测试</h1>

      {error && <div className="alert alert-error">{error}</div>}

      <div className="card">
        <div className="card-header flex-between">
          <span className="card-title">输入数据</span>
          <button className="btn btn-secondary btn-sm" onClick={loadExample}>
            加载示例
          </button>
        </div>
        <div className="card-body">
          <form onSubmit={handleDecode}>
            <div className="form-group">
              <label className="form-label">合约地址（可选，用于地址映射）</label>
              <input
                type="text"
                className="form-input"
                value={contractAddress}
                onChange={(e) => setContractAddress(e.target.value)}
                placeholder="0x..."
              />
            </div>
            <div className="form-group">
              <label className="form-label">Input Data (Hex)</label>
              <textarea
                className="form-textarea"
                value={inputData}
                onChange={(e) => setInputData(e.target.value)}
                placeholder="0x..."
                style={{ minHeight: 100 }}
              />
            </div>
            <button type="submit" className="btn btn-primary" disabled={loading}>
              {loading ? (
                <><div className="spinner" style={{ width: 16, height: 16 }}></div> 解码中...</>
              ) : (
                '解码'
              )}
            </button>
          </form>
        </div>
      </div>

      {result && (
        <div className="card">
          <div className="card-header">
            <span className="card-title">解码结果</span>
          </div>
          <div className="card-body">
            {result.decoded ? (
              <>
                <div className="stats-grid" style={{ marginBottom: 0 }}>
                  <div className="stat-card" style={{ padding: 16 }}>
                    <div className="stat-label">方法名</div>
                    <div className="stat-value" style={{ fontSize: 20 }}>
                      {result.decoded.method}
                    </div>
                  </div>
                  <div className="stat-card" style={{ padding: 16 }}>
                    <div className="stat-label">Selector</div>
                    <div className="stat-value" style={{ fontSize: 16, fontFamily: 'monospace' }}>
                      {result.decoded.selector}
                    </div>
                  </div>
                </div>

                <div className="mt-16">
                  <h4 style={{ marginBottom: 12, color: '#475569' }}>解码参数</h4>
                  <div className="code-block json-view">
                    {JSON.stringify(result.decoded.args, null, 2)}
                  </div>
                </div>
              </>
            ) : (
              <div className="alert alert-warning">
                <strong>无法解码</strong>
                <p style={{ marginTop: 8 }}>{result.message}</p>
              </div>
            )}

            {result.unknown_selectors && Object.keys(result.unknown_selectors).length > 0 && (
              <div className="unknown-selectors mt-16">
                <h4>检测到的未知 Selectors</h4>
                <div className="unknown-selectors-list">
                  {Object.entries(result.unknown_selectors).map(([sel, count]) => (
                    <div key={sel} className="unknown-selector-item">
                      <span>{sel}</span>
                      <span className="badge badge-warning">出现 {count} 次</span>
                    </div>
                  ))}
                </div>
              </div>
            )}
          </div>
        </div>
      )}
    </div>
  );
}

function BlockTester() {
  const [blocks, setBlocks] = useState([]);
  const [selectedBlock, setSelectedBlock] = useState(null);
  const [result, setResult] = useState(null);
  const [loading, setLoading] = useState(false);
  const [loadingBlocks, setLoadingBlocks] = useState(true);
  const [error, setError] = useState('');
  const [expandedTx, setExpandedTx] = useState(null);

  useEffect(() => {
    loadBlocks();
  }, []);

  const loadBlocks = async () => {
    try {
      const res = await api.get('/api/blocks');
      setBlocks(res.data.blocks || []);
    } catch (err) {
      setError('无法加载区块列表');
    } finally {
      setLoadingBlocks(false);
    }
  };

  const handleTestBlock = async (filename) => {
    setError('');
    setResult(null);
    setExpandedTx(null);
    setLoading(true);

    try {
      const res = await api.post('/api/test-block', { filename });
      setResult(res.data);
    } catch (err) {
      setError(err.response?.data?.error || '测试失败');
    } finally {
      setLoading(false);
    }
  };

  if (loadingBlocks) {
    return (
      <div className="loading">
        <div className="spinner"></div>
      </div>
    );
  }

  return (
    <div>
      <h1 className="page-title">区块测试</h1>

      {error && <div className="alert alert-error">{error}</div>}

      <div className="card">
        <div className="card-header flex-between">
          <span className="card-title">可用区块文件 ({blocks.length})</span>
          <button className="btn btn-secondary btn-sm" onClick={loadBlocks}>
            刷新
          </button>
        </div>
        <div className="card-body">
          {blocks.length === 0 ? (
            <div className="empty-state">
              <div className="empty-state-icon">📦</div>
              <p>未找到区块文件</p>
              <p style={{ fontSize: 14, color: '#64748b', marginTop: 8 }}>
                请将区块 JSON 文件放在 blocks/ 目录下
              </p>
            </div>
          ) : (
            <table className="table">
              <thead>
                <tr>
                  <th>文件名</th>
                  <th>区块号</th>
                  <th>大小</th>
                  <th>操作</th>
                </tr>
              </thead>
              <tbody>
                {blocks.map((block) => (
                  <tr key={block.filename}>
                    <td><strong>{block.filename}</strong></td>
                    <td>
                      {block.block_num ? (
                        <span className="badge badge-info">#{block.block_num}</span>
                      ) : (
                        <span className="badge badge-secondary">-</span>
                      )}
                    </td>
                    <td>{(block.size / 1024).toFixed(1)} KB</td>
                    <td>
                      <button
                        className="btn btn-primary btn-sm"
                        onClick={() => handleTestBlock(block.filename)}
                        disabled={loading}
                      >
                        {loading && selectedBlock === block.filename ? (
                          <><div className="spinner" style={{ width: 12, height: 12 }}></div></>
                        ) : (
                          '测试解码'
                        )}
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </div>
      </div>

      {result && (
        <div className="card">
          <div className="card-header">
            <span className="card-title">
              测试结果 - 区块 #{result.block_number}
            </span>
          </div>
          <div className="card-body">
            <div className="stats-grid">
              <div className="stat-card">
                <div className="stat-label">原生交易</div>
                <div className="stat-value">{result.stats?.total_native || 0}</div>
              </div>
              <div className="stat-card">
                <div className="stat-label">合约交易</div>
                <div className="stat-value">{result.stats?.total_contract || 0}</div>
              </div>
              <div className="stat-card">
                <div className="stat-label">已解码</div>
                <div className="stat-value success">{result.stats?.decoded_count || 0}</div>
              </div>
              <div className="stat-card">
                <div className="stat-label">解码率</div>
                <div className={`stat-value ${result.stats?.decode_rate_pct > 50 ? 'success' : 'warning'}`}>
                  {result.stats?.decode_rate_pct?.toFixed(1) || 0}%
                </div>
              </div>
            </div>

            {result.stats?.unknown_selectors && Object.keys(result.stats.unknown_selectors).length > 0 && (
              <div className="unknown-selectors mb-16">
                <h4>⚠️ 发现未知 Selectors（需要补充 ABI）</h4>
                <div className="unknown-selectors-list">
                  {Object.entries(result.stats.unknown_selectors).map(([sel, count]) => (
                    <div key={sel} className="unknown-selector-item">
                      <span style={{ fontFamily: 'monospace' }}>{sel}</span>
                      <div className="btn-group">
                        <span className="badge badge-warning">出现 {count} 次</span>
                      </div>
                    </div>
                  ))}
                </div>
              </div>
            )}

            <div className="tabs">
              <div
                className={`tab ${!result.contract_txs?.some(tx => tx.decoded) ? 'active' : ''}`}
                onClick={() => setExpandedTx(null)}
              >
                全部交易
              </div>
              <div
                className={`tab ${result.contract_txs?.some(tx => tx.decoded) ? 'active' : ''}`}
              >
                已解码: {result.contract_txs?.filter(tx => tx.decoded).length || 0}
              </div>
            </div>

            <div>
              {result.contract_txs?.map((tx, index) => (
                <div key={index} className="tx-item">
                  <div 
                    className="collapsible-header"
                    onClick={() => setExpandedTx(expandedTx === index ? null : index)}
                  >
                    <div style={{ display: 'flex', alignItems: 'center', gap: 12 }}>
                      <span className="tx-hash">{tx.hash.slice(0, 18)}...</span>
                      {tx.decoded ? (
                        <span className="badge badge-success">{tx.decoded.method}</span>
                      ) : (
                        <span className="badge badge-warning">未解码</span>
                      )}
                    </div>
                    <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                      {tx.to && (
                        <span className="badge badge-info" style={{ fontFamily: 'monospace' }}>
                          → {tx.to?.slice(0, 10)}...
                        </span>
                      )}
                      <span>{expandedTx === index ? '▲' : '▼'}</span>
                    </div>
                  </div>
                  
                  {expandedTx === index && (
                    <div className="collapsible-content">
                      <div className="form-group">
                        <label className="form-label">Input Data</label>
                        <div className="code-block" style={{ maxHeight: 150, overflowY: 'auto' }}>
                          {tx.input}
                        </div>
                      </div>
                      
                      {tx.decoded && (
                        <div className="form-group">
                          <label className="form-label">
                            解码结果 - <strong>{tx.decoded.method}</strong> ({tx.decoded.selector})
                          </label>
                          <div className="code-block json-view">
                            {JSON.stringify(tx.decoded.args, null, 2)}
                          </div>
                        </div>
                      )}

                      {!tx.decoded && tx.input && tx.input.length >= 10 && (
                        <div className="alert alert-warning">
                          <strong>无法解码此交易</strong>
                          <p style={{ marginTop: 8 }}>
                            Selector: <code>{tx.input.slice(0, 10)}</code>
                          </p>
                          <p style={{ marginTop: 4, fontSize: 13 }}>
                            请在 "ABI 管理" 页面添加包含此 selector 的 ABI，或在 "地址映射" 中配置合约地址。
                          </p>
                        </div>
                      )}
                    </div>
                  )}
                </div>
              ))}
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

function App() {
  const [isConnected, setIsConnected] = useState(false);
  const [methodCount, setMethodCount] = useState(0);

  const checkHealth = useCallback(async () => {
    try {
      const res = await api.get('/health');
      setIsConnected(true);
      setMethodCount(res.data.method_count || 0);
    } catch (err) {
      setIsConnected(false);
    }
  }, []);

  useEffect(() => {
    checkHealth();
    const interval = setInterval(checkHealth, 10000);
    return () => clearInterval(interval);
  }, [checkHealth]);

  return (
    <HashRouter>
      <div className="app-container">
        <Navigation isConnected={isConnected} methodCount={methodCount} />
        <main className="main-content">
          <Routes>
            <Route path="/" element={<Dashboard />} />
            <Route path="/abis" element={<ABIManager />} />
            <Route path="/mappings" element={<AddressMappings />} />
            <Route path="/decode" element={<DecodeTester />} />
            <Route path="/blocks" element={<BlockTester />} />
          </Routes>
        </main>
      </div>
    </HashRouter>
  );
}

export default App;
