package pipeline

import (
	"strings"

	"bspp/internal/config"
	"bspp/internal/types"
)

// TxFilter 根据配置过滤交易。多个条件取交集（AND）——
// 只有所有已配置的条件都满足才保留交易。
// 某个条件列表为空表示该条件不参与过滤（即视为通过）。
type TxFilter struct {
	enabled   bool
	addresses map[string]struct{} // From 或 To 地址白名单（小写）
	contracts map[string]struct{} // 合约地址白名单（小写，匹配 To 字段）
	selectors map[string]struct{} // 4字节方法签名前缀（小写，如 "0xa9059cbb"）
}

// NewTxFilter 根据配置构建过滤器。mode 为 "all" 时返回空过滤器（直通）。
func NewTxFilter(cfg *config.Config) *TxFilter {
	if cfg.Mode != "filter" {
		return &TxFilter{enabled: false}
	}

	f := &TxFilter{enabled: true}

	if len(cfg.FilterAddresses) > 0 {
		f.addresses = make(map[string]struct{}, len(cfg.FilterAddresses))
		for _, a := range cfg.FilterAddresses {
			f.addresses[strings.ToLower(a)] = struct{}{}
		}
	}

	if len(cfg.FilterContracts) > 0 {
		f.contracts = make(map[string]struct{}, len(cfg.FilterContracts))
		for _, c := range cfg.FilterContracts {
			f.contracts[strings.ToLower(c)] = struct{}{}
		}
	}

	if len(cfg.FilterSelectors) > 0 {
		f.selectors = make(map[string]struct{}, len(cfg.FilterSelectors))
		for _, s := range cfg.FilterSelectors {
			f.selectors[strings.ToLower(s)] = struct{}{}
		}
	}

	return f
}

// MatchNative 判断已分类的原生交易是否命中过滤条件。
// 只检查 addresses 条件（native tx 无合约地址和方法签名）。
func (f *TxFilter) MatchNative(tx *types.NativeTx) bool {
	if !f.enabled {
		return false
	}
	if len(f.addresses) > 0 {
		_, fromMatch := f.addresses[strings.ToLower(tx.From)]
		_, toMatch := f.addresses[strings.ToLower(tx.To)]
		if !fromMatch && !toMatch {
			return false
		}
	}
	return true
}

// MatchContract 判断已分类的合约交易是否命中过滤条件（AND 逻辑）。
func (f *TxFilter) MatchContract(tx *types.ContractTx) bool {
	if !f.enabled {
		return false
	}
	if len(f.addresses) > 0 {
		_, fromMatch := f.addresses[strings.ToLower(tx.From)]
		_, contractMatch := f.addresses[strings.ToLower(tx.Contract)]
		if !fromMatch && !contractMatch {
			return false
		}
	}
	if len(f.contracts) > 0 {
		if _, ok := f.contracts[strings.ToLower(tx.Contract)]; !ok {
			return false
		}
	}
	if len(f.selectors) > 0 {
		sel := strings.ToLower(tx.MethodSig)
		if _, ok := f.selectors[sel]; !ok {
			return false
		}
	}
	return true
}
func (f *TxFilter) Enabled() bool {
	return f.enabled
}

// Match 判断交易是否通过所有已配置的过滤条件。
// 未配置的条件视为通过（不参与判断）。
func (f *TxFilter) Match(tx *types.RawTx) bool {
	// 地址白名单：From 或 To 任一匹配即通过
	if len(f.addresses) > 0 {
		fromMatch := false
		if tx.From != "" {
			_, fromMatch = f.addresses[strings.ToLower(tx.From)]
		}
		toMatch := false
		if tx.To != nil {
			_, toMatch = f.addresses[strings.ToLower(*tx.To)]
		}
		if !fromMatch && !toMatch {
			return false
		}
	}

	// 合约地址白名单：To 字段匹配
	if len(f.contracts) > 0 {
		if tx.To == nil {
			return false
		}
		if _, ok := f.contracts[strings.ToLower(*tx.To)]; !ok {
			return false
		}
	}

	// 方法签名过滤：Input 前10字符（"0x" + 8位hex = 4字节）匹配
	if len(f.selectors) > 0 {
		input := strings.ToLower(tx.Input)
		if len(input) < 10 {
			return false
		}
		if _, ok := f.selectors[input[:10]]; !ok {
			return false
		}
	}

	return true
}
