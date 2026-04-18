package pipeline

import (
	"testing"

	"bspp/internal/config"
	"bspp/internal/types"
)

func strPtr(s string) *string { return &s }

func TestTxFilter_AllMode(t *testing.T) {
	f := NewTxFilter(&config.Config{Mode: "all"})
	if f.Enabled() {
		t.Error("all mode filter should not be enabled")
	}
}

func TestTxFilter_MatchAddress(t *testing.T) {
	f := NewTxFilter(&config.Config{
		Mode:            "filter",
		FilterAddresses: []string{"0xAAAA"},
	})

	match := &types.RawTx{From: "0xaaaa", To: strPtr("0xbbbb")}
	noMatch := &types.RawTx{From: "0xcccc", To: strPtr("0xdddd")}

	if !f.Match(match) {
		t.Error("expected address match")
	}
	if f.Match(noMatch) {
		t.Error("expected address no-match")
	}
}

func TestTxFilter_MatchSelector(t *testing.T) {
	f := NewTxFilter(&config.Config{
		Mode:            "filter",
		FilterSelectors: []string{"0xa9059cbb"},
	})

	match := &types.RawTx{Input: "0xa9059cbb000000"}
	noMatch := &types.RawTx{Input: "0xdeadbeef000000"}

	if !f.Match(match) {
		t.Error("expected selector match")
	}
	if f.Match(noMatch) {
		t.Error("expected selector no-match")
	}
}

func TestTxFilter_CombinedAND(t *testing.T) {
	// Both address AND selector must match
	f := NewTxFilter(&config.Config{
		Mode:            "filter",
		FilterAddresses: []string{"0xaaaa"},
		FilterSelectors: []string{"0xa9059cbb"},
	})

	// address matches but selector doesn't
	if f.Match(&types.RawTx{From: "0xaaaa", Input: "0xdeadbeef000000"}) {
		t.Error("should not match when selector does not match")
	}
	// selector matches but address doesn't
	if f.Match(&types.RawTx{From: "0xcccc", Input: "0xa9059cbb000000"}) {
		t.Error("should not match when address does not match")
	}
	// both match
	if !f.Match(&types.RawTx{From: "0xaaaa", Input: "0xa9059cbb000000"}) {
		t.Error("should match when both conditions satisfied")
	}
}

func TestTxFilter_MatchContract(t *testing.T) {
	f := NewTxFilter(&config.Config{
		Mode:            "filter",
		FilterContracts: []string{"0x7a250d5630b4cf539739df2c5dacb4c659f2488d"},
	})

	contractAddr := "0x7a250d5630b4cf539739df2c5dacb4c659f2488d"
	match := &types.ContractTx{Contract: contractAddr, MethodSig: "0xabc"}
	noMatch := &types.ContractTx{Contract: "0xother", MethodSig: "0xabc"}

	if !f.MatchContract(match) {
		t.Error("expected contract match")
	}
	if f.MatchContract(noMatch) {
		t.Error("expected contract no-match")
	}
}
