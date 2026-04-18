package decoder

import (
	"encoding/hex"
	"math/big"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
)

const testTransferABI = `
[
    {
        "constant": false,
        "inputs": [
            {"name": "_to", "type": "address"},
            {"name": "_value", "type": "uint256"}
        ],
        "name": "transfer",
        "outputs": [{"name": "", "type": "bool"}],
        "type": "function"
    }
]
`

const testApproveABI = `
[
    {
        "constant": false,
        "inputs": [
            {"name": "_spender", "type": "address"},
            {"name": "_value", "type": "uint256"}
        ],
        "name": "approve",
        "outputs": [{"name": "", "type": "bool"}],
        "type": "function"
    }
]
`

func buildTransferInput(to string, value string) string {
	parsedABI, _ := abi.JSON(strings.NewReader(testTransferABI))
	method := parsedABI.Methods["transfer"]

	toAddr := common.HexToAddress(to)
	valueInt, _ := new(big.Int).SetString(value, 10)

	packed, _ := method.Inputs.Pack(toAddr, valueInt)

	return "0x" + hex.EncodeToString(append(method.ID, packed...))
}

func TestDecodeInputEnhanced_Basic(t *testing.T) {
	registry := NewEnhancedRegistry()
	_, err := registry.RegisterABIWithMetadata(testTransferABI, "ERC20", "test")
	if err != nil {
		t.Fatalf("RegisterABIWithMetadata failed: %v", err)
	}

	toAddr := "0x1234567890123456789012345678901234567890"
	value := "1000000000000000000"
	inputHex := buildTransferInput(toAddr, value)

	ctx := NewDecodeContext("")
	result := DecodeInputEnhanced(registry, inputHex, ctx)

	if result == nil {
		t.Fatal("DecodeInputEnhanced returned nil")
	}

	if result.Method != "transfer" {
		t.Errorf("Expected method 'transfer', got '%s'", result.Method)
	}

	if result.Selector == "" {
		t.Error("Selector should not be empty")
	}

	if result.Args == nil {
		t.Error("Args should not be nil")
	}

	if to, ok := result.Args["_to"].(string); ok {
		if !strings.EqualFold(to, toAddr) {
			t.Errorf("Expected _to '%s', got '%s'", toAddr, to)
		}
	} else {
		t.Error("_to should be a string")
	}

	if val, ok := result.Args["_value"].(string); ok {
		if val != value {
			t.Errorf("Expected _value '%s', got '%s'", value, val)
		}
	} else {
		t.Error("_value should be a string")
	}
}

func TestDecodeInputEnhanced_UnknownSelector(t *testing.T) {
	registry := NewEnhancedRegistry()

	unknownInput := "0xffffffff0000000000000000000000001234567890123456789012345678901234567890"

	ctx := NewDecodeContext("")
	result := DecodeInputEnhanced(registry, unknownInput, ctx)

	if result != nil {
		t.Error("DecodeInputEnhanced should return nil for unknown selector")
	}

	if len(ctx.UnknownSelectors) != 1 {
		t.Errorf("Expected 1 unknown selector, got %d", len(ctx.UnknownSelectors))
	}

	if count, exists := ctx.UnknownSelectors["0xffffffff"]; !exists || count != 1 {
		t.Error("Unknown selector should be recorded")
	}
}

func TestDecodeInputEnhanced_ShortInput(t *testing.T) {
	registry := NewEnhancedRegistry()

	shortInputs := []string{
		"",
		"0x",
		"0x12",
		"0x123456",
	}

	for _, input := range shortInputs {
		ctx := NewDecodeContext("")
		result := DecodeInputEnhanced(registry, input, ctx)
		if result != nil {
			t.Errorf("DecodeInputEnhanced should return nil for short input: %s", input)
		}
	}
}

func TestDecodeContext_New(t *testing.T) {
	addr := "0x1234567890123456789012345678901234567890"
	ctx := NewDecodeContext(addr)

	if ctx.ContractAddress != strings.ToLower(addr) {
		t.Errorf("Expected contract address '%s', got '%s'", strings.ToLower(addr), ctx.ContractAddress)
	}

	if ctx.Depth != 0 {
		t.Errorf("Expected depth 0, got %d", ctx.Depth)
	}

	if ctx.UnknownSelectors == nil {
		t.Error("UnknownSelectors should be initialized")
	}
}

func TestDecodeContext_Fork(t *testing.T) {
	addr1 := "0x1234567890123456789012345678901234567890"
	ctx := NewDecodeContext(addr1)
	ctx.RecordUnknownSelector("0xffffffff")

	addr2 := "0xabcdef1234567890abcdef1234567890abcdef12"
	forked := ctx.Fork(addr2)

	if forked.ContractAddress != strings.ToLower(addr2) {
		t.Errorf("Expected forked contract address '%s', got '%s'", strings.ToLower(addr2), forked.ContractAddress)
	}

	if forked.Depth != 1 {
		t.Errorf("Expected forked depth 1, got %d", forked.Depth)
	}

	forked.RecordUnknownSelector("0x12345678")
	if len(ctx.UnknownSelectors) != 2 {
		t.Error("Forked context should share UnknownSelectors map with parent")
	}
}

