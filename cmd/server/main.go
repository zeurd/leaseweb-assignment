package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"

	"github.com/zeurd/leaseweb/internal/servers"
)

func main() {
	addr := ":" + env("PORT", "8080")
	catalog := servers.NewCatalog()
	seed(catalog, env("SEED_CSV", "servers_filters_assignment.csv"))

	log.Printf("listening on %s", addr)
	if err := http.ListenAndServe(addr, servers.NewHandler(catalog)); err != nil {
		log.Fatal(err)
	}
}

func seed(catalog *servers.Catalog, path string) {
	if path == "-" {
		return
	}
	file, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			log.Printf("sample CSV not found at %q; catalogue starts empty", path)
			return
		}
		log.Fatalf("open sample CSV: %v", err)
	}
	defer file.Close()

	result, err := catalog.Import(context.Background(), file, servers.ModeReplace)
	if err != nil {
		log.Fatalf("seed catalogue: %v", err)
	}
	log.Printf("seeded catalogue with %d servers", result.Imported)
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
