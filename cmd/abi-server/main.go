package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"bspp/internal/server"
)

func main() {
	wd, err := os.Getwd()
	if err != nil {
		log.Fatalf("failed to get working directory: %v", err)
	}

	storagePath := filepath.Join(wd, "configs", "abi_registry.json")
	blocksDir := filepath.Join(wd, "blocks")

	srv := server.New(storagePath, blocksDir)
	handler := srv.Handler()

	port := 8080
	log.Printf("ABI Manager API server starting on port %d...", port)
	log.Printf("Storage path: %s", storagePath)
	log.Printf("Blocks directory: %s", blocksDir)
	log.Printf("Initial method count: %d", srv.Registry().MethodCount())
	log.Fatal(http.ListenAndServe(fmt.Sprintf(":%d", port), handler))
}
