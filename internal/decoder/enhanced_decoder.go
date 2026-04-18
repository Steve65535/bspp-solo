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

type DecodeContext struct {
	ContractAddress string
	Depth           int
	ParentMethod    string
	UnknownSelectors map[string]int
}

func NewDecodeContext(contractAddr string) *DecodeContext {
	return &DecodeContext{
		ContractAddress:  strings.ToLower(contractAddr),
		Depth:            0,
		UnknownSelectors: make(map[string]int),
	}
}

func (ctx *DecodeContext) RecordUnknownSelector(selector string) {
	selector = strings.ToLower(selector)
	selector = strings.TrimPrefix(selector, "0x")
	if len(selector) >= 8 {
		selector = selector[:8]
	}
	ctx.UnknownSelectors["0x"+selector]++
}

func (ctx *DecodeContext) Fork(newAddr string) *DecodeContext {
	return &DecodeContext{
		ContractAddress:  strings.ToLower(newAddr),
		Depth:            ctx.Depth + 1,
		ParentMethod:     ctx.ParentMethod,
		UnknownSelectors: ctx.UnknownSelectors,
	}
}

type EnhancedDecodedCall struct {
	Method         string                 `json:"method"`
	Selector       string                 `json:"selector"`
	Contract       string                 `json:"contract,omitempty"`
	Args           map[string]interface{} `json:"args"`
	RawArgs        []interface{}          `json:"raw_args,omitempty"`
	DecodeFailures []string               `json:"decode_failures,omitempty"`
}

func DecodeInputEnhanced(registry *EnhancedRegistry, inputHex string, ctx *DecodeContext) *EnhancedDecodedCall {
	if ctx == nil {
		ctx = NewDecodeContext("")
	}
	return decodeInputEnhancedRecursive(registry, inputHex, ctx)
}

func decodeInputEnhancedRecursive(registry *EnhancedRegistry, inputHex string, ctx *DecodeContext) *EnhancedDecodedCall {
	if ctx.Depth >= maxDecodeDepth {
		return nil
	}

	inputHex = strings.TrimPrefix(inputHex, "0x")
	if len(inputHex) < 8 {
		return nil
	}

	selector := inputHex[:8]
	fullSelector := "0x" + selector

	method := registry.LookupWithAddress(selector, ctx.ContractAddress)
	if method == nil {
		ctx.RecordUnknownSelector(selector)
		return nil
	}

	data, err := hex.DecodeString(inputHex[8:])
	if err != nil {
		return nil
	}

	values, err := method.Inputs.Unpack(data)
	if err != nil {
		return nil
	}

	args := make(map[string]interface{})
	var rawArgs []interface{}
	var failures []string

	for i, input := range method.Inputs {
		if i >= len(values) {
			break
		}

		formatted, failReason := formatValueEnhanced(registry, input.Type, values[i], ctx)
		if failReason != "" {
			failures = append(failures, fmt.Sprintf("%s: %s", input.Name, failReason))
		}
		args[input.Name] = formatted
		rawArgs = append(rawArgs, values[i])
	}

	return &EnhancedDecodedCall{
		Method:         method.Name,
		Selector:       fullSelector,
		Contract:       ctx.ContractAddress,
		Args:           args,
		RawArgs:        rawArgs,
		DecodeFailures: failures,
	}
}

func formatValueEnhanced(registry *EnhancedRegistry, abiType abi.Type, value interface{}, ctx *DecodeContext) (interface{}, string) {
	if value == nil {
		return nil, ""
	}

	switch abiType.T {
	case abi.AddressTy:
		if addr, ok := value.(common.Address); ok {
			return strings.ToLower(addr.Hex()), ""
		}
		return fmt.Sprintf("%v", value), ""

	case abi.UintTy, abi.IntTy:
		rv := reflect.ValueOf(value)
		if rv.Kind() == reflect.Ptr && !rv.IsNil() {
			if bi, ok := value.(*big.Int); ok {
				return bi.String(), ""
			}
		}
		return fmt.Sprintf("%v", value), ""

	case abi.BoolTy:
		return value, ""

	case abi.StringTy:
		return value, ""

	case abi.BytesTy:
		if bs, ok := value.([]byte); ok {
			hexStr := "0x" + hex.EncodeToString(bs)

			if len(bs) >= 4 {
				subCtx := ctx.Fork(ctx.ContractAddress)
				if sub := decodeInputEnhancedRecursive(registry, hexStr, subCtx); sub != nil {
					return sub, ""
				}
			}
			return hexStr, ""
		}
		return fmt.Sprintf("%v", value), "invalid bytes type"

	case abi.FixedBytesTy:
		if bs, ok := value.([]byte); ok {
			return "0x" + hex.EncodeToString(bs), ""
		}
		return fmt.Sprintf("0x%x", value), ""

	case abi.SliceTy, abi.ArrayTy:
		return formatSliceEnhanced(registry, abiType, value, ctx)

	case abi.TupleTy:
		return formatTupleEnhanced(registry, abiType, value, ctx)

	default:
		return fmt.Sprintf("%v", value), fmt.Sprintf("unknown type: %v", abiType.T)
	}
}

