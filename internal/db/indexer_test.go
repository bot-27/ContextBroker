package db

import (
	"database/sql"
	"testing"
)

// ════════════════════════════════════════════════════════════════
// Test helpers
// ════════════════════════════════════════════════════════════════

// setupTestDB creates a fresh in-memory database with the full schema
// and returns an Indexer. The caller should defer ix.Close().
func setupTestDB(t *testing.T) *Indexer {
	t.Helper()
	db, err := OpenDB(":memory:")
	if err != nil {
		t.Fatalf("setupTestDB: %v", err)
	}
	return NewIndexer(db)
}

// insertTestFile is a convenience helper that upserts a file and fails the test on error.
func insertTestFile(t *testing.T, ix *Indexer, path, hash string) int64 {
	t.Helper()
	id, err := ix.UpsertFile(path, hash)
	if err != nil {
		t.Fatalf("insertTestFile(%q): %v", path, err)
	}
	return id
}

// insertTestSymbol is a convenience helper that inserts a symbol and fails the test on error.
func insertTestSymbol(t *testing.T, ix *Indexer, s *Symbol) int64 {
	t.Helper()
	id, err := ix.InsertSymbol(s)
	if err != nil {
		t.Fatalf("insertTestSymbol(%q): %v", s.Name, err)
	}
	s.ID = id
	return id
}

// ════════════════════════════════════════════════════════════════
// 1. Schema & Pragma Tests
// ════════════════════════════════════════════════════════════════

func TestSchemaInit(t *testing.T) {
	ix := setupTestDB(t)
	defer ix.Close()

	// Check that all expected tables exist
	tables := []string{"files", "symbols", "edges", "symbols_fts"}
	for _, name := range tables {
		var found string
		err := ix.DB().QueryRow(
			"SELECT name FROM sqlite_master WHERE type IN ('table', 'virtual table') AND name = ?",
			name,
		).Scan(&found)
		if err == sql.ErrNoRows {
			// For virtual tables, try without the type filter
			err = ix.DB().QueryRow(
				"SELECT name FROM sqlite_master WHERE name = ?", name,
			).Scan(&found)
		}
		if err != nil {
			t.Errorf("table %q not found: %v", name, err)
		}
	}
}

func TestWALMode(t *testing.T) {
	ix := setupTestDB(t)
	defer ix.Close()

	var mode string
	if err := ix.DB().QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil {
		t.Fatalf("PRAGMA journal_mode: %v", err)
	}
	// In-memory databases may return "memory" instead of "wal"
	if mode != "wal" && mode != "memory" {
		t.Errorf("expected journal_mode 'wal' or 'memory', got %q", mode)
	}
}

func TestForeignKeysEnabled(t *testing.T) {
	ix := setupTestDB(t)
	defer ix.Close()

	var fk int
	if err := ix.DB().QueryRow("PRAGMA foreign_keys").Scan(&fk); err != nil {
		t.Fatalf("PRAGMA foreign_keys: %v", err)
	}
	if fk != 1 {
		t.Errorf("expected foreign_keys=1, got %d", fk)
	}
}

// ════════════════════════════════════════════════════════════════
// 2. File Operation Tests
// ════════════════════════════════════════════════════════════════

func TestUpsertFileInsert(t *testing.T) {
	ix := setupTestDB(t)
	defer ix.Close()

	id, err := ix.UpsertFile("src/main.go", "abc123")
	if err != nil {
		t.Fatalf("UpsertFile: %v", err)
	}
	if id <= 0 {
		t.Errorf("expected positive ID, got %d", id)
	}
}

func TestUpsertFileUpdate(t *testing.T) {
	ix := setupTestDB(t)
	defer ix.Close()

	id1 := insertTestFile(t, ix, "src/main.go", "hash_v1")

	// Get the initial mod_time
	f1, err := ix.GetFile("src/main.go")
	if err != nil {
		t.Fatalf("GetFile: %v", err)
	}

	id2 := insertTestFile(t, ix, "src/main.go", "hash_v2")

	f2, err := ix.GetFile("src/main.go")
	if err != nil {
		t.Fatalf("GetFile after update: %v", err)
	}

	// Same file path should get the same ID
	if id1 != id2 {
		t.Errorf("expected same ID on upsert, got %d and %d", id1, id2)
	}
	if f2.Hash != "hash_v2" {
		t.Errorf("expected hash 'hash_v2', got %q", f2.Hash)
	}
	// mod_time should be updated (or at least not before the original)
	if f2.ModTime < f1.ModTime {
		t.Errorf("mod_time should not decrease: %q -> %q", f1.ModTime, f2.ModTime)
	}
}

