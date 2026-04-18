package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"bspp/internal/decoder"
)

type Server struct {
	registry    *decoder.EnhancedRegistry
	storagePath string
	blocksDir   string
}

func New(storagePath, blocksDir string) *Server {
	registry := decoder.NewEnhancedRegistryWithStorage(storagePath)

	abiDir := filepath.Join(filepath.Dir(storagePath), "abis")
	if info, err := os.Stat(abiDir); err == nil && info.IsDir() {
		registry.LoadDir(abiDir)
	}

	return &Server{
		registry:    registry,
		storagePath: storagePath,
		blocksDir:   blocksDir,
	}
}

func (s *Server) Registry() *decoder.EnhancedRegistry {
	return s.registry
}

func (s *Server) respondJSON(w http.ResponseWriter, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	json.NewEncoder(w).Encode(data)
}

func (s *Server) respondError(w http.ResponseWriter, code int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"error": message,
		"code":  code,
	})
}

func (s *Server) handleOptions(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	w.WriteHeader(http.StatusOK)
}

func (s *Server) HandleGetSelectors(w http.ResponseWriter, r *http.Request) {
	if r.Method == "OPTIONS" {
		s.handleOptions(w, r)
		return
	}

	selectors := s.registry.DumpSelectors()
	s.respondJSON(w, map[string]interface{}{
		"selectors":   selectors,
		"total_count": len(selectors),
	})
}

func (s *Server) HandleGetABIs(w http.ResponseWriter, r *http.Request) {
	if r.Method == "OPTIONS" {
		s.handleOptions(w, r)
		return
	}

	metadata := s.registry.GetAllMetadata()
	s.respondJSON(w, map[string]interface{}{
		"abis":        metadata,
		"total_count": len(metadata),
	})
}

