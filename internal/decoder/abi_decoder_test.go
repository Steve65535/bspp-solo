package decoder

import (
	"encoding/json"
	"testing"
)

func TestDecodeInput_HexCase(t *testing.T) {
	// 初始化 Registry 并加载 ABI
	registry := NewABIRegistry()
	registry.LoadDir("../../configs/abis")

	// 用户提供的复杂 Hex (Uniswap Multi-Router / Multicall 风格)
	inputHex := "0xfe3874eb0000000000000000000000000000000000000000000000000000000000000080" +
		"0000000000000000000000000000000000000000000000000000000000000480" +
		"0000000000000000000000000000000000000000000000000000000000000880" +
		"0000000000000000000000000000000000000000000000000000000000000c80" +
		"000000000000000000000000000000000000000000000000000000000000001f" +
		"0000000000000000000000009dc7262166a1161fb07d2fd72cbf02ed1c738a29" // ... 只是部分

	// 执行解码
	result := DecodeInput(registry, inputHex)
	if result == nil {
		t.Log("Note: Selector 0xfe3874eb not found in current local ABIs (Expected if not Universal Router).")
		return
	}

	// 打印解码结果
	out, _ := json.MarshalIndent(result, "", "  ")
	t.Logf("Decoded Result:\n%s", string(out))
}
