package main

import (
	"flag"
	"log"
	"net/http"
	"os"

	"taxhelper/internal/httpapi"
	"taxhelper/internal/store"
)

func main() {
	port := flag.String("port", "8282", "port to listen on")
	storePath := flag.String("store-path", "data/taxhelper.db", "path to sqlite database")
	publicURL := flag.String("public-url", "http://localhost:8282", "public gateway URL (for mobile QR)")
	flag.Parse()

	if ep := os.Getenv("PORT"); ep != "" {
		*port = ep
	}
	if ep := os.Getenv("STORE_PATH"); ep != "" {
		*storePath = ep
	}

	sqlStore, err := store.NewSQLiteStore(*storePath)
	if err != nil {
		log.Fatalf("unable to initialize sqlite store at %s: %v", *storePath, err)
	}
	defer sqlStore.Close()

	handler := httpapi.NewServer(sqlStore, *publicURL)

	log.Printf("taxhelper listening on :%s (sqlite=%s, public=%s)", *port, *storePath, *publicURL)
	if err := http.ListenAndServe(":"+*port, handler); err != nil {
		log.Fatalf("server failed: %v", err)
	}
}