func (s *Server) HandlePostABI(w http.ResponseWriter, r *http.Request) {
	if r.Method == "OPTIONS" {
		s.handleOptions(w, r)
		return
	}

	if r.Method != "POST" {
		s.respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req struct {
		Name string          `json:"name"`
		ABI  json.RawMessage `json:"abi"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.Name == "" {
		s.respondError(w, http.StatusBadRequest, "name is required")
		return
	}

	if len(req.ABI) == 0 {
		s.respondError(w, http.StatusBadRequest, "abi is required")
		return
	}

	meta, err := s.registry.RegisterABIWithMetadata(string(req.ABI), req.Name, "api")
	if err != nil {
		s.respondError(w, http.StatusBadRequest, fmt.Sprintf("failed to register abi: %v", err))
		return
	}

	if s.storagePath != "" {
		s.registry.SaveToStorage()
	}

	s.respondJSON(w, map[string]interface{}{
		"success": true,
		"abi":     meta,
	})
}

func (s *Server) HandleDeleteABI(w http.ResponseWriter, r *http.Request) {
	if r.Method == "OPTIONS" {
		s.handleOptions(w, r)
		return
	}

	if r.Method != "DELETE" {
		s.respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	name := r.URL.Query().Get("name")
	if name == "" {
		s.respondError(w, http.StatusBadRequest, "name parameter is required")
		return
	}

	removed := s.registry.RemoveABI(name)
	if !removed {
		s.respondError(w, http.StatusNotFound, "abi not found")
		return
	}

	if s.storagePath != "" {
		s.registry.SaveToStorage()
	}

	s.respondJSON(w, map[string]interface{}{
		"success": true,
		"removed": name,
	})
}

func (s *Server) HandleGetAddressMappings(w http.ResponseWriter, r *http.Request) {
	if r.Method == "OPTIONS" {
		s.handleOptions(w, r)
		return
	}

	mappings := s.registry.GetAddressMappings()
	s.respondJSON(w, map[string]interface{}{
		"mappings":    mappings,
		"total_count": len(mappings),
	})
}

func (s *Server) HandlePostAddressMapping(w http.ResponseWriter, r *http.Request) {
	if r.Method == "OPTIONS" {
		s.handleOptions(w, r)
		return
	}

	if r.Method != "POST" {
		s.respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req struct {
		Address string `json:"address"`
		ABIName string `json:"abi_name"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.Address == "" || req.ABIName == "" {
		s.respondError(w, http.StatusBadRequest, "address and abi_name are required")
		return
	}

	if err := s.registry.MapAddressToABI(req.Address, req.ABIName); err != nil {
		s.respondError(w, http.StatusBadRequest, fmt.Sprintf("failed to map address: %v", err))
		return
	}

	if s.storagePath != "" {
		s.registry.SaveToStorage()
	}

	s.respondJSON(w, map[string]interface{}{
		"success": true,
		"address": req.Address,
		"abi":     req.ABIName,
	})
}

func (s *Server) HandleDeleteAddressMapping(w http.ResponseWriter, r *http.Request) {
	if r.Method == "OPTIONS" {
		s.handleOptions(w, r)
		return
	}

	if r.Method != "DELETE" {
		s.respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	address := r.URL.Query().Get("address")
	if address == "" {
		s.respondError(w, http.StatusBadRequest, "address parameter is required")
		return
	}

	removed := s.registry.UnmapAddress(address)
	if !removed {
		s.respondError(w, http.StatusNotFound, "address mapping not found")
		return
	}

	if s.storagePath != "" {
		s.registry.SaveToStorage()
	}

	s.respondJSON(w, map[string]interface{}{
		"success": true,
		"removed": address,
	})
}

func (s *Server) HandleDecode(w http.ResponseWriter, r *http.Request) {
	if r.Method == "OPTIONS" {
		s.handleOptions(w, r)
		return
	}

	if r.Method != "POST" {
		s.respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req struct {
		InputData       string `json:"input_data"`
		ContractAddress string `json:"contract_address"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.InputData == "" {
		s.respondError(w, http.StatusBadRequest, "input_data is required")
		return
	}

	ctx := decoder.NewDecodeContext(req.ContractAddress)
	result := decoder.DecodeInputEnhanced(s.registry, req.InputData, ctx)

	if result == nil {
		s.respondJSON(w, map[string]interface{}{
			"decoded":           nil,
			"unknown_selectors": ctx.UnknownSelectors,
			"message":           "could not decode input data - unknown selector",
		})
		return
	}

	s.respondJSON(w, map[string]interface{}{
		"decoded":           result,
		"unknown_selectors": ctx.UnknownSelectors,
	})
}

func (s *Server) HandleGetBlocks(w http.ResponseWriter, r *http.Request) {
	if r.Method == "OPTIONS" {
		s.handleOptions(w, r)
		return
	}

	entries, err := os.ReadDir(s.blocksDir)
	if err != nil {
		s.respondError(w, http.StatusInternalServerError, fmt.Sprintf("failed to read blocks directory: %v", err))
		return
	}

	var blocks []map[string]interface{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}

		path := filepath.Join(s.blocksDir, entry.Name())
		info, err := os.Stat(path)
		if err != nil {
			continue
		}

		var blockNum string
		if strings.HasPrefix(entry.Name(), "block_") {
			blockNum = strings.TrimSuffix(strings.TrimPrefix(entry.Name(), "block_"), ".json")
		}

		blocks = append(blocks, map[string]interface{}{
			"filename":    entry.Name(),
			"block_num":   blockNum,
			"size":        info.Size(),
			"modified_at": info.ModTime(),
		})
	}

	s.respondJSON(w, map[string]interface{}{
		"blocks": blocks,
		"count":  len(blocks),
	})
}

func (s *Server) HandleTestBlock(w http.ResponseWriter, r *http.Request) {
	if r.Method == "OPTIONS" {
		s.handleOptions(w, r)
		return
	}

	if r.Method != "POST" {
		s.respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req struct {
		Filename string `json:"filename"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.Filename == "" {
		s.respondError(w, http.StatusBadRequest, "filename is required")
		return
	}

	path := filepath.Join(s.blocksDir, req.Filename)
	if _, err := os.Stat(path); err != nil {
		s.respondError(w, http.StatusNotFound, "block file not found")
		return
	}

	data, err := os.ReadFile(path)
	if err != nil {
		s.respondError(w, http.StatusInternalServerError, fmt.Sprintf("failed to read block file: %v", err))
		return
	}

	var block struct {
		Number       uint64 `json:"Number"`
		Hash         string `json:"Hash"`
		Timestamp    uint64 `json:"Timestamp"`
		Transactions []struct {
			Hash  string  `json:"hash"`
			From  string  `json:"from"`
			To    *string `json:"to"`
			Input string  `json:"input"`
			Value string  `json:"value"`
		} `json:"Transactions"`
	}

	if err := json.Unmarshal(data, &block); err != nil {
		s.respondError(w, http.StatusInternalServerError, fmt.Sprintf("failed to parse block: %v", err))
		return
	}

	ctx := decoder.NewDecodeContext("")
	var decodedResults []map[string]interface{}
	var nativeTxs []map[string]interface{}
	decodedCount := 0

	for _, tx := range block.Transactions {
		isNative := tx.Input == "" || tx.Input == "0x"
		var contractAddr string
		if tx.To != nil {
			contractAddr = strings.ToLower(*tx.To)
		}

		result := map[string]interface{}{
			"hash":      tx.Hash,
			"from":      strings.ToLower(tx.From),
			"to":        contractAddr,
			"input":     tx.Input,
			"value":     tx.Value,
			"is_native": isNative,
		}

		if !isNative && tx.Input != "" && tx.Input != "0x" {
			txCtx := ctx.Fork(contractAddr)
			decoded := decoder.DecodeInputEnhanced(s.registry, tx.Input, txCtx)
			if decoded != nil {
				result["decoded"] = decoded
				decodedCount++
			}
		}

		if isNative {
			nativeTxs = append(nativeTxs, result)
		} else {
			decodedResults = append(decodedResults, result)
		}
	}

	totalContract := len(decodedResults)
	rate := 0.0
	if totalContract > 0 {
		rate = float64(decodedCount) / float64(totalContract) * 100
	}

	s.respondJSON(w, map[string]interface{}{
		"block_number": block.Number,
		"block_hash":   block.Hash,
		"timestamp":    block.Timestamp,
		"native_txs":   nativeTxs,
		"contract_txs": decodedResults,
		"stats": map[string]interface{}{
			"total_native":      len(nativeTxs),
			"total_contract":    totalContract,
			"decoded_count":     decodedCount,
			"decode_rate_pct":   rate,
			"unknown_selectors": ctx.UnknownSelectors,
		},
		"known_selectors": s.registry.DumpSelectors(),
	})
}

func (s *Server) HandleHealth(w http.ResponseWriter, r *http.Request) {
	s.respondJSON(w, map[string]interface{}{
		"status":       "ok",
		"method_count": s.registry.MethodCount(),
		"storage_path": s.storagePath,
		"blocks_dir":   s.blocksDir,
	})
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/health", s.HandleHealth)
	mux.HandleFunc("/api/selectors", s.HandleGetSelectors)
	mux.HandleFunc("/api/abis", s.HandleGetABIs)
	mux.HandleFunc("/api/abi", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case "GET":
			s.HandleGetABIs(w, r)
		case "POST":
			s.HandlePostABI(w, r)
		case "DELETE":
			s.HandleDeleteABI(w, r)
		case "OPTIONS":
			s.handleOptions(w, r)
		default:
			s.respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		}
	})
	mux.HandleFunc("/api/address-mappings", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case "GET":
			s.HandleGetAddressMappings(w, r)
		case "POST":
			s.HandlePostAddressMapping(w, r)
		case "DELETE":
			s.HandleDeleteAddressMapping(w, r)
		case "OPTIONS":
			s.handleOptions(w, r)
		default:
			s.respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		}
	})
	mux.HandleFunc("/api/decode", s.HandleDecode)
	mux.HandleFunc("/api/blocks", s.HandleGetBlocks)
	mux.HandleFunc("/api/test-block", s.HandleTestBlock)

	return mux
}
