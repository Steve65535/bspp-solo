package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func createTestServer(t *testing.T) (*Server, func()) {
	tmpDir := t.TempDir()

	configDir := filepath.Join(tmpDir, "configs")
	os.MkdirAll(configDir, 0755)

	blocksDir := filepath.Join(tmpDir, "blocks")
	os.MkdirAll(blocksDir, 0755)

	storagePath := filepath.Join(configDir, "abi_registry.json")

	srv := New(storagePath, blocksDir)
	return srv, func() {
		os.RemoveAll(tmpDir)
	}
}

func TestNewServer(t *testing.T) {
	srv, cleanup := createTestServer(t)
	defer cleanup()

	if srv == nil {
		t.Fatal("New() returned nil")
	}

	if srv.Registry() == nil {
		t.Error("Registry() returned nil")
	}
}

func TestServer_HandleHealth(t *testing.T) {
	srv, cleanup := createTestServer(t)
	defer cleanup()

	req := httptest.NewRequest("GET", "/health", nil)
	w := httptest.NewRecorder()

	srv.HandleHealth(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	if resp["status"] != "ok" {
		t.Errorf("Expected status 'ok', got %v", resp["status"])
	}
}

func TestServer_HandleGetSelectors(t *testing.T) {
	srv, cleanup := createTestServer(t)
	defer cleanup()

	testABI := `[{"inputs":[{"name":"_to","type":"address"}],"name":"transfer","type":"function"}]`
	srv.Registry().RegisterABIWithMetadata(testABI, "Test", "test")

	req := httptest.NewRequest("GET", "/api/selectors", nil)
	w := httptest.NewRecorder()

	srv.HandleGetSelectors(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	if resp["total_count"].(float64) < 1 {
		t.Error("Expected at least 1 selector")
	}
}

func TestServer_HandleGetABIs(t *testing.T) {
	srv, cleanup := createTestServer(t)
	defer cleanup()

	testABI := `[{"inputs":[{"name":"_to","type":"address"}],"name":"transfer","type":"function"}]`
	srv.Registry().RegisterABIWithMetadata(testABI, "TestABI", "test")

	req := httptest.NewRequest("GET", "/api/abis", nil)
	w := httptest.NewRecorder()

	srv.HandleGetABIs(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	abis := resp["abis"].(map[string]interface{})
	if _, exists := abis["TestABI"]; !exists {
		t.Error("Expected 'TestABI' in response")
	}
}

func TestServer_HandlePostABI(t *testing.T) {
	srv, cleanup := createTestServer(t)
	defer cleanup()

	testABI := []interface{}{
		map[string]interface{}{
			"inputs": []interface{}{
				map[string]interface{}{"name": "_to", "type": "address"},
			},
			"name": "transfer",
			"type": "function",
		},
	}

	body, _ := json.Marshal(map[string]interface{}{
		"name": "TestToken",
		"abi":  testABI,
	})

	req := httptest.NewRequest("POST", "/api/abi", bytes.NewReader(body))
	w := httptest.NewRecorder()

	srv.HandlePostABI(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d. Response: %s", w.Code, w.Body.String())
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	if resp["success"] != true {
		t.Error("Expected success to be true")
	}

	if srv.Registry().MethodCount() < 1 {
		t.Error("Expected at least 1 method in registry")
	}
}

func TestServer_HandlePostABI_Invalid(t *testing.T) {
	srv, cleanup := createTestServer(t)
	defer cleanup()

	tests := []struct {
		name        string
		body        map[string]interface{}
		expectedCode int
	}{
		{
			name:         "missing name",
			body:         map[string]interface{}{"abi": []interface{}{}},
			expectedCode: http.StatusBadRequest,
		},
		{
			name:         "missing abi",
			body:         map[string]interface{}{"name": "Test"},
			expectedCode: http.StatusBadRequest,
		},
		{
			name:         "empty body",
			body:         map[string]interface{}{},
			expectedCode: http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body, _ := json.Marshal(tt.body)
			req := httptest.NewRequest("POST", "/api/abi", bytes.NewReader(body))
			w := httptest.NewRecorder()

			srv.HandlePostABI(w, req)

			if w.Code != tt.expectedCode {
				t.Errorf("Expected status %d, got %d", tt.expectedCode, w.Code)
			}
		})
	}
}

func TestServer_HandleDeleteABI(t *testing.T) {
	srv, cleanup := createTestServer(t)
	defer cleanup()

	testABI := `[{"inputs":[{"name":"_to","type":"address"}],"name":"transfer","type":"function"}]`
	srv.Registry().RegisterABIWithMetadata(testABI, "ToDelete", "test")

	initialCount := srv.Registry().MethodCount()

	req := httptest.NewRequest("DELETE", "/api/abi?name=ToDelete", nil)
	w := httptest.NewRecorder()

	srv.HandleDeleteABI(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d. Response: %s", w.Code, w.Body.String())
	}

	if srv.Registry().MethodCount() >= initialCount {
		t.Error("Expected method count to decrease")
	}
}

func TestServer_HandleDeleteABI_NotFound(t *testing.T) {
	srv, cleanup := createTestServer(t)
	defer cleanup()

	req := httptest.NewRequest("DELETE", "/api/abi?name=NonExistent", nil)
	w := httptest.NewRecorder()

	srv.HandleDeleteABI(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Expected status 404, got %d", w.Code)
	}
}

func TestServer_HandleGetAddressMappings(t *testing.T) {
	srv, cleanup := createTestServer(t)
	defer cleanup()

	testABI := `[{"inputs":[{"name":"_to","type":"address"}],"name":"transfer","type":"function"}]`
	srv.Registry().RegisterABIWithMetadata(testABI, "TestToken", "test")
	srv.Registry().MapAddressToABI("0x1234567890123456789012345678901234567890", "TestToken")

	req := httptest.NewRequest("GET", "/api/address-mappings", nil)
	w := httptest.NewRecorder()

	srv.HandleGetAddressMappings(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	mappings := resp["mappings"].(map[string]interface{})
	if len(mappings) < 1 {
		t.Error("Expected at least 1 address mapping")
	}
}

func TestServer_HandlePostAddressMapping(t *testing.T) {
	srv, cleanup := createTestServer(t)
	defer cleanup()

	testABI := `[{"inputs":[{"name":"_to","type":"address"}],"name":"transfer","type":"function"}]`
	srv.Registry().RegisterABIWithMetadata(testABI, "TestToken", "test")

	body, _ := json.Marshal(map[string]interface{}{
		"address":  "0x1234567890123456789012345678901234567890",
		"abi_name": "TestToken",
	})

	req := httptest.NewRequest("POST", "/api/address-mappings", bytes.NewReader(body))
	w := httptest.NewRecorder()

	srv.HandlePostAddressMapping(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d. Response: %s", w.Code, w.Body.String())
	}

	mappings := srv.Registry().GetAddressMappings()
	if len(mappings) < 1 {
		t.Error("Expected address mapping to be added")
	}
}

func TestServer_HandlePostAddressMapping_Invalid(t *testing.T) {
	srv, cleanup := createTestServer(t)
	defer cleanup()

	tests := []struct {
		name          string
		body          map[string]interface{}
		expectedCode  int
		setupRegistry func()
	}{
		{
			name:          "missing address",
			body:          map[string]interface{}{"abi_name": "Test"},
			expectedCode:  http.StatusBadRequest,
			setupRegistry: func() {},
		},
		{
			name:          "missing abi_name",
			body:          map[string]interface{}{"address": "0x1234"},
			expectedCode:  http.StatusBadRequest,
			setupRegistry: func() {},
		},
		{
			name:          "non-existent abi",
			body:          map[string]interface{}{"address": "0x1234", "abi_name": "NonExistent"},
			expectedCode:  http.StatusBadRequest,
			setupRegistry: func() {},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.setupRegistry()
			body, _ := json.Marshal(tt.body)
			req := httptest.NewRequest("POST", "/api/address-mappings", bytes.NewReader(body))
			w := httptest.NewRecorder()

			srv.HandlePostAddressMapping(w, req)

			if w.Code != tt.expectedCode {
				t.Errorf("Expected status %d, got %d", tt.expectedCode, w.Code)
			}
		})
	}
}

func TestServer_HandleDeleteAddressMapping(t *testing.T) {
	srv, cleanup := createTestServer(t)
	defer cleanup()

	testABI := `[{"inputs":[{"name":"_to","type":"address"}],"name":"transfer","type":"function"}]`
	srv.Registry().RegisterABIWithMetadata(testABI, "TestToken", "test")
	testAddr := "0x1234567890123456789012345678901234567890"
	srv.Registry().MapAddressToABI(testAddr, "TestToken")

	req := httptest.NewRequest("DELETE", "/api/address-mappings?address="+testAddr, nil)
	w := httptest.NewRecorder()

	srv.HandleDeleteAddressMapping(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}
}

func TestServer_HandleDecode(t *testing.T) {
	srv, cleanup := createTestServer(t)
	defer cleanup()

	testABI := `[{
		"inputs": [
			{"name": "_to", "type": "address"},
			{"name": "_value", "type": "uint256"}
		],
		"name": "transfer",
		"type": "function"
	}]`
	srv.Registry().RegisterABIWithMetadata(testABI, "ERC20", "test")

	transferInput := "0xa9059cbb00000000000000000000000014eeb09eb677e14008f11a7a0a313b0f5fac1fce0000000000000000000000000000000000000000000000000000000045074644"

	body, _ := json.Marshal(map[string]interface{}{
		"input_data": transferInput,
	})

	req := httptest.NewRequest("POST", "/api/decode", bytes.NewReader(body))
	w := httptest.NewRecorder()

	srv.HandleDecode(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d. Response: %s", w.Code, w.Body.String())
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	decoded := resp["decoded"]
	if decoded == nil {
		t.Error("Expected decoded result")
	}
}

func TestServer_HandleGetBlocks(t *testing.T) {
	srv, cleanup := createTestServer(t)
	defer cleanup()

	req := httptest.NewRequest("GET", "/api/blocks", nil)
	w := httptest.NewRecorder()

	srv.HandleGetBlocks(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	if _, exists := resp["blocks"]; !exists {
		t.Error("Expected 'blocks' in response")
	}
}

func TestServer_Handler(t *testing.T) {
	srv, cleanup := createTestServer(t)
	defer cleanup()

	handler := srv.Handler()

	if handler == nil {
		t.Fatal("Handler() returned nil")
	}

	tests := []struct {
		path         string
		method       string
		expectedCode int
	}{
		{"/health", "GET", http.StatusOK},
		{"/api/selectors", "GET", http.StatusOK},
		{"/api/abis", "GET", http.StatusOK},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.path, nil)
			w := httptest.NewRecorder()

			handler.ServeHTTP(w, req)

			if w.Code != tt.expectedCode {
				t.Errorf("Expected status %d for %s, got %d", tt.expectedCode, tt.path, w.Code)
			}
		})
	}
}

func TestServer_Options(t *testing.T) {
	srv, cleanup := createTestServer(t)
	defer cleanup()

	handler := srv.Handler()

	req := httptest.NewRequest("OPTIONS", "/api/selectors", nil)
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200 for OPTIONS, got %d", w.Code)
	}

	corsOrigin := w.Header().Get("Access-Control-Allow-Origin")
	if corsOrigin != "*" {
		t.Errorf("Expected CORS header '*', got '%s'", corsOrigin)
	}
}
