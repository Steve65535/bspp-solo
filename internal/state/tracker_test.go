package state

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"bspp/internal/types"
)

type mockDB struct {
	upsertCalls int
	lastStorage *types.StorageVar
}

func (m *mockDB) UpsertStorageVar(ctx context.Context, sv *types.StorageVar) error {
	m.upsertCalls++
	m.lastStorage = sv
	return nil
}

func TestNewTracker(t *testing.T) {
	tracker := NewTracker("http://localhost:8545", http.DefaultClient, nil)
	if tracker == nil {
		t.Fatal("NewTracker returned nil")
	}
}

func TestTracker_Watch(t *testing.T) {
	tracker := NewTracker("http://localhost:8545", http.DefaultClient, nil)

	vars := []WatchedVar{
		{
			VariableName: "balanceOf",
			SlotKeys:     []string{"0x0000000000000000000000001111111111111111"},
		},
	}

	contract := "0x1234567890123456789012345678901234567890"
	tracker.Watch(contract, vars)

	if len(tracker.watches) != 1 {
		t.Errorf("Expected 1 watch, got %d", len(tracker.watches))
	}

	if _, exists := tracker.watches[contract]; !exists {
		t.Error("Expected watch for contract")
	}
}

func TestTracker_Watch_CaseInsensitive(t *testing.T) {
	tracker := NewTracker("http://localhost:8545", http.DefaultClient, nil)

	vars := []WatchedVar{
		{
			VariableName: "balanceOf",
			SlotKeys:     []string{"0x0000000000000000000000001111111111111111"},
		},
	}

	contract := "0xABCDEF7890123456789012345678901234567890"
	tracker.Watch(contract, vars)

	lowercase := "0xabcdef7890123456789012345678901234567890"
	if _, exists := tracker.watches[lowercase]; !exists {
		t.Error("Expected watch to be stored in lowercase")
	}
}

func TestTracker_getStorageAt_Success(t *testing.T) {
	expectedValue := "0x0000000000000000000000000000000000000000000000000000000000000123"

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			t.Errorf("Expected POST, got %s", r.Method)
		}

		var req map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("Failed to decode request: %v", err)
		}

		if req["method"] != "eth_getStorageAt" {
			t.Errorf("Expected eth_getStorageAt, got %v", req["method"])
		}

		resp := map[string]interface{}{
			"jsonrpc": "2.0",
			"id":      1,
			"result":  expectedValue,
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	tracker := NewTracker(server.URL, server.Client(), nil)

	value, err := tracker.getStorageAt(context.Background(),
		"0x1234567890123456789012345678901234567890",
		"0x0",
		"0x123456")

	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	if value != expectedValue {
		t.Errorf("Expected value %s, got %s", expectedValue, value)
	}
}

func TestTracker_getStorageAt_RPCError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := map[string]interface{}{
			"jsonrpc": "2.0",
			"id":      1,
			"error": map[string]interface{}{
				"code":    -32602,
				"message": "Invalid params",
			},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	tracker := NewTracker(server.URL, server.Client(), nil)

	_, err := tracker.getStorageAt(context.Background(),
		"0x1234567890123456789012345678901234567890",
		"0x0",
		"0x123456")

	if err == nil {
		t.Error("Expected error, got nil")
	}
}

func TestTracker_getStorageAt_InvalidResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`not valid json {{{`))
	}))
	defer server.Close()

	tracker := NewTracker(server.URL, server.Client(), nil)

	_, err := tracker.getStorageAt(context.Background(),
		"0x1234", "0x0", "0x1")

	if err == nil {
		t.Error("Expected error for invalid JSON")
	}
}

func TestTracker_TrackFromAccessList(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := map[string]interface{}{
			"jsonrpc": "2.0",
			"id":      1,
			"result":  "0x0000000000000000000000000000000000000000000000000000000000000456",
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	tracker := NewTracker(server.URL, server.Client(), nil)

	accessList := []types.AccessListEntry{
		{
			Address: "0xABCDEF7890123456789012345678901234567890",
			StorageKeys: []string{
				"0x0000000000000000000000000000000000000000000000000000000000000000",
				"0x0000000000000000000000000000000000000000000000000000000000000001",
			},
		},
	}

	vars, err := tracker.TrackFromAccessList(context.Background(), accessList, 0x123456)

	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	if len(vars) != 2 {
		t.Errorf("Expected 2 storage vars, got %d", len(vars))
	}

	for _, sv := range vars {
		if sv.BlockNumber != 0x123456 {
			t.Errorf("Expected block number 0x123456, got 0x%x", sv.BlockNumber)
		}
		if sv.VariableName != "slot" {
			t.Errorf("Expected variable name 'slot', got '%s'", sv.VariableName)
		}
		if sv.Value != "0x0000000000000000000000000000000000000000000000000000000000000456" {
			t.Errorf("Unexpected value: %s", sv.Value)
		}
	}
}

func TestTracker_TrackFromAccessList_Empty(t *testing.T) {
	tracker := NewTracker("http://localhost:8545", http.DefaultClient, nil)

	vars, err := tracker.TrackFromAccessList(context.Background(), nil, 0x123456)

	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	if len(vars) != 0 {
		t.Errorf("Expected 0 vars for empty access list, got %d", len(vars))
	}
}

func TestTracker_ContextCancellation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
			return
		}
	}))
	defer server.Close()

	tracker := NewTracker(server.URL, server.Client(), nil)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := tracker.getStorageAt(ctx, "0x1234", "0x0", "0x1")

	if err == nil {
		t.Error("Expected error for cancelled context")
	}
}