func formatSliceEnhanced(registry *EnhancedRegistry, abiType abi.Type, value interface{}, ctx *DecodeContext) (interface{}, string) {
	rv := reflect.ValueOf(value)
	if rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array {
		return fmt.Sprintf("%v", value), "not a slice/array"
	}

	result := make([]interface{}, rv.Len())
	var failures []string

	for i := 0; i < rv.Len(); i++ {
		elem, fail := formatValueEnhanced(registry, *abiType.Elem, rv.Index(i).Interface(), ctx)
		if fail != "" {
			failures = append(failures, fmt.Sprintf("[%d]: %s", i, fail))
		}
		result[i] = elem
	}

	if len(failures) > 0 {
		return result, strings.Join(failures, "; ")
	}
	return result, ""
}

func formatTupleEnhanced(registry *EnhancedRegistry, abiType abi.Type, value interface{}, ctx *DecodeContext) (interface{}, string) {
	rv := reflect.ValueOf(value)

	if rv.Kind() == reflect.Ptr {
		rv = rv.Elem()
	}

	if rv.Kind() != reflect.Struct {
		return fmt.Sprintf("%v", value), "not a struct"
	}

	result := make(map[string]interface{})
	var failures []string

	for i, elem := range abiType.TupleElems {
		name := ""
		if i < len(abiType.TupleRawNames) {
			name = abiType.TupleRawNames[i]
		}
		if name == "" {
			name = fmt.Sprintf("field_%d", i)
		}

		if i < rv.NumField() {
			fieldVal := rv.Field(i).Interface()
			formatted, fail := formatValueEnhanced(registry, *elem, fieldVal, ctx)
			if fail != "" {
				failures = append(failures, fmt.Sprintf("%s: %s", name, fail))
			}
			result[name] = formatted
		} else {
			failures = append(failures, fmt.Sprintf("%s: field missing", name))
		}
	}

	if len(failures) > 0 {
		return result, strings.Join(failures, "; ")
	}
	return result, ""
}

func DecodeMulticallPattern(registry *EnhancedRegistry, inputHex string, ctx *DecodeContext, targetAddresses []string) *EnhancedDecodedCall {
	if ctx == nil {
		ctx = NewDecodeContext("")
	}

	baseResult := decodeInputEnhancedRecursive(registry, inputHex, ctx)
	if baseResult == nil {
		return nil
	}

	if calls, ok := baseResult.Args["calls"].([]interface{}); ok && len(targetAddresses) > 0 {
		for i, call := range calls {
			if callMap, ok := call.(map[string]interface{}); ok {
				var targetAddr string
				if i < len(targetAddresses) {
					targetAddr = targetAddresses[i]
				}

				if data, ok := callMap["data"].(string); ok && strings.HasPrefix(data, "0x") {
					subCtx := ctx.Fork(targetAddr)
					if decoded := decodeInputEnhancedRecursive(registry, data, subCtx); decoded != nil {
						callMap["_decoded"] = decoded
					}
				}
			}
		}
	}

	return baseResult
}

type DecodeReport struct {
	TotalTxs          int               `json:"total_txs"`
	DecodedTxs        int               `json:"decoded_txs"`
	UnknownSelectors  map[string]int    `json:"unknown_selectors"`
	KnownSelectors    map[string]string `json:"known_selectors"`
	DecodeRate        float64           `json:"decode_rate"`
}

func GenerateDecodeReport(registry *EnhancedRegistry, contractTxs []interface{}) *DecodeReport {
	ctx := NewDecodeContext("")
	decodedCount := 0

	for _, tx := range contractTxs {
		var inputData string
		var contractAddr string

		switch v := tx.(type) {
		case map[string]interface{}:
			if input, ok := v["InputData"].(string); ok {
				inputData = input
			}
			if addr, ok := v["Contract"].(string); ok {
				contractAddr = addr
			}
		}

		if inputData != "" && inputData != "0x" {
			txCtx := ctx.Fork(contractAddr)
			if DecodeInputEnhanced(registry, inputData, txCtx) != nil {
				decodedCount++
			}
		}
	}

	total := len(contractTxs)
	rate := 0.0
	if total > 0 {
		rate = float64(decodedCount) / float64(total) * 100
	}

	return &DecodeReport{
		TotalTxs:         total,
		DecodedTxs:       decodedCount,
		UnknownSelectors: ctx.UnknownSelectors,
		KnownSelectors:   registry.DumpSelectors(),
		DecodeRate:       rate,
	}
}
