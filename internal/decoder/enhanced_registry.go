package decoder

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/ethereum/go-ethereum/accounts/abi"
)

type ABIMetadata struct {
	Name        string            `json:"name"`
	Source      string            `json:"source"`
	Addresses   []string          `json:"addresses"`
	RawABI      string            `json:"raw_abi"`
	MethodCount int               `json:"method_count"`
	Selectors   map[string]string `json:"selectors"`
}

type EnhancedRegistry struct {
	mu            sync.RWMutex
	globalMethods map[string]abi.Method
	addressABIs   map[string]map[string]abi.Method
	abiMetadata   map[string]*ABIMetadata
	storagePath   string
}

func NewEnhancedRegistry() *EnhancedRegistry {
	return &EnhancedRegistry{
		globalMethods: make(map[string]abi.Method),
		addressABIs:   make(map[string]map[string]abi.Method),
		abiMetadata:   make(map[string]*ABIMetadata),
	}
}

func NewEnhancedRegistryWithStorage(path string) *EnhancedRegistry {
	r := NewEnhancedRegistry()
	r.storagePath = path
	r.loadFromStorage()
	return r
}

func (r *EnhancedRegistry) loadFromStorage() {
	if r.storagePath == "" {
		return
	}

	data, err := os.ReadFile(r.storagePath)
	if err != nil {
		return
	}

	var saved struct {
		ABIs []struct {
			Metadata  ABIMetadata `json:"metadata"`
			Addresses []string    `json:"addresses"`
		} `json:"abis"`
	}

	if err := json.Unmarshal(data, &saved); err != nil {
		return
	}

	for _, item := range saved.ABIs {
		r.RegisterABIWithMetadata(item.Metadata.RawABI, item.Metadata.Name, item.Metadata.Source)
		for _, addr := range item.Addresses {
			r.MapAddressToABI(addr, item.Metadata.Name)
		}
	}
}

func (r *EnhancedRegistry) SaveToStorage() error {
	if r.storagePath == "" {
		return fmt.Errorf("no storage path configured")
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	type savedABI struct {
		Metadata  ABIMetadata `json:"metadata"`
		Addresses []string    `json:"addresses"`
	}

	var abis []savedABI
	for _, meta := range r.abiMetadata {
		var addrs []string
		for _, addr := range meta.Addresses {
			addrs = append(addrs, addr)
		}
		abis = append(abis, savedABI{
			Metadata:  *meta,
			Addresses: addrs,
		})
	}

	data := map[string]interface{}{
		"abis":      abis,
		"timestamp": fmt.Sprintf("%d", os.Getuid()),
	}

	dir := filepath.Dir(r.storagePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	encoded, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(r.storagePath, encoded, 0644)
}

func (r *EnhancedRegistry) RegisterABIWithMetadata(abiJSON, name, source string) (*ABIMetadata, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	parsed, err := abi.JSON(strings.NewReader(abiJSON))
	if err != nil {
		return nil, fmt.Errorf("parse abi: %w", err)
	}

	selectors := make(map[string]string)
	for _, method := range parsed.Methods {
		selector := fmt.Sprintf("%x", method.ID)
		r.globalMethods[selector] = method

		var argTypes []string
		for _, input := range method.Inputs {
			argTypes = append(argTypes, input.Type.String())
		}
		selectors["0x"+selector] = fmt.Sprintf("%s(%s)", method.Name, strings.Join(argTypes, ","))
	}

	meta := &ABIMetadata{
		Name:        name,
		Source:      source,
		RawABI:      abiJSON,
		MethodCount: len(parsed.Methods),
		Selectors:   selectors,
	}
	r.abiMetadata[name] = meta

	return meta, nil
}

func (r *EnhancedRegistry) RegisterABI(abiJSON string) error {
	_, err := r.RegisterABIWithMetadata(abiJSON, "anonymous", "runtime")
	return err
}

func (r *EnhancedRegistry) MapAddressToABI(address, abiName string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	meta, exists := r.abiMetadata[abiName]
	if !exists {
		return fmt.Errorf("abi %s not found", abiName)
	}

	address = strings.ToLower(strings.TrimPrefix(address, "0x"))
	address = "0x" + address

	if r.addressABIs[address] == nil {
		r.addressABIs[address] = make(map[string]abi.Method)
	}

	for sel := range meta.Selectors {
		cleanSel := strings.TrimPrefix(strings.ToLower(sel), "0x")
		if method, ok := r.globalMethods[cleanSel]; ok {
			r.addressABIs[address][cleanSel] = method
		}
	}

	if meta.Addresses == nil {
		meta.Addresses = []string{}
	}
	for _, existing := range meta.Addresses {
		if strings.EqualFold(existing, address) {
			return nil
		}
	}
	meta.Addresses = append(meta.Addresses, address)

	return nil
}

func (r *EnhancedRegistry) Lookup(selector string) *abi.Method {
	return r.LookupWithAddress(selector, "")
}

func (r *EnhancedRegistry) LookupWithAddress(selector, address string) *abi.Method {
	r.mu.RLock()
	defer r.mu.RUnlock()

	selector = strings.TrimPrefix(strings.ToLower(selector), "0x")

	if address != "" {
		address = strings.ToLower(strings.TrimPrefix(address, "0x"))
		address = "0x" + address

		if addrABIs, ok := r.addressABIs[address]; ok {
			if method, ok := addrABIs[selector]; ok {
				return &method
			}
		}
	}

	if method, ok := r.globalMethods[selector]; ok {
		return &method
	}

	return nil
}

func (r *EnhancedRegistry) LoadDir(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("read abi dir %s: %w", dir, err)
	}

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}

		path := filepath.Join(dir, entry.Name())
		name := strings.TrimSuffix(entry.Name(), ".json")

		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}

		if _, err := r.RegisterABIWithMetadata(string(data), name, path); err != nil {
			return fmt.Errorf("load abi %s: %w", entry.Name(), err)
		}
	}

	return nil
}