func TestGetFile(t *testing.T) {
	ix := setupTestDB(t)
	defer ix.Close()

	insertTestFile(t, ix, "src/utils.go", "def456")

	f, err := ix.GetFile("src/utils.go")
	if err != nil {
		t.Fatalf("GetFile: %v", err)
	}
	if f == nil {
		t.Fatal("expected file record, got nil")
	}
	if f.Path != "src/utils.go" {
		t.Errorf("expected path 'src/utils.go', got %q", f.Path)
	}
	if f.Hash != "def456" {
		t.Errorf("expected hash 'def456', got %q", f.Hash)
	}
}

func TestGetFileNotFound(t *testing.T) {
	ix := setupTestDB(t)
	defer ix.Close()

	f, err := ix.GetFile("nonexistent.go")
	if err != nil {
		t.Fatalf("GetFile: %v", err)
	}
	if f != nil {
		t.Errorf("expected nil for nonexistent file, got %+v", f)
	}
}

func TestGetFileHash(t *testing.T) {
	ix := setupTestDB(t)
	defer ix.Close()

	insertTestFile(t, ix, "src/main.go", "abc123")

	hash, err := ix.GetFileHash("src/main.go")
	if err != nil {
		t.Fatalf("GetFileHash: %v", err)
	}
	if hash != "abc123" {
		t.Errorf("expected hash 'abc123', got %q", hash)
	}

	// Nonexistent file should return empty string
	hash, err = ix.GetFileHash("nope.go")
	if err != nil {
		t.Fatalf("GetFileHash nonexistent: %v", err)
	}
	if hash != "" {
		t.Errorf("expected empty hash for nonexistent file, got %q", hash)
	}
}

func TestDeleteFileCascades(t *testing.T) {
	ix := setupTestDB(t)
	defer ix.Close()

	fileID := insertTestFile(t, ix, "src/main.go", "abc123")

	sym1 := &Symbol{FileID: fileID, Name: "Foo", Type: "function", StartLine: 1, EndLine: 5, Signature: "func Foo()"}
	sym2 := &Symbol{FileID: fileID, Name: "Bar", Type: "function", StartLine: 10, EndLine: 15, Signature: "func Bar()"}
	id1 := insertTestSymbol(t, ix, sym1)
	id2 := insertTestSymbol(t, ix, sym2)

	// Create an edge between them
	if _, err := ix.InsertEdge(id1, id2, "calls"); err != nil {
		t.Fatalf("InsertEdge: %v", err)
	}

	// Delete the file
	if err := ix.DeleteFile("src/main.go"); err != nil {
		t.Fatalf("DeleteFile: %v", err)
	}

	// Symbols should be gone
	syms, err := ix.GetSymbolsByFile(fileID)
	if err != nil {
		t.Fatalf("GetSymbolsByFile after delete: %v", err)
	}
	if len(syms) != 0 {
		t.Errorf("expected 0 symbols after cascade delete, got %d", len(syms))
	}

	// Edges should be gone
	edges, err := ix.GetEdgesFrom(id1)
	if err != nil {
		t.Fatalf("GetEdgesFrom after delete: %v", err)
	}
	if len(edges) != 0 {
		t.Errorf("expected 0 edges after cascade delete, got %d", len(edges))
	}
}

// ════════════════════════════════════════════════════════════════
// 3. Symbol Operation Tests
// ════════════════════════════════════════════════════════════════

func TestInsertSymbol(t *testing.T) {
	ix := setupTestDB(t)
	defer ix.Close()

	fileID := insertTestFile(t, ix, "src/main.go", "abc123")

	s := &Symbol{
		FileID:    fileID,
		Name:      "ProcessData",
		Type:      "function",
		StartLine: 10,
		EndLine:   25,
		Signature: "func ProcessData(input []byte) error",
		Docstring: "ProcessData handles incoming data and returns an error if parsing fails.",
	}

	id, err := ix.InsertSymbol(s)
	if err != nil {
		t.Fatalf("InsertSymbol: %v", err)
	}
	if id <= 0 {
		t.Errorf("expected positive ID, got %d", id)
	}
}

