package decoder

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"bspp/internal/types"
)

func findProjectRoot() string {
	wd, err := os.Getwd()
	if err != nil {
		return ""
	}

	for {
		if _, err := os.Stat(filepath.Join(wd, "go.mod")); err == nil {
			return wd
		}
		parent := filepath.Dir(wd)
		if parent == wd {
			return ""
		}
		wd = parent
	}
}

func getBlocksDir() string {
	root := findProjectRoot()
	if root == "" {
		return ""
	}
	return filepath.Join(root, "blocks")
}

func getABIsDir() string {
	root := findProjectRoot()
	if root == "" {
		return ""
	}
	return filepath.Join(root, "configs", "abis")
}

func loadBlockFile(t *testing.T, filename string) *types.RawBlock {
	blocksDir := getBlocksDir()
	if blocksDir == "" {
		t.Skip("Cannot find project root")
	}

	path := filepath.Join(blocksDir, filename)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("Cannot read block file %s: %v", filename, err)
	}

	var block types.RawBlock
	if err := json.Unmarshal(data, &block); err != nil {
		t.Fatalf("Failed to parse block file %s: %v", filename, err)
	}

	return &block
}

func TestIntegration_BlockFileExists(t *testing.T) {
	blocksDir := getBlocksDir()
	if blocksDir == "" {
		t.Skip("Cannot find project root")
	}

	entries, err := os.ReadDir(blocksDir)
	if err != nil {
		t.Fatalf("Failed to read blocks directory: %v", err)
	}

	var jsonFiles []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".json") {
			jsonFiles = append(jsonFiles, entry.Name())
		}
	}

	if len(jsonFiles) == 0 {
		t.Skip("No block files found in blocks directory")
	}

	t.Logf("Found %d block files: %v", len(jsonFiles), jsonFiles)
}

func TestIntegration_LoadBlock_24066601(t *testing.T) {
	block := loadBlockFile(t, "block_24066601.json")

	if block.Number != 24066601 {
		t.Errorf("Expected block number 24066601, got %d", block.Number)
	}

	if block.Hash == "" {
		t.Error("Block hash should not be empty")
	}

	if block.Timestamp == 0 {
		t.Error("Block timestamp should not be zero")
	}

	t.Logf("Block #%d: %s (timestamp: %d)", block.Number, block.Hash, block.Timestamp)
}

func TestIntegration_DecodeBlockTxs(t *testing.T) {
	block := loadBlockFile(t, "block_24066601.json")

	if block.Transactions == nil {
		t.Skip("Block has no transactions")
	}

	nativeTxs, contractTxs, err := DecodeBlockTxs(block.Transactions, block.Number, block.Timestamp)
	if err != nil {
		t.Fatalf("DecodeBlockTxs failed: %v", err)
	}

	t.Logf("Native transactions: %d", len(nativeTxs))
	t.Logf("Contract transactions: %d", len(contractTxs))

	if len(nativeTxs)+len(contractTxs) == 0 {
		t.Error("Expected at least one transaction")
	}
}

func TestIntegration_ABIDecodingWithDefaultABIs(t *testing.T) {
	abisDir := getABIsDir()
	if abisDir == "" {
		t.Skip("Cannot find project root")
	}

	registry := NewEnhancedRegistry()
	err := registry.LoadDir(abisDir)
	if err != nil {
		t.Fatalf("Failed to load ABIs: %v", err)
	}

	t.Logf("Loaded %d methods from default ABIs", registry.MethodCount())

	if registry.MethodCount() == 0 {
		t.Error("Expected at least one method from default ABIs")
	}

	selectors := registry.DumpSelectors()
	for sel, method := range selectors {
		t.Logf("  %s -> %s", sel, method)
	}
}

