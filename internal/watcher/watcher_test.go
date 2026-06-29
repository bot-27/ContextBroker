package watcher

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/contextbroker/context-broker/internal/db"
	"github.com/contextbroker/context-broker/internal/parser"
)

func TestWatcherDebounceAndReindex(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "watcher_test_*")
	if err != nil {
		t.Fatalf("MkdirTemp failed: %v", err)
	}
	defer os.RemoveAll(tempDir)

	database, err := db.OpenDB(":memory:")
	if err != nil {
		t.Fatalf("OpenDB failed: %v", err)
	}
	indexer := db.NewIndexer(database)
	defer indexer.Close()

	goParser := parser.NewGoParser()
	w, err := NewWatcher(tempDir, indexer, goParser, 100*time.Millisecond)
	if err != nil {
		t.Fatalf("NewWatcher failed: %v", err)
	}
	defer w.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	changedChan := make(chan string, 10)
	if err := w.Start(ctx, func(relPath string, symbols []db.Symbol) {
		changedChan <- relPath
	}); err != nil {
		t.Fatalf("Start failed: %v", err)
	}

	// Wait briefly for watcher setup
	time.Sleep(100 * time.Millisecond)

	// Create a Go file
	testFile := filepath.Join(tempDir, "test.go")
	code1 := []byte("package test\nfunc Hello() {}\n")
	if err := os.WriteFile(testFile, code1, 0644); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	select {
	case rel := <-changedChan:
		if rel != "test.go" {
			t.Errorf("expected test.go, got %s", rel)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for file create event")
	}

	// Verify symbol was indexed
	syms, err := indexer.GetSymbolByName("Hello")
	if err != nil || len(syms) == 0 {
		t.Fatalf("expected symbol Hello in DB, got %v, err: %v", syms, err)
	}

	// Rapid modifications to test debouncing and MD5 check
	code2 := []byte("package test\nfunc Hello() {}\nfunc World() {}\n")
	_ = os.WriteFile(testFile, code2, 0644)
	time.Sleep(20 * time.Millisecond)
	_ = os.WriteFile(testFile, code2, 0644) // duplicate write

	select {
	case rel := <-changedChan:
		if rel != "test.go" {
			t.Errorf("expected test.go, got %s", rel)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for file modify event")
	}

	symsWorld, err := indexer.GetSymbolByName("World")
	if err != nil || len(symsWorld) == 0 {
		t.Fatalf("expected symbol World in DB after modification")
	}
}
