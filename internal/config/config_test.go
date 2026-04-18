package config

import (
	"os"
	"path/filepath"
	"testing"
)

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "config*.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(content); err != nil {
		t.Fatal(err)
	}
	f.Close()
	return filepath.Clean(f.Name())
}

func TestLoadFromFile_Valid(t *testing.T) {
	path := writeConfig(t, `{
		"rpc_url": "http://localhost:8545",
		"db_dsn": "postgres://user:pass@localhost/db",
		"worker_count": 2,
		"batch_size": 5
	}`)
	cfg, err := LoadFromFile(path)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if cfg.Mode != "all" {
		t.Errorf("expected default mode=all, got %q", cfg.Mode)
	}
}

func TestLoadFromFile_MissingRPCURL(t *testing.T) {
	path := writeConfig(t, `{"db_dsn":"postgres://x","worker_count":1,"batch_size":1}`)
	_, err := LoadFromFile(path)
	if err == nil {
		t.Fatal("expected error for missing rpc_url")
	}
}

func TestLoadFromFile_ZeroWorkerCount(t *testing.T) {
	path := writeConfig(t, `{
		"rpc_url": "http://localhost:8545",
		"db_dsn": "postgres://x",
		"worker_count": 0,
		"batch_size": 5
	}`)
	_, err := LoadFromFile(path)
	if err == nil {
		t.Fatal("expected error for worker_count=0")
	}
}

func TestLoadFromFile_ZeroBatchSize(t *testing.T) {
	path := writeConfig(t, `{
		"rpc_url": "http://localhost:8545",
		"db_dsn": "postgres://x",
		"worker_count": 2,
		"batch_size": 0
	}`)
	_, err := LoadFromFile(path)
	if err == nil {
		t.Fatal("expected error for batch_size=0")
	}
}

func TestLoadFromFile_InvalidMode(t *testing.T) {
	path := writeConfig(t, `{
		"rpc_url": "http://localhost:8545",
		"db_dsn": "postgres://x",
		"worker_count": 2,
		"batch_size": 5,
		"mode": "invalid"
	}`)
	_, err := LoadFromFile(path)
	if err == nil {
		t.Fatal("expected error for invalid mode")
	}
}

func TestLoadFromFile_FilterModeNoConditions(t *testing.T) {
	path := writeConfig(t, `{
		"rpc_url": "http://localhost:8545",
		"db_dsn": "postgres://x",
		"worker_count": 2,
		"batch_size": 5,
		"mode": "filter"
	}`)
	_, err := LoadFromFile(path)
	if err == nil {
		t.Fatal("expected error for filter mode with no conditions")
	}
}