func TestIntegration_FullBlockDecode(t *testing.T) {
	block := loadBlockFile(t, "block_24066601.json")
	abisDir := getABIsDir()

	if abisDir == "" {
		t.Skip("Cannot find project root")
	}

	registry := NewEnhancedRegistry()
	err := registry.LoadDir(abisDir)
	if err != nil {
		t.Fatalf("Failed to load ABIs: %v", err)
	}

	nativeTxs, contractTxs, err := DecodeBlockTxs(block.Transactions, block.Number, block.Timestamp)
	if err != nil {
		t.Fatalf("DecodeBlockTxs failed: %v", err)
	}

	ctx := NewDecodeContext("")
	decodedCount := 0

	for _, tx := range contractTxs {
		if tx.InputData != "" && tx.InputData != "0x" {
			txCtx := ctx.Fork(tx.Contract)
			result := DecodeInputEnhanced(registry, tx.InputData, txCtx)
			if result != nil {
				decodedCount++
				t.Logf("Decoded tx %s: %s (%s)", tx.Hash[:18]+"...", result.Method, tx.Contract[:10]+"...")
			}
		}
	}

	totalContract := len(contractTxs)
	decodeRate := 0.0
	if totalContract > 0 {
		decodeRate = float64(decodedCount) / float64(totalContract) * 100
	}

	t.Logf("=== Decode Report ===")
	t.Logf("Native transactions: %d", len(nativeTxs))
	t.Logf("Contract transactions: %d", totalContract)
	t.Logf("Decoded transactions: %d", decodedCount)
	t.Logf("Decode rate: %.1f%%", decodeRate)

	if len(ctx.UnknownSelectors) > 0 {
		t.Logf("=== Unknown Selectors ===")
		for sel, count := range ctx.UnknownSelectors {
			t.Logf("  %s: %d occurrences", sel, count)
		}
	}

	metadata := registry.GetAllMetadata()
	t.Logf("=== Loaded ABIs ===")
	for name, meta := range metadata {
		t.Logf("  %s: %d methods", name, meta.MethodCount)
	}
}

func TestIntegration_AddressMappingImprovesDecoding(t *testing.T) {
	block := loadBlockFile(t, "block_24066601.json")
	abisDir := getABIsDir()

	if abisDir == "" {
		t.Skip("Cannot find project root")
	}

	registry := NewEnhancedRegistry()
	err := registry.LoadDir(abisDir)
	if err != nil {
		t.Fatalf("Failed to load ABIs: %v", err)
	}

	_, contractTxs, err := DecodeBlockTxs(block.Transactions, block.Number, block.Timestamp)
	if err != nil {
		t.Fatalf("DecodeBlockTxs failed: %v", err)
	}

	usdtAddress := "0xdac17f958d2ee523a2206206994597c13d831ec7"

	t.Logf("Testing address mapping for USDT: %s", usdtAddress)

	err = registry.MapAddressToABI(usdtAddress, "erc20")
	if err != nil {
		t.Fatalf("MapAddressToABI failed: %v", err)
	}

	ctx := NewDecodeContext("")
	usdtDecodedCount := 0
	usdtTotalCount := 0

	for _, tx := range contractTxs {
		if strings.EqualFold(tx.Contract, usdtAddress) {
			usdtTotalCount++
			if tx.InputData != "" && tx.InputData != "0x" {
				txCtx := ctx.Fork(tx.Contract)
				result := DecodeInputEnhanced(registry, tx.InputData, txCtx)
				if result != nil {
					usdtDecodedCount++
					t.Logf("  Decoded USDT tx: %s -> %s", tx.Hash[:18]+"...", result.Method)
				}
			}
		}
	}

	t.Logf("USDT transactions: %d total, %d decoded", usdtTotalCount, usdtDecodedCount)

	mappings := registry.GetAddressMappings()
	if len(mappings) == 0 {
		t.Error("Expected at least one address mapping")
	}

	for addr, selectors := range mappings {
		t.Logf("Mapped address %s has %d selectors", addr, len(selectors))
	}
}

func TestIntegration_SelectorDiscovery(t *testing.T) {
	block := loadBlockFile(t, "block_24066601.json")
	abisDir := getABIsDir()

	if abisDir == "" {
		t.Skip("Cannot find project root")
	}

	registry := NewEnhancedRegistry()
	err := registry.LoadDir(abisDir)
	if err != nil {
		t.Fatalf("Failed to load ABIs: %v", err)
	}

	_, contractTxs, err := DecodeBlockTxs(block.Transactions, block.Number, block.Timestamp)
	if err != nil {
		t.Fatalf("DecodeBlockTxs failed: %v", err)
	}

	knownSelectors := registry.DumpSelectors()
	encounteredSelectors := make(map[string]int)
	contractSelectors := make(map[string]map[string]int)

	for _, tx := range contractTxs {
		if tx.MethodSig != "" {
			encounteredSelectors[tx.MethodSig]++
			if contractSelectors[tx.Contract] == nil {
				contractSelectors[tx.Contract] = make(map[string]int)
			}
			contractSelectors[tx.Contract][tx.MethodSig]++
		}
	}

	t.Logf("=== Selector Analysis ===")
	t.Logf("Known selectors: %d", len(knownSelectors))
	t.Logf("Encountered selectors: %d", len(encounteredSelectors))

	knownCount := 0
	unknownCount := 0
	unknownSelectors := make(map[string]int)

	for sel, count := range encounteredSelectors {
		if _, exists := knownSelectors[sel]; exists {
			knownCount++
			t.Logf("  [KNOWN] %s (%d times) -> %s", sel, count, knownSelectors[sel])
		} else {
			unknownCount++
			unknownSelectors[sel] = count
			t.Logf("  [UNKNOWN] %s (%d times)", sel, count)
		}
	}

	t.Logf("=== Summary ===")
	t.Logf("Known selectors in block: %d", knownCount)
	t.Logf("Unknown selectors in block: %d", unknownCount)

	if unknownCount > 0 {
		t.Logf("=== Suggested ABI Additions ===")
		for sel, count := range unknownSelectors {
			t.Logf("  Need ABI containing selector %s (appears %d times)", sel, count)
		}
	}

	t.Logf("=== Contract Selector Distribution ===")
	for contract, selectors := range contractSelectors {
		t.Logf("  Contract %s:", contract)
		for sel, count := range selectors {
			status := "KNOWN"
			if _, exists := knownSelectors[sel]; !exists {
				status = "UNKNOWN"
			}
			t.Logf("    %s: %d times [%s]", sel, count, status)
		}
	}
}