func TestGetSymbolsByFile(t *testing.T) {
	ix := setupTestDB(t)
	defer ix.Close()

	fileID := insertTestFile(t, ix, "src/main.go", "abc123")

	insertTestSymbol(t, ix, &Symbol{FileID: fileID, Name: "Alpha", Type: "function", StartLine: 1, EndLine: 5})
	insertTestSymbol(t, ix, &Symbol{FileID: fileID, Name: "Beta", Type: "function", StartLine: 10, EndLine: 20})

	syms, err := ix.GetSymbolsByFile(fileID)
	if err != nil {
		t.Fatalf("GetSymbolsByFile: %v", err)
	}
	if len(syms) != 2 {
		t.Errorf("expected 2 symbols, got %d", len(syms))
	}
	// Should be ordered by start_line
	if len(syms) == 2 && syms[0].Name != "Alpha" {
		t.Errorf("expected first symbol 'Alpha', got %q", syms[0].Name)
	}
}

func TestGetSymbolByName(t *testing.T) {
	ix := setupTestDB(t)
	defer ix.Close()

	f1 := insertTestFile(t, ix, "src/a.go", "aaa")
	f2 := insertTestFile(t, ix, "src/b.go", "bbb")

	insertTestSymbol(t, ix, &Symbol{FileID: f1, Name: "Handler", Type: "function", StartLine: 1, EndLine: 5})
	insertTestSymbol(t, ix, &Symbol{FileID: f2, Name: "Handler", Type: "function", StartLine: 1, EndLine: 10})
	insertTestSymbol(t, ix, &Symbol{FileID: f2, Name: "Other", Type: "function", StartLine: 20, EndLine: 30})

	syms, err := ix.GetSymbolByName("Handler")
	if err != nil {
		t.Fatalf("GetSymbolByName: %v", err)
	}
	if len(syms) != 2 {
		t.Errorf("expected 2 symbols named 'Handler', got %d", len(syms))
	}
}

func TestSymbolUniqueness(t *testing.T) {
	ix := setupTestDB(t)
	defer ix.Close()

	fileID := insertTestFile(t, ix, "src/main.go", "abc123")

	s := &Symbol{FileID: fileID, Name: "Foo", Type: "function", StartLine: 1, EndLine: 5}
	insertTestSymbol(t, ix, s)

	// Inserting a duplicate should fail due to UNIQUE constraint
	_, err := ix.InsertSymbol(&Symbol{FileID: fileID, Name: "Foo", Type: "function", StartLine: 1, EndLine: 5})
	if err == nil {
		t.Error("expected error on duplicate symbol insert, got nil")
	}
}

func TestDeleteSymbolsByFile(t *testing.T) {
	ix := setupTestDB(t)
	defer ix.Close()

	fileID := insertTestFile(t, ix, "src/main.go", "abc123")
	insertTestSymbol(t, ix, &Symbol{FileID: fileID, Name: "A", Type: "function", StartLine: 1, EndLine: 5})
	insertTestSymbol(t, ix, &Symbol{FileID: fileID, Name: "B", Type: "function", StartLine: 10, EndLine: 15})

	if err := ix.DeleteSymbolsByFile(fileID); err != nil {
		t.Fatalf("DeleteSymbolsByFile: %v", err)
	}

	syms, err := ix.GetSymbolsByFile(fileID)
	if err != nil {
		t.Fatalf("GetSymbolsByFile after delete: %v", err)
	}
	if len(syms) != 0 {
		t.Errorf("expected 0 symbols after deletion, got %d", len(syms))
	}
}

// ════════════════════════════════════════════════════════════════
// 4. Edge Operation Tests
// ════════════════════════════════════════════════════════════════

func TestInsertEdge(t *testing.T) {
	ix := setupTestDB(t)
	defer ix.Close()

	fileID := insertTestFile(t, ix, "src/main.go", "abc123")
	id1 := insertTestSymbol(t, ix, &Symbol{FileID: fileID, Name: "Caller", Type: "function", StartLine: 1, EndLine: 5})
	id2 := insertTestSymbol(t, ix, &Symbol{FileID: fileID, Name: "Callee", Type: "function", StartLine: 10, EndLine: 15})

	edgeID, err := ix.InsertEdge(id1, id2, "calls")
	if err != nil {
		t.Fatalf("InsertEdge: %v", err)
	}
	if edgeID <= 0 {
		t.Errorf("expected positive edge ID, got %d", edgeID)
	}
}

