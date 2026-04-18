package decoder

import (
	"encoding/hex"
	"fmt"
	"math/big"
	"reflect"
	"strings"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
)

const maxDecodeDepth = 5 // 防止无限递归

// DecodedCall 递归解码后的结构化调用
type DecodedCall struct {
	Method string                 `json:"method"`
	Args   map[string]interface{} `json:"args"`
}

// DecodeInput 递归解码合约 input data
// 返回 nil 表示无法解码（未知 selector 或数据太短）
func DecodeInput(registry *ABIRegistry, inputHex string) *DecodedCall {
	return decodeInputRecursive(registry, inputHex, 0)
}

func decodeInputRecursive(registry *ABIRegistry, inputHex string, depth int) *DecodedCall {
	if depth >= maxDecodeDepth {
		return nil
	}

	// 去掉 0x 前缀
	inputHex = strings.TrimPrefix(inputHex, "0x")
	if len(inputHex) < 8 {
		return nil // 至少需要 4 字节 selector
	}

	// 提取 selector
	selector := inputHex[:8]
	method := registry.Lookup(selector)
	if method == nil {
		return nil // 未知 selector
	}

	// 将 hex 转为 bytes
	data, err := hex.DecodeString(inputHex[8:])
	if err != nil {
		return nil
	}

	// ABI 解码参数
	values, err := method.Inputs.Unpack(data)
	if err != nil {
		return nil
	}

	// 构建解码后的参数 map
	args := make(map[string]interface{})
	for i, input := range method.Inputs {
		if i >= len(values) {
			break
		}
		args[input.Name] = formatValue(registry, input.Type, values[i], depth)
	}

	return &DecodedCall{
		Method: method.Name,
		Args:   args,
	}
}

// formatValue 将 ABI 解码后的值格式化为 JSON 友好的格式
// 如果遇到 bytes 类型且可以继续 decode，就递归
func formatValue(registry *ABIRegistry, abiType abi.Type, value interface{}, depth int) interface{} {
	if value == nil {
		return nil
	}

	switch abiType.T {
	case abi.AddressTy:
		if addr, ok := value.(common.Address); ok {
			return strings.ToLower(addr.Hex())
		}
		return fmt.Sprintf("%v", value)

	case abi.UintTy, abi.IntTy:
		rv := reflect.ValueOf(value)
		if rv.Kind() == reflect.Ptr && !rv.IsNil() {
			if bi, ok := value.(*big.Int); ok {
				return bi.String()
			}
		}
		// 处理非指针的数值类型
		return fmt.Sprintf("%v", value)

	case abi.BoolTy:
		return value

	case abi.StringTy:
		return value

	case abi.BytesTy:
		// 动态 bytes — 尝试递归 decode
		if bs, ok := value.([]byte); ok {
			hexStr := "0x" + hex.EncodeToString(bs)
			// 尝试递归解码
			if sub := decodeInputRecursive(registry, hexStr, depth+1); sub != nil {
				return sub
			}
			// 无法继续 decode，返回 hex 字符串
			return hexStr
		}
		return fmt.Sprintf("%v", value)

	case abi.FixedBytesTy:
		// 固定长度 bytes（bytes1~bytes32），不递归
		if bs, ok := value.([]byte); ok {
			return "0x" + hex.EncodeToString(bs)
		}
		// go-ethereum 可能用 [N]byte 类型
		return fmt.Sprintf("0x%x", value)

	case abi.SliceTy, abi.ArrayTy:
		// 数组/切片 — 递归格式化
		return formatSlice(registry, abiType, value, depth)

	case abi.TupleTy:
		// 结构体/tuple
		return formatTuple(registry, abiType, value, depth)

	default:
		return fmt.Sprintf("%v", value)
	}
}

// formatSlice 格式化数组/切片类型
func formatSlice(registry *ABIRegistry, abiType abi.Type, value interface{}, depth int) interface{} {
	rv := reflect.ValueOf(value)
	if rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array {
		return fmt.Sprintf("%v", value)
	}

	result := make([]interface{}, rv.Len())
	for i := 0; i < rv.Len(); i++ {
		result[i] = formatValue(registry, *abiType.Elem, rv.Index(i).Interface(), depth)
	}
	return result
}

// formatTuple 格式化 tuple/struct 类型
func formatTuple(registry *ABIRegistry, abiType abi.Type, value interface{}, depth int) interface{} {
	rv := reflect.ValueOf(value)

	// go-ethereum 解码 Tuple 为 struct
	if rv.Kind() == reflect.Ptr {
		rv = rv.Elem()
	}

	if rv.Kind() != reflect.Struct {
		return fmt.Sprintf("%v", value)
	}

	result := make(map[string]interface{})
	for i, elem := range abiType.TupleElems {
		name := ""
		if i < len(abiType.TupleRawNames) {
			name = abiType.TupleRawNames[i]
		}
		if name == "" {
			name = fmt.Sprintf("field_%d", i)
		}

		// 使用反射获取字段值（go-ethereum 把 Tuple 按顺序映射到 struct 字段）
		if i < rv.NumField() {
			fieldVal := rv.Field(i).Interface()
			result[name] = formatValue(registry, *elem, fieldVal, depth)
		}
	}

	return result
}