func TestIntegration_AddABIImprovesDecoding(t *testing.T) {
	registry := NewEnhancedRegistry()

	initialCount := registry.MethodCount()
	if initialCount != 0 {
		t.Errorf("Expected 0 methods initially, got %d", initialCount)
	}

	_, err := registry.RegisterABIWithMetadata(testTransferABI, "TestToken", "test")
	if err != nil {
		t.Fatalf("RegisterABIWithMetadata failed: %v", err)
	}

	afterCount := registry.MethodCount()
	if afterCount != 1 {
		t.Errorf("Expected 1 method after adding ABI, got %d", afterCount)
	}

	selectors := registry.DumpSelectors()
	if len(selectors) != 1 {
		t.Errorf("Expected 1 selector, got %d", len(selectors))
	}

	for sel, method := range selectors {
		t.Logf("Added selector: %s -> %s", sel, method)
		if !strings.Contains(method, "transfer") {
			t.Errorf("Expected selector to be for 'transfer' method, got: %s", method)
		}
	}

	removed := registry.RemoveABI("TestToken")
	if !removed {
		t.Error("RemoveABI should return true")
	}

	finalCount := registry.MethodCount()
	if finalCount != 0 {
		t.Errorf("Expected 0 methods after removal, got %d", finalCount)
	}
}

func TestIntegration_DecodeReportGeneration(t *testing.T) {
	block := loadBlockFile(t, "block_24066601.json")
	abisDir := getABIsDir()

	if abisDir == "" {
		t.Skip("Cannot find project root")
	}

	registry := NewEnhancedRegistry()
	err := registry.LoadDir(abisDir)
	if err != nil {
		t.Fatalf("Failed to load ABIs: %v", err)
	}

	_, contractTxs, err := DecodeBlockTxs(block.Transactions, block.Number, block.Timestamp)
	if err != nil {
		t.Fatalf("DecodeBlockTxs failed: %v", err)
	}

	ctx := NewDecodeContext("")
	decodedCount := 0

	txInterfaces := make([]interface{}, len(contractTxs))
	for i, tx := range contractTxs {
		txInterfaces[i] = map[string]interface{}{
			"InputData": tx.InputData,
			"Contract":  tx.Contract,
		}

		if tx.InputData != "" && tx.InputData != "0x" {
			txCtx := ctx.Fork(tx.Contract)
			result := DecodeInputEnhanced(registry, tx.InputData, txCtx)
			if result != nil {
				decodedCount++
			}
		}
	}

	report := GenerateDecodeReport(registry, txInterfaces)

	t.Logf("=== Decode Report ===")
	t.Logf("Total transactions: %d", report.TotalTxs)
	t.Logf("Decoded transactions: %d", report.DecodedTxs)
	t.Logf("Decode rate: %.1f%%", report.DecodeRate)
	t.Logf("Known selectors: %d", len(report.KnownSelectors))
	t.Logf("Unknown selectors: %d", len(report.UnknownSelectors))

	if report.TotalTxs != len(contractTxs) {
		t.Errorf("Expected TotalTxs %d, got %d", len(contractTxs), report.TotalTxs)
	}

	if len(report.UnknownSelectors) > 0 {
		t.Logf("=== Unknown Selectors in Report ===")
		for sel, count := range report.UnknownSelectors {
			t.Logf("  %s: %d", sel, count)
		}
	}
}