func TestGetEdgesFrom(t *testing.T) {
	ix := setupTestDB(t)
	defer ix.Close()

	fileID := insertTestFile(t, ix, "src/main.go", "abc123")
	id1 := insertTestSymbol(t, ix, &Symbol{FileID: fileID, Name: "A", Type: "function", StartLine: 1, EndLine: 5})
	id2 := insertTestSymbol(t, ix, &Symbol{FileID: fileID, Name: "B", Type: "function", StartLine: 10, EndLine: 15})
	id3 := insertTestSymbol(t, ix, &Symbol{FileID: fileID, Name: "C", Type: "function", StartLine: 20, EndLine: 25})

	if _, err := ix.InsertEdge(id1, id2, "calls"); err != nil {
		t.Fatalf("InsertEdge 1→2: %v", err)
	}
	if _, err := ix.InsertEdge(id1, id3, "calls"); err != nil {
		t.Fatalf("InsertEdge 1→3: %v", err)
	}

	edges, err := ix.GetEdgesFrom(id1)
	if err != nil {
		t.Fatalf("GetEdgesFrom: %v", err)
	}
	if len(edges) != 2 {
		t.Errorf("expected 2 outgoing edges, got %d", len(edges))
	}
}

func TestGetEdgesTo(t *testing.T) {
	ix := setupTestDB(t)
	defer ix.Close()

	fileID := insertTestFile(t, ix, "src/main.go", "abc123")
	id1 := insertTestSymbol(t, ix, &Symbol{FileID: fileID, Name: "A", Type: "function", StartLine: 1, EndLine: 5})
	id2 := insertTestSymbol(t, ix, &Symbol{FileID: fileID, Name: "B", Type: "function", StartLine: 10, EndLine: 15})
	id3 := insertTestSymbol(t, ix, &Symbol{FileID: fileID, Name: "C", Type: "function", StartLine: 20, EndLine: 25})

	if _, err := ix.InsertEdge(id1, id3, "calls"); err != nil {
		t.Fatalf("InsertEdge 1→3: %v", err)
	}
	if _, err := ix.InsertEdge(id2, id3, "calls"); err != nil {
		t.Fatalf("InsertEdge 2→3: %v", err)
	}

	edges, err := ix.GetEdgesTo(id3)
	if err != nil {
		t.Fatalf("GetEdgesTo: %v", err)
	}
	if len(edges) != 2 {
		t.Errorf("expected 2 incoming edges, got %d", len(edges))
	}
}

func TestEdgeUniqueness(t *testing.T) {
	ix := setupTestDB(t)
	defer ix.Close()

	fileID := insertTestFile(t, ix, "src/main.go", "abc123")
	id1 := insertTestSymbol(t, ix, &Symbol{FileID: fileID, Name: "A", Type: "function", StartLine: 1, EndLine: 5})
	id2 := insertTestSymbol(t, ix, &Symbol{FileID: fileID, Name: "B", Type: "function", StartLine: 10, EndLine: 15})

	if _, err := ix.InsertEdge(id1, id2, "calls"); err != nil {
		t.Fatalf("InsertEdge first: %v", err)
	}

	// Duplicate edge should fail
	_, err := ix.InsertEdge(id1, id2, "calls")
	if err == nil {
		t.Error("expected error on duplicate edge insert, got nil")
	}
}

func TestDeleteEdgesForFile(t *testing.T) {
	ix := setupTestDB(t)
	defer ix.Close()

	f1 := insertTestFile(t, ix, "src/a.go", "aaa")
	f2 := insertTestFile(t, ix, "src/b.go", "bbb")

	sA := insertTestSymbol(t, ix, &Symbol{FileID: f1, Name: "A", Type: "function", StartLine: 1, EndLine: 5})
	sB := insertTestSymbol(t, ix, &Symbol{FileID: f2, Name: "B", Type: "function", StartLine: 1, EndLine: 5})

	// Cross-file edge: A calls B
	if _, err := ix.InsertEdge(sA, sB, "calls"); err != nil {
		t.Fatalf("InsertEdge: %v", err)
	}

	// Delete edges for file 1 — should remove the A→B edge
	if err := ix.DeleteEdgesForFile(f1); err != nil {
		t.Fatalf("DeleteEdgesForFile: %v", err)
	}

	edgesFrom, err := ix.GetEdgesFrom(sA)
	if err != nil {
		t.Fatalf("GetEdgesFrom after delete: %v", err)
	}
	if len(edgesFrom) != 0 {
		t.Errorf("expected 0 edges after DeleteEdgesForFile, got %d", len(edgesFrom))
	}
}