func TestDecodeContext_RecordUnknownSelector(t *testing.T) {
	ctx := NewDecodeContext("")

	ctx.RecordUnknownSelector("0xffffffff")
	ctx.RecordUnknownSelector("0xffffffff")
	ctx.RecordUnknownSelector("0x12345678")

	if len(ctx.UnknownSelectors) != 2 {
		t.Errorf("Expected 2 unique unknown selectors, got %d", len(ctx.UnknownSelectors))
	}

	if ctx.UnknownSelectors["0xffffffff"] != 2 {
		t.Errorf("Expected selector 0xffffffff to be recorded 2 times, got %d", ctx.UnknownSelectors["0xffffffff"])
	}

	if ctx.UnknownSelectors["0x12345678"] != 1 {
		t.Errorf("Expected selector 0x12345678 to be recorded 1 time, got %d", ctx.UnknownSelectors["0x12345678"])
	}
}

func TestDecodeContext_RecordUnknownSelector_VariousFormats(t *testing.T) {
	ctx := NewDecodeContext("")

	formats := []string{
		"0xffffffff",
		"0XFFFFFFFF",
		"ffffffff",
		"FFFFFFFF",
	}

	for _, f := range formats {
		ctx.RecordUnknownSelector(f)
	}

	if len(ctx.UnknownSelectors) != 1 {
		t.Errorf("Expected 1 unique unknown selector (case insensitive), got %d", len(ctx.UnknownSelectors))
	}

	if ctx.UnknownSelectors["0xffffffff"] != 4 {
		t.Errorf("Expected selector to be recorded 4 times, got %d", ctx.UnknownSelectors["0xffffffff"])
	}
}

func TestDecodeInputEnhanced_WithAddressContext(t *testing.T) {
	registry := NewEnhancedRegistry()

	_, err := registry.RegisterABIWithMetadata(testTransferABI, "ERC20", "test")
	if err != nil {
		t.Fatalf("RegisterABIWithMetadata failed: %v", err)
	}

	_, err = registry.RegisterABIWithMetadata(testApproveABI, "Other", "test")
	if err != nil {
		t.Fatalf("RegisterABIWithMetadata failed: %v", err)
	}

	testAddr := "0x1234567890123456789012345678901234567890"
	err = registry.MapAddressToABI(testAddr, "ERC20")
	if err != nil {
		t.Fatalf("MapAddressToABI failed: %v", err)
	}

	toAddr := "0xabcdef1234567890abcdef1234567890abcdef12"
	value := "1000"
	inputHex := buildTransferInput(toAddr, value)

	ctx := NewDecodeContext(testAddr)
	result := DecodeInputEnhanced(registry, inputHex, ctx)

	if result == nil {
		t.Fatal("DecodeInputEnhanced with address context returned nil")
	}

	if result.Method != "transfer" {
		t.Errorf("Expected method 'transfer' with address context, got '%s'", result.Method)
	}
}

func TestEnhancedDecodedCall_Structure(t *testing.T) {
	registry := NewEnhancedRegistry()
	_, err := registry.RegisterABIWithMetadata(testTransferABI, "ERC20", "test")
	if err != nil {
		t.Fatalf("RegisterABIWithMetadata failed: %v", err)
	}

	testAddr := "0x1234567890123456789012345678901234567890"
	toAddr := "0xabcdef1234567890abcdef1234567890abcdef12"
	value := "1000"
	inputHex := buildTransferInput(toAddr, value)

	ctx := NewDecodeContext(testAddr)
	result := DecodeInputEnhanced(registry, inputHex, ctx)

	if result.Contract != strings.ToLower(testAddr) {
		t.Errorf("Expected contract '%s', got '%s'", strings.ToLower(testAddr), result.Contract)
	}

	if result.Selector == "" {
		t.Error("Selector should be set")
	}

	if !strings.HasPrefix(result.Selector, "0x") {
		t.Errorf("Selector should start with '0x', got '%s'", result.Selector)
	}

	if result.RawArgs == nil {
		t.Error("RawArgs should not be nil")
	}
}

func TestDecodeInputEnhanced_MaxDepth(t *testing.T) {
	registry := NewEnhancedRegistry()
	_, err := registry.RegisterABIWithMetadata(testTransferABI, "ERC20", "test")
	if err != nil {
		t.Fatalf("RegisterABIWithMetadata failed: %v", err)
	}

	toAddr := "0x1234567890123456789012345678901234567890"
	value := "1000"
	inputHex := buildTransferInput(toAddr, value)

	ctx := NewDecodeContext("")
	ctx.Depth = maxDecodeDepth

	result := DecodeInputEnhanced(registry, inputHex, ctx)
	if result != nil {
		t.Error("DecodeInputEnhanced should return nil when depth >= maxDecodeDepth")
	}
}

func TestNewDecodeContext_NormalizeAddress(t *testing.T) {
	testCases := []struct {
		input    string
		expected string
	}{
		{"0xABCDEF1234567890ABCDEF1234567890ABCDEF12", "0xabcdef1234567890abcdef1234567890abcdef12"},
		{"0xabcdef1234567890abcdef1234567890abcdef12", "0xabcdef1234567890abcdef1234567890abcdef12"},
		{"", ""},
	}

	for _, tc := range testCases {
		ctx := NewDecodeContext(tc.input)
		if ctx.ContractAddress != tc.expected {
			t.Errorf("For input '%s', expected address '%s', got '%s'", tc.input, tc.expected, ctx.ContractAddress)
		}
	}
}
