package ingest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"context"
)

func TestNewRPCSource(t *testing.T) {
	source := NewRPCSource("http://localhost:8545")
	if source == nil {
		t.Fatal("NewRPCSource returned nil")
	}
	if source.URL != "http://localhost:8545" {
		t.Errorf("Expected URL 'http://localhost:8545', got '%s'", source.URL)
	}
	if source.Client == nil {
		t.Error("Client should not be nil")
	}
}

func TestRPCSource_LatestBlockNumber(t *testing.T) {
	tests := []struct {
		name           string
		response       map[string]interface{}
		expectedNumber uint64
		expectError    bool
	}{
		{
			name:           "success",
			response:       map[string]interface{}{"jsonrpc": "2.0", "id": 1, "result": "0x123456"},
			expectedNumber: 0x123456,
			expectError:    false,
		},
		{
			name:           "zero block",
			response:       map[string]interface{}{"jsonrpc": "2.0", "id": 1, "result": "0x0"},
			expectedNumber: 0,
			expectError:    false,
		},
		{
			name:        "rpc error",
			response:    map[string]interface{}{"jsonrpc": "2.0", "id": 1, "error": map[string]interface{}{"code": -32600, "message": "Invalid Request"}},
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "POST" {
					t.Errorf("Expected POST method, got %s", r.Method)
				}
				if r.Header.Get("Content-Type") != "application/json" {
					t.Errorf("Expected Content-Type 'application/json', got '%s'", r.Header.Get("Content-Type"))
				}
				w.Header().Set("Content-Type", "application/json")
				json.NewEncoder(w).Encode(tt.response)
			}))
			defer server.Close()

			source := &RPCSource{
				URL:    server.URL,
				Client: server.Client(),
			}

			num, err := source.LatestBlockNumber(context.Background())

			if tt.expectError {
				if err == nil {
					t.Error("Expected error, got nil")
				}
			} else {
				if err != nil {
					t.Errorf("Unexpected error: %v", err)
				}
				if num != tt.expectedNumber {
					t.Errorf("Expected number %d, got %d", tt.expectedNumber, num)
				}
			}
		})
	}
}

func TestRPCSource_BlockByNumber(t *testing.T) {
	blockResponse := map[string]interface{}{
		"jsonrpc": "2.0",
		"id":      1,
		"result": map[string]interface{}{
			"number":       "0x16f3a29",
			"hash":         "0xd4283e81276039ecba929051b3304bc41cfe2ecf8be3eeead517fb4581e51839",
			"parentHash":   "0x019c8681bd5f3164c3071299af13bcc9c46436b33e88c84990bb9bc0ec7fb2d6",
			"timestamp":    "0x6948f067",
			"transactions": []interface{}{},
		},
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(blockResponse)
	}))
	defer server.Close()

	source := &RPCSource{
		URL:    server.URL,
		Client: server.Client(),
	}

	block, err := source.BlockByNumber(context.Background(), 0x16f3a29)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	if block.Number != 0x16f3a29 {
		t.Errorf("Expected block number 0x16f3a29, got 0x%x", block.Number)
	}

	if block.Hash != "0xd4283e81276039ecba929051b3304bc41cfe2ecf8be3eeead517fb4581e51839" {
		t.Errorf("Unexpected block hash")
	}

	if block.Timestamp != 0x6948f067 {
		t.Errorf("Expected timestamp 0x6948f067, got 0x%x", block.Timestamp)
	}
}

func TestRPCSource_BlockByNumber_RPCError(t *testing.T) {
	errorResponse := map[string]interface{}{
		"jsonrpc": "2.0",
		"id":      1,
		"error": map[string]interface{}{
			"code":    -32000,
			"message": "Block not found",
		},
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(errorResponse)
	}))
	defer server.Close()

	source := &RPCSource{
		URL:    server.URL,
		Client: server.Client(),
	}

	_, err := source.BlockByNumber(context.Background(), 0x123456789)
	if err == nil {
		t.Error("Expected error, got nil")
	}
}