func (r *EnhancedRegistry) LoadFile(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	name := filepath.Base(path)
	name = strings.TrimSuffix(name, ".json")

	_, err = r.RegisterABIWithMetadata(string(data), name, path)
	return err
}

func (r *EnhancedRegistry) MethodCount() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.globalMethods)
}

func (r *EnhancedRegistry) GetAllMetadata() map[string]*ABIMetadata {
	r.mu.RLock()
	defer r.mu.RUnlock()

	result := make(map[string]*ABIMetadata)
	for k, v := range r.abiMetadata {
		metaCopy := *v
		result[k] = &metaCopy
	}
	return result
}

func (r *EnhancedRegistry) GetAddressMappings() map[string][]string {
	r.mu.RLock()
	defer r.mu.RUnlock()

	result := make(map[string][]string)
	for addr, methods := range r.addressABIs {
		var selectors []string
		for sel := range methods {
			selectors = append(selectors, "0x"+sel)
		}
		result[addr] = selectors
	}
	return result
}

func (r *EnhancedRegistry) DumpSelectors() map[string]string {
	r.mu.RLock()
	defer r.mu.RUnlock()

	result := make(map[string]string, len(r.globalMethods))
	for sel, m := range r.globalMethods {
		var argTypes []string
		for _, input := range m.Inputs {
			argTypes = append(argTypes, input.Type.String())
		}
		result["0x"+sel] = fmt.Sprintf("%s(%s)", m.Name, strings.Join(argTypes, ","))
	}
	return result
}

func (r *EnhancedRegistry) RemoveABI(name string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	meta, exists := r.abiMetadata[name]
	if !exists {
		return false
	}

	for sel := range meta.Selectors {
		cleanSel := strings.TrimPrefix(strings.ToLower(sel), "0x")
		delete(r.globalMethods, cleanSel)

		for _, addrMethods := range r.addressABIs {
			delete(addrMethods, cleanSel)
		}
	}

	for _, addr := range meta.Addresses {
		if addrMethods, ok := r.addressABIs[addr]; ok {
			for sel := range meta.Selectors {
				cleanSel := strings.TrimPrefix(strings.ToLower(sel), "0x")
				delete(addrMethods, cleanSel)
			}
			if len(addrMethods) == 0 {
				delete(r.addressABIs, addr)
			}
		}
	}

	delete(r.abiMetadata, name)
	return true
}

func (r *EnhancedRegistry) UnmapAddress(address string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	address = strings.ToLower(strings.TrimPrefix(address, "0x"))
	address = "0x" + address

	_, exists := r.addressABIs[address]
	if !exists {
		return false
	}

	for _, meta := range r.abiMetadata {
		newAddrs := []string{}
		for _, a := range meta.Addresses {
			if !strings.EqualFold(a, address) {
				newAddrs = append(newAddrs, a)
			}
		}
		meta.Addresses = newAddrs
	}

	delete(r.addressABIs, address)
	return true
}
