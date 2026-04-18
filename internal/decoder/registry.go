package decoder

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ethereum/go-ethereum/accounts/abi"
)

// ABIRegistry 管理 selector → Method 的全局映射
type ABIRegistry struct {
	methods map[string]abi.Method // key = 4字节 selector hex（如 "a9059cbb"）
}

// NewABIRegistry 创建空注册表
func NewABIRegistry() *ABIRegistry {
	return &ABIRegistry{
		methods: make(map[string]abi.Method),
	}
}

// LoadDir 加载目录下所有 .json ABI 文件
func (r *ABIRegistry) LoadDir(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("read abi dir %s: %w", dir, err)
	}

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}

		path := filepath.Join(dir, entry.Name())
		if err := r.LoadFile(path); err != nil {
			return fmt.Errorf("load abi %s: %w", entry.Name(), err)
		}
	}

	return nil
}

// LoadFile 加载单个 ABI JSON 文件
func (r *ABIRegistry) LoadFile(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	parsed, err := abi.JSON(strings.NewReader(string(data)))
	if err != nil {
		return fmt.Errorf("parse abi: %w", err)
	}

	for _, method := range parsed.Methods {
		selector := fmt.Sprintf("%x", method.ID)
		r.methods[selector] = method
	}

	return nil
}

// Lookup 根据 4 字节 selector 查找 Method
// selector 应该是 8 字符的 hex 字符串（不含 0x）
func (r *ABIRegistry) Lookup(selector string) *abi.Method {
	selector = strings.TrimPrefix(strings.ToLower(selector), "0x")
	if m, ok := r.methods[selector]; ok {
		return &m
	}
	return nil
}

// MethodCount 返回已注册的方法数量
func (r *ABIRegistry) MethodCount() int {
	return len(r.methods)
}

// RegisterABI 手动注册一个 ABI（从 JSON 字符串）
func (r *ABIRegistry) RegisterABI(abiJSON string) error {
	parsed, err := abi.JSON(strings.NewReader(abiJSON))
	if err != nil {
		return err
	}
	for _, method := range parsed.Methods {
		selector := fmt.Sprintf("%x", method.ID)
		r.methods[selector] = method
	}
	return nil
}

// DumpSelectors 打印所有已注册的 selector → 方法一览（调试用）
func (r *ABIRegistry) DumpSelectors() map[string]string {
	result := make(map[string]string, len(r.methods))
	for sel, m := range r.methods {
		var argTypes []string
		for _, input := range m.Inputs {
			argTypes = append(argTypes, input.Type.String())
		}
		result["0x"+sel] = fmt.Sprintf("%s(%s)", m.Name, strings.Join(argTypes, ","))
	}
	return result
}

// MarshalJSON 导出已注册的 selector 映射
func (r *ABIRegistry) MarshalJSON() ([]byte, error) {
	return json.Marshal(r.DumpSelectors())
}