// ════════════════════════════════════════════════════════════════
// 5. FTS5 Search Tests
// ════════════════════════════════════════════════════════════════

func TestFTSSearchByName(t *testing.T) {
	ix := setupTestDB(t)
	defer ix.Close()

	fileID := insertTestFile(t, ix, "src/main.go", "abc123")
	insertTestSymbol(t, ix, &Symbol{
		FileID: fileID, Name: "ProcessData", Type: "function",
		StartLine: 1, EndLine: 10, Signature: "func ProcessData()",
	})
	insertTestSymbol(t, ix, &Symbol{
		FileID: fileID, Name: "HandleRequest", Type: "function",
		StartLine: 20, EndLine: 30, Signature: "func HandleRequest()",
	})

	results, err := ix.SearchSymbols("ProcessData", 10)
	if err != nil {
		t.Fatalf("SearchSymbols: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("expected at least 1 result for 'ProcessData'")
	}
	if results[0].Name != "ProcessData" {
		t.Errorf("expected first result 'ProcessData', got %q", results[0].Name)
	}
}

func TestFTSSearchBySignature(t *testing.T) {
	ix := setupTestDB(t)
	defer ix.Close()

	fileID := insertTestFile(t, ix, "src/main.go", "abc123")
	insertTestSymbol(t, ix, &Symbol{
		FileID: fileID, Name: "Transform", Type: "function",
		StartLine: 1, EndLine: 10,
		Signature: "func Transform(input []byte, opts TransformOptions) ([]byte, error)",
	})

	results, err := ix.SearchSymbols("TransformOptions", 10)
	if err != nil {
		t.Fatalf("SearchSymbols by signature: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("expected at least 1 result matching signature")
	}
	if results[0].Name != "Transform" {
		t.Errorf("expected 'Transform', got %q", results[0].Name)
	}
}

func TestFTSSearchByDocstring(t *testing.T) {
	ix := setupTestDB(t)
	defer ix.Close()

	fileID := insertTestFile(t, ix, "src/main.go", "abc123")
	insertTestSymbol(t, ix, &Symbol{
		FileID: fileID, Name: "ComputeMetrics", Type: "function",
		StartLine: 1, EndLine: 10,
		Docstring: "ComputeMetrics aggregates telemetry data and calculates percentile latencies.",
	})

	results, err := ix.SearchSymbols("telemetry percentile", 10)
	if err != nil {
		t.Fatalf("SearchSymbols by docstring: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("expected at least 1 result matching docstring")
	}
	if results[0].Name != "ComputeMetrics" {
		t.Errorf("expected 'ComputeMetrics', got %q", results[0].Name)
	}
}

func TestFTSSyncOnDelete(t *testing.T) {
	ix := setupTestDB(t)
	defer ix.Close()

	fileID := insertTestFile(t, ix, "src/main.go", "abc123")
	insertTestSymbol(t, ix, &Symbol{
		FileID: fileID, Name: "Ephemeral", Type: "function",
		StartLine: 1, EndLine: 5, Signature: "func Ephemeral()",
	})

	// Verify it's searchable
	results, err := ix.SearchSymbols("Ephemeral", 10)
	if err != nil {
		t.Fatalf("SearchSymbols before delete: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("expected to find 'Ephemeral' before deletion")
	}

	// Delete all symbols for the file
	if err := ix.DeleteSymbolsByFile(fileID); err != nil {
		t.Fatalf("DeleteSymbolsByFile: %v", err)
	}

	// Should no longer appear in FTS results
	results, err = ix.SearchSymbols("Ephemeral", 10)
	if err != nil {
		t.Fatalf("SearchSymbols after delete: %v", err)
	}
	if len(results) != 0 {
		t.Errorf("expected 0 results after deletion, got %d", len(results))
	}
}

// ════════════════════════════════════════════════════════════════
// 6. Composite Reindex Tests
// ════════════════════════════════════════════════════════════════

func TestReindexFile(t *testing.T) {
	ix := setupTestDB(t)
	defer ix.Close()

	// Initial index
	oldSymbols := []Symbol{
		{Name: "OldFunc", Type: "function", StartLine: 1, EndLine: 5, Signature: "func OldFunc()"},
		{Name: "OldClass", Type: "class", StartLine: 10, EndLine: 20},
	}
	fileID, err := ix.ReindexFile("src/main.go", "hash_v1", oldSymbols)
	if err != nil {
		t.Fatalf("ReindexFile v1: %v", err)
	}

	// Verify old symbols exist
	syms, _ := ix.GetSymbolsByFile(fileID)
	if len(syms) != 2 {
		t.Fatalf("expected 2 symbols after v1 reindex, got %d", len(syms))
	}

	// Re-index with new symbols
	newSymbols := []Symbol{
		{Name: "NewFunc", Type: "function", StartLine: 1, EndLine: 10, Signature: "func NewFunc() error"},
	}
	fileID2, err := ix.ReindexFile("src/main.go", "hash_v2", newSymbols)
	if err != nil {
		t.Fatalf("ReindexFile v2: %v", err)
	}

	if fileID != fileID2 {
		t.Errorf("expected same file ID across reindexes, got %d and %d", fileID, fileID2)
	}

	// Verify only new symbols exist
	syms, err = ix.GetSymbolsByFile(fileID)
	if err != nil {
		t.Fatalf("GetSymbolsByFile after v2: %v", err)
	}
	if len(syms) != 1 {
		t.Errorf("expected 1 symbol after v2 reindex, got %d", len(syms))
	}
	if len(syms) == 1 && syms[0].Name != "NewFunc" {
		t.Errorf("expected 'NewFunc', got %q", syms[0].Name)
	}

	// Verify hash was updated
	f, err := ix.GetFile("src/main.go")
	if err != nil {
		t.Fatalf("GetFile after v2: %v", err)
	}
	if f.Hash != "hash_v2" {
		t.Errorf("expected hash 'hash_v2', got %q", f.Hash)
	}

	// Verify FTS was updated: old symbols gone, new symbol searchable
	oldResults, _ := ix.SearchSymbols("OldFunc", 10)
	if len(oldResults) != 0 {
		t.Errorf("expected 0 FTS results for 'OldFunc' after reindex, got %d", len(oldResults))
	}
	newResults, _ := ix.SearchSymbols("NewFunc", 10)
	if len(newResults) != 1 {
		t.Errorf("expected 1 FTS result for 'NewFunc', got %d", len(newResults))
	}
}

func TestReindexPreservesOtherFiles(t *testing.T) {
	ix := setupTestDB(t)
	defer ix.Close()

	// Index two different files
	_, err := ix.ReindexFile("src/a.go", "aaa", []Symbol{
		{Name: "FuncA", Type: "function", StartLine: 1, EndLine: 5},
	})
	if err != nil {
		t.Fatalf("ReindexFile a.go: %v", err)
	}

	fileB, err := ix.ReindexFile("src/b.go", "bbb", []Symbol{
		{Name: "FuncB", Type: "function", StartLine: 1, EndLine: 5},
	})
	if err != nil {
		t.Fatalf("ReindexFile b.go: %v", err)
	}

	// Re-index file A with different symbols
	_, err = ix.ReindexFile("src/a.go", "aaa_v2", []Symbol{
		{Name: "FuncA_New", Type: "function", StartLine: 1, EndLine: 10},
	})
	if err != nil {
		t.Fatalf("ReindexFile a.go v2: %v", err)
	}

	// File B's symbols should be untouched
	symsB, err := ix.GetSymbolsByFile(fileB)
	if err != nil {
		t.Fatalf("GetSymbolsByFile for b.go: %v", err)
	}
	if len(symsB) != 1 || symsB[0].Name != "FuncB" {
		t.Errorf("file B symbols should be untouched, got %v", symsB)
	}

	// FTS for file B should still work
	results, err := ix.SearchSymbols("FuncB", 10)
	if err != nil {
		t.Fatalf("SearchSymbols FuncB: %v", err)
	}
	if len(results) != 1 {
		t.Errorf("expected 1 FTS result for 'FuncB', got %d", len(results))
	}
}

