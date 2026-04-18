package decoder

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testABI = `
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
    },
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

func TestEnhancedRegistry_New(t *testing.T) {
	registry := NewEnhancedRegistry()
	if registry == nil {
		t.Fatal("NewEnhancedRegistry returned nil")
	}
	if registry.MethodCount() != 0 {
		t.Errorf("Expected 0 methods, got %d", registry.MethodCount())
	}
}

func TestEnhancedRegistry_RegisterABIWithMetadata(t *testing.T) {
	registry := NewEnhancedRegistry()

	meta, err := registry.RegisterABIWithMetadata(testABI, "TestToken", "test")
	if err != nil {
		t.Fatalf("RegisterABIWithMetadata failed: %v", err)
	}

	if meta.Name != "TestToken" {
		t.Errorf("Expected name 'TestToken', got '%s'", meta.Name)
	}

	if meta.MethodCount != 2 {
		t.Errorf("Expected 2 methods, got %d", meta.MethodCount)
	}

	if registry.MethodCount() != 2 {
		t.Errorf("Expected registry to have 2 methods, got %d", registry.MethodCount())
	}

	if len(meta.Selectors) != 2 {
		t.Errorf("Expected 2 selectors, got %d", len(meta.Selectors))
	}
}

func TestEnhancedRegistry_Lookup(t *testing.T) {
	registry := NewEnhancedRegistry()

	_, err := registry.RegisterABIWithMetadata(testABI, "TestToken", "test")
	if err != nil {
		t.Fatalf("RegisterABIWithMetadata failed: %v", err)
	}

	transferSelector := "a9059cbb"
	method := registry.Lookup(transferSelector)
	if method == nil {
		t.Errorf("Lookup failed for selector %s", transferSelector)
	} else {
		if method.Name != "transfer" {
			t.Errorf("Expected method name 'transfer', got '%s'", method.Name)
		}
	}

	unknownSelector := "ffffffff"
	method = registry.Lookup(unknownSelector)
	if method != nil {
		t.Error("Lookup should return nil for unknown selector")
	}
}

func TestEnhancedRegistry_LookupWithAddress(t *testing.T) {
	registry := NewEnhancedRegistry()

	_, err := registry.RegisterABIWithMetadata(testABI, "TestToken", "test")
	if err != nil {
		t.Fatalf("RegisterABIWithMetadata failed: %v", err)
	}

	testAddress := "0x1234567890123456789012345678901234567890"
	err = registry.MapAddressToABI(testAddress, "TestToken")
	if err != nil {
		t.Fatalf("MapAddressToABI failed: %v", err)
	}

	transferSelector := "a9059cbb"
	method := registry.LookupWithAddress(transferSelector, testAddress)
	if method == nil {
		t.Errorf("LookupWithAddress failed for selector %s and address %s", transferSelector, testAddress)
	}

	method = registry.LookupWithAddress("ffffffff", testAddress)
	if method != nil {
		t.Error("LookupWithAddress should return nil for unknown selector")
	}
}

func TestEnhancedRegistry_MapAddressToABI_InvalidABI(t *testing.T) {
	registry := NewEnhancedRegistry()

	err := registry.MapAddressToABI("0x1234", "NonExistentABI")
	if err == nil {
		t.Error("MapAddressToABI should fail for non-existent ABI")
	}
}

func TestEnhancedRegistry_GetAllMetadata(t *testing.T) {
	registry := NewEnhancedRegistry()

	_, err := registry.RegisterABIWithMetadata(testABI, "TestToken", "test")
	if err != nil {
		t.Fatalf("RegisterABIWithMetadata failed: %v", err)
	}

	metadata := registry.GetAllMetadata()
	if len(metadata) != 1 {
		t.Errorf("Expected 1 metadata entry, got %d", len(metadata))
	}

	if _, exists := metadata["TestToken"]; !exists {
		t.Error("Expected 'TestToken' in metadata")
	}
}

func TestEnhancedRegistry_RemoveABI(t *testing.T) {
	registry := NewEnhancedRegistry()

	_, err := registry.RegisterABIWithMetadata(testABI, "TestToken", "test")
	if err != nil {
		t.Fatalf("RegisterABIWithMetadata failed: %v", err)
	}

	initialCount := registry.MethodCount()
	if initialCount != 2 {
		t.Errorf("Expected 2 methods, got %d", initialCount)
	}

	removed := registry.RemoveABI("TestToken")
	if !removed {
		t.Error("RemoveABI should return true for existing ABI")
	}

	if registry.MethodCount() != 0 {
		t.Errorf("Expected 0 methods after removal, got %d", registry.MethodCount())
	}

	removed = registry.RemoveABI("NonExistent")
	if removed {
		t.Error("RemoveABI should return false for non-existent ABI")
	}
}

func TestEnhancedRegistry_UnmapAddress(t *testing.T) {
	registry := NewEnhancedRegistry()

	_, err := registry.RegisterABIWithMetadata(testABI, "TestToken", "test")
	if err != nil {
		t.Fatalf("RegisterABIWithMetadata failed: %v", err)
	}

	testAddress := "0x1234567890123456789012345678901234567890"
	err = registry.MapAddressToABI(testAddress, "TestToken")
	if err != nil {
		t.Fatalf("MapAddressToABI failed: %v", err)
	}

	mappings := registry.GetAddressMappings()
	if len(mappings) != 1 {
		t.Errorf("Expected 1 address mapping, got %d", len(mappings))
	}

	unmapped := registry.UnmapAddress(testAddress)
	if !unmapped {
		t.Error("UnmapAddress should return true for mapped address")
	}

	mappings = registry.GetAddressMappings()
	if len(mappings) != 0 {
		t.Errorf("Expected 0 address mappings after unmap, got %d", len(mappings))
	}
}

func TestEnhancedRegistry_LoadDir(t *testing.T) {
	tmpDir := t.TempDir()

	abiFile := filepath.Join(tmpDir, "test_abi.json")
	err := os.WriteFile(abiFile, []byte(testABI), 0644)
	if err != nil {
		t.Fatalf("Failed to write test ABI file: %v", err)
	}

	registry := NewEnhancedRegistry()
	err = registry.LoadDir(tmpDir)
	if err != nil {
		t.Fatalf("LoadDir failed: %v", err)
	}

	if registry.MethodCount() != 2 {
		t.Errorf("Expected 2 methods after LoadDir, got %d", registry.MethodCount())
	}
}

func TestEnhancedRegistry_DumpSelectors(t *testing.T) {
	registry := NewEnhancedRegistry()

	_, err := registry.RegisterABIWithMetadata(testABI, "TestToken", "test")
	if err != nil {
		t.Fatalf("RegisterABIWithMetadata failed: %v", err)
	}

	selectors := registry.DumpSelectors()
	if len(selectors) != 2 {
		t.Errorf("Expected 2 selectors, got %d", len(selectors))
	}

	for sel, methodSig := range selectors {
		if !strings.HasPrefix(sel, "0x") {
			t.Errorf("Selector should start with '0x', got '%s'", sel)
		}
		if methodSig == "" {
			t.Error("Method signature should not be empty")
		}
	}
}

func TestEnhancedRegistry_AddressCaseInsensitive(t *testing.T) {
	registry := NewEnhancedRegistry()

	_, err := registry.RegisterABIWithMetadata(testABI, "TestToken", "test")
	if err != nil {
		t.Fatalf("RegisterABIWithMetadata failed: %v", err)
	}

	address1 := "0xABCDEF1234567890ABCDEF1234567890ABCDEF12"
	address2 := "0xabcdef1234567890abcdef1234567890abcdef12"

	err = registry.MapAddressToABI(address1, "TestToken")
	if err != nil {
		t.Fatalf("MapAddressToABI failed: %v", err)
	}

	transferSelector := "a9059cbb"
	method := registry.LookupWithAddress(transferSelector, address2)
	if method == nil {
		t.Error("LookupWithAddress should work with different case")
	}
}