func TestRPCSource_GetBlockReceipts(t *testing.T) {
	receiptsResponse := map[string]interface{}{
		"jsonrpc": "2.0",
		"id":      1,
		"result": []interface{}{
			map[string]interface{}{
				"transactionHash": "0x35e5bccb02ff62c926584925775128320f7370f8a2d712c057d80dbddbf02f47",
				"status":          "0x1",
				"gasUsed":         "0x5208",
			},
			map[string]interface{}{
				"transactionHash": "0xf0b728754c6ec08726549882eff298ade172b95b9c254412ae04957a08810f96",
				"status":          "0x1",
				"gasUsed":         "0x7d00",
			},
		},
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(receiptsResponse)
	}))
	defer server.Close()

	source := &RPCSource{
		URL:    server.URL,
		Client: server.Client(),
	}

	receipts, err := source.GetBlockReceipts(context.Background(), 0x16f3a29)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	if len(receipts) != 2 {
		t.Errorf("Expected 2 receipts, got %d", len(receipts))
	}

	hash1 := "0x35e5bccb02ff62c926584925775128320f7370f8a2d712c057d80dbddbf02f47"
	if r, exists := receipts[hash1]; !exists {
		t.Errorf("Expected receipt for hash %s", hash1)
	} else {
		if r.Status != "0x1" {
			t.Errorf("Expected status '0x1', got %s", r.Status)
		}
	}
}

func TestRPCSource_GetBlockReceipts_RPCError(t *testing.T) {
	errorResponse := map[string]interface{}{
		"jsonrpc": "2.0",
		"id":      1,
		"error": map[string]interface{}{
			"code":    -32601,
			"message": "Method not found",
		},
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(errorResponse)
	}))
	defer server.Close()

	source := &RPCSource{
		URL:    server.URL,
		Client: server.Client(),
	}

	_, err := source.GetBlockReceipts(context.Background(), 0x123456)
	if err == nil {
		t.Error("Expected error, got nil")
	}
}

func TestRPCSource_ContextCancellation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
			return
		}
	}))
	defer server.Close()

	source := &RPCSource{
		URL:    server.URL,
		Client: server.Client(),
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := source.LatestBlockNumber(ctx)
	if err == nil {
		t.Error("Expected error for cancelled context")
	}
}

func TestRPCSource_InvalidResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`invalid json {{{`))
	}))
	defer server.Close()

	source := &RPCSource{
		URL:    server.URL,
		Client: server.Client(),
	}

	_, err := source.LatestBlockNumber(context.Background())
	if err == nil {
		t.Error("Expected error for invalid JSON response")
	}
}

func TestRPCSource_InvalidBlockNumber(t *testing.T) {
	response := map[string]interface{}{
		"jsonrpc": "2.0",
		"id":      1,
		"result": map[string]interface{}{
			"number":       "not-a-hex-number",
			"hash":         "0xabc",
			"parentHash":   "0xdef",
			"timestamp":    "0x123",
			"transactions": []interface{}{},
		},
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(response)
	}))
	defer server.Close()

	source := &RPCSource{
		URL:    server.URL,
		Client: server.Client(),
	}

	_, err := source.BlockByNumber(context.Background(), 1)
	if err == nil {
		t.Error("Expected error for invalid block number format")
	}
}

func TestRPCSource_InvalidTimestamp(t *testing.T) {
	response := map[string]interface{}{
		"jsonrpc": "2.0",
		"id":      1,
		"result": map[string]interface{}{
			"number":       "0x1",
			"hash":         "0xabc",
			"parentHash":   "0xdef",
			"timestamp":    "not-a-hex-timestamp",
			"transactions": []interface{}{},
		},
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(response)
	}))
	defer server.Close()

	source := &RPCSource{
		URL:    server.URL,
		Client: server.Client(),
	}

	_, err := source.BlockByNumber(context.Background(), 1)
	if err == nil {
		t.Error("Expected error for invalid timestamp format")
	}
}
