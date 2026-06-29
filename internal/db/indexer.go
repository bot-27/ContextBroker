package db

import (
	"database/sql"
	"fmt"
)

// ════════════════════════════════════════════════════════════════
// Domain types
// ════════════════════════════════════════════════════════════════

// FileRecord represents a tracked source file.
type FileRecord struct {
	ID      int64
	Path    string
	Hash    string
	ModTime string
}

// Symbol represents a code definition extracted from an AST.
type Symbol struct {
	ID        int64
	FileID    int64
	Name      string
	Type      string // "function", "class", "method", "variable"
	StartLine int
	EndLine   int
	Signature string
	Docstring string
}

// Edge represents a directional relationship between two symbols.
type Edge struct {
	ID       int64
	SourceID int64
	TargetID int64
	Type     string // "calls", "imports"
}

// SearchResult extends Symbol with a BM25 relevance score.
type SearchResult struct {
	Symbol
	Rank float64
}

// ════════════════════════════════════════════════════════════════
// Indexer
// ════════════════════════════════════════════════════════════════

// Indexer provides CRUD operations against the context broker's SQLite store.
type Indexer struct {
	db *sql.DB
}

// NewIndexer wraps an existing *sql.DB connection.
func NewIndexer(db *sql.DB) *Indexer {
	return &Indexer{db: db}
}

// Close closes the underlying database connection.
func (ix *Indexer) Close() error {
	return ix.db.Close()
}

// DB returns the underlying *sql.DB for advanced use cases.
func (ix *Indexer) DB() *sql.DB {
	return ix.db
}

// ────────────────────────────────────────────────────────────────
// File operations
// ────────────────────────────────────────────────────────────────

// UpsertFile inserts a new file record or updates the hash and mod_time
// if a record with the same path already exists. Returns the file ID.
func (ix *Indexer) UpsertFile(path, hash string) (int64, error) {
	const q = `
		INSERT INTO files (path, hash, mod_time)
		VALUES (?, ?, datetime('now'))
		ON CONFLICT(path) DO UPDATE SET
			hash = excluded.hash,
			mod_time = datetime('now')
	`
	res, err := ix.db.Exec(q, path, hash)
	if err != nil {
		return 0, fmt.Errorf("UpsertFile(%q): %w", path, err)
	}

	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("UpsertFile(%q) last_insert_id: %w", path, err)
	}

	// ON CONFLICT…DO UPDATE may not update LastInsertId on some drivers.
	// Fall back to a SELECT if LastInsertId returns 0.
	if id == 0 {
		row := ix.db.QueryRow("SELECT id FROM files WHERE path = ?", path)
		if err := row.Scan(&id); err != nil {
			return 0, fmt.Errorf("UpsertFile(%q) fallback select: %w", path, err)
		}
	}

	return id, nil
}

// GetFile retrieves a file record by path. Returns nil if not found.
func (ix *Indexer) GetFile(path string) (*FileRecord, error) {
	const q = `SELECT id, path, hash, mod_time FROM files WHERE path = ?`
	f := &FileRecord{}
	err := ix.db.QueryRow(q, path).Scan(&f.ID, &f.Path, &f.Hash, &f.ModTime)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("GetFile(%q): %w", path, err)
	}
	return f, nil
}

// GetFileHash returns only the MD5 hash for fast change detection.
// Returns empty string and nil error if not found.
func (ix *Indexer) GetFileHash(path string) (string, error) {
	var hash string
	err := ix.db.QueryRow("SELECT hash FROM files WHERE path = ?", path).Scan(&hash)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("GetFileHash(%q): %w", path, err)
	}
	return hash, nil
}

// DeleteFile removes a file record. Cascade deletes its symbols and edges.
func (ix *Indexer) DeleteFile(path string) error {
	_, err := ix.db.Exec("DELETE FROM files WHERE path = ?", path)
	if err != nil {
		return fmt.Errorf("DeleteFile(%q): %w", path, err)
	}
	return nil
}

// ────────────────────────────────────────────────────────────────
// Symbol operations
// ────────────────────────────────────────────────────────────────

// InsertSymbol inserts a symbol definition and returns the new symbol ID.
// FTS5 is synced automatically via the AFTER INSERT trigger.
func (ix *Indexer) InsertSymbol(s *Symbol) (int64, error) {
	const q = `
		INSERT INTO symbols (file_id, name, type, start_line, end_line, signature, docstring)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`
	res, err := ix.db.Exec(q, s.FileID, s.Name, s.Type, s.StartLine, s.EndLine, s.Signature, s.Docstring)
	if err != nil {
		return 0, fmt.Errorf("InsertSymbol(%q): %w", s.Name, err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("InsertSymbol(%q) last_insert_id: %w", s.Name, err)
	}
	return id, nil
}

// GetSymbolsByFile returns all symbols belonging to the given file.
func (ix *Indexer) GetSymbolsByFile(fileID int64) ([]Symbol, error) {
	const q = `
		SELECT id, file_id, name, type, start_line, end_line,
		       COALESCE(signature, ''), COALESCE(docstring, '')
		FROM symbols WHERE file_id = ?
		ORDER BY start_line
	`
	rows, err := ix.db.Query(q, fileID)
	if err != nil {
		return nil, fmt.Errorf("GetSymbolsByFile(%d): %w", fileID, err)
	}
	defer rows.Close()

	var symbols []Symbol
	for rows.Next() {
		var s Symbol
		if err := rows.Scan(&s.ID, &s.FileID, &s.Name, &s.Type,
			&s.StartLine, &s.EndLine, &s.Signature, &s.Docstring); err != nil {
			return nil, fmt.Errorf("GetSymbolsByFile(%d) scan: %w", fileID, err)
		}
		symbols = append(symbols, s)
	}
	return symbols, rows.Err()
}

// GetSymbolByName returns all symbols matching an exact name.
func (ix *Indexer) GetSymbolByName(name string) ([]Symbol, error) {
	const q = `
		SELECT id, file_id, name, type, start_line, end_line,
		       COALESCE(signature, ''), COALESCE(docstring, '')
		FROM symbols WHERE name = ?
	`
	rows, err := ix.db.Query(q, name)
	if err != nil {
		return nil, fmt.Errorf("GetSymbolByName(%q): %w", name, err)
	}
	defer rows.Close()

	var symbols []Symbol
	for rows.Next() {
		var s Symbol
		if err := rows.Scan(&s.ID, &s.FileID, &s.Name, &s.Type,
			&s.StartLine, &s.EndLine, &s.Signature, &s.Docstring); err != nil {
			return nil, fmt.Errorf("GetSymbolByName(%q) scan: %w", name, err)
		}
		symbols = append(symbols, s)
	}
	return symbols, rows.Err()
}

// DeleteSymbolsByFile bulk-deletes all symbols for a file.
// The FTS5 AFTER DELETE trigger automatically cleans up the search index.
func (ix *Indexer) DeleteSymbolsByFile(fileID int64) error {
	_, err := ix.db.Exec("DELETE FROM symbols WHERE file_id = ?", fileID)
	if err != nil {
		return fmt.Errorf("DeleteSymbolsByFile(%d): %w", fileID, err)
	}
	return nil
}

// ────────────────────────────────────────────────────────────────
// Edge operations
// ────────────────────────────────────────────────────────────────

// InsertEdge creates a directional relationship between two symbols.
func (ix *Indexer) InsertEdge(sourceID, targetID int64, edgeType string) (int64, error) {
	const q = `INSERT INTO edges (source_id, target_id, type) VALUES (?, ?, ?)`
	res, err := ix.db.Exec(q, sourceID, targetID, edgeType)
	if err != nil {
		return 0, fmt.Errorf("InsertEdge(%d→%d, %q): %w", sourceID, targetID, edgeType, err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("InsertEdge last_insert_id: %w", err)
	}
	return id, nil
}

// GetEdgesFrom returns outgoing edges from a symbol (what it calls/imports).
func (ix *Indexer) GetEdgesFrom(symbolID int64) ([]Edge, error) {
	const q = `SELECT id, source_id, target_id, type FROM edges WHERE source_id = ?`
	rows, err := ix.db.Query(q, symbolID)
	if err != nil {
		return nil, fmt.Errorf("GetEdgesFrom(%d): %w", symbolID, err)
	}
	defer rows.Close()

	var edges []Edge
	for rows.Next() {
		var e Edge
		if err := rows.Scan(&e.ID, &e.SourceID, &e.TargetID, &e.Type); err != nil {
			return nil, fmt.Errorf("GetEdgesFrom(%d) scan: %w", symbolID, err)
		}
		edges = append(edges, e)
	}
	return edges, rows.Err()
}

// GetEdgesTo returns incoming edges to a symbol (what calls/imports it).
func (ix *Indexer) GetEdgesTo(symbolID int64) ([]Edge, error) {
	const q = `SELECT id, source_id, target_id, type FROM edges WHERE target_id = ?`
	rows, err := ix.db.Query(q, symbolID)
	if err != nil {
		return nil, fmt.Errorf("GetEdgesTo(%d): %w", symbolID, err)
	}
	defer rows.Close()

	var edges []Edge
	for rows.Next() {
		var e Edge
		if err := rows.Scan(&e.ID, &e.SourceID, &e.TargetID, &e.Type); err != nil {
			return nil, fmt.Errorf("GetEdgesTo(%d) scan: %w", symbolID, err)
		}
		edges = append(edges, e)
	}
	return edges, rows.Err()
}

// DeleteEdgesForFile removes all edges where the source OR target symbol
// belongs to the given file.
func (ix *Indexer) DeleteEdgesForFile(fileID int64) error {
	const q = `
		DELETE FROM edges
		WHERE source_id IN (SELECT id FROM symbols WHERE file_id = ?)
		   OR target_id IN (SELECT id FROM symbols WHERE file_id = ?)
	`
	_, err := ix.db.Exec(q, fileID, fileID)
	if err != nil {
		return fmt.Errorf("DeleteEdgesForFile(%d): %w", fileID, err)
	}
	return nil
}

// ────────────────────────────────────────────────────────────────
// FTS5 Search
// ────────────────────────────────────────────────────────────────

// SearchSymbols performs a full-text search across symbol names, types,
// signatures, and docstrings. Results are ranked by BM25 relevance.
func (ix *Indexer) SearchSymbols(query string, limit int) ([]SearchResult, error) {
	if limit <= 0 {
		limit = 20
	}
	const q = `
		SELECT s.id, s.file_id, s.name, s.type, s.start_line, s.end_line,
		       COALESCE(s.signature, ''), COALESCE(s.docstring, ''),
		       bm25(symbols_fts) AS rank
		FROM symbols_fts fts
		JOIN symbols s ON s.id = fts.rowid
		WHERE symbols_fts MATCH ?
		ORDER BY rank
		LIMIT ?
	`
	rows, err := ix.db.Query(q, query, limit)
	if err != nil {
		return nil, fmt.Errorf("SearchSymbols(%q): %w", query, err)
	}
	defer rows.Close()

	var results []SearchResult
	for rows.Next() {
		var r SearchResult
		if err := rows.Scan(&r.ID, &r.FileID, &r.Name, &r.Type,
			&r.StartLine, &r.EndLine, &r.Signature, &r.Docstring,
			&r.Rank); err != nil {
			return nil, fmt.Errorf("SearchSymbols(%q) scan: %w", query, err)
		}
		results = append(results, r)
	}
	return results, rows.Err()
}

// ────────────────────────────────────────────────────────────────
// Composite: Atomic Re-index
// ────────────────────────────────────────────────────────────────

// ReindexFile performs an atomic re-index of a single file:
//  1. Upsert the file record (insert or update hash/mod_time)
//  2. Delete all existing edges involving the file's symbols
//  3. Delete all existing symbols for the file
//  4. Insert the new symbols
//
// The entire operation runs inside a transaction. If any step fails,
// the database is left unchanged.
func (ix *Indexer) ReindexFile(path, hash string, symbols []Symbol) (int64, error) {
	tx, err := ix.db.Begin()
	if err != nil {
		return 0, fmt.Errorf("ReindexFile(%q): begin tx: %w", path, err)
	}
	defer tx.Rollback() // no-op if committed

	// 1. Upsert file
	_, err = tx.Exec(`
		INSERT INTO files (path, hash, mod_time)
		VALUES (?, ?, datetime('now'))
		ON CONFLICT(path) DO UPDATE SET
			hash = excluded.hash,
			mod_time = datetime('now')
	`, path, hash)
	if err != nil {
		return 0, fmt.Errorf("ReindexFile(%q): upsert file: %w", path, err)
	}

	// Always use SELECT to get the file ID — LastInsertId() is unreliable
	// with ON CONFLICT DO UPDATE in modernc.org/sqlite transactions.
	var fileID int64
	if err := tx.QueryRow("SELECT id FROM files WHERE path = ?", path).Scan(&fileID); err != nil {
		return 0, fmt.Errorf("ReindexFile(%q): select file id: %w", path, err)
	}

	// 2. Delete existing edges involving this file's symbols
	_, err = tx.Exec(`
		DELETE FROM edges
		WHERE source_id IN (SELECT id FROM symbols WHERE file_id = ?)
		   OR target_id IN (SELECT id FROM symbols WHERE file_id = ?)
	`, fileID, fileID)
	if err != nil {
		return 0, fmt.Errorf("ReindexFile(%q): delete edges: %w", path, err)
	}

	// 3. Delete existing symbols (triggers clean up FTS)
	_, err = tx.Exec("DELETE FROM symbols WHERE file_id = ?", fileID)
	if err != nil {
		return 0, fmt.Errorf("ReindexFile(%q): delete symbols: %w", path, err)
	}

	// 4. Insert new symbols
	stmt, err := tx.Prepare(`
		INSERT INTO symbols (file_id, name, type, start_line, end_line, signature, docstring)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`)
	if err != nil {
		return 0, fmt.Errorf("ReindexFile(%q): prepare insert: %w", path, err)
	}
	defer stmt.Close()

	for _, s := range symbols {
		if _, err := stmt.Exec(fileID, s.Name, s.Type, s.StartLine, s.EndLine, s.Signature, s.Docstring); err != nil {
			return 0, fmt.Errorf("ReindexFile(%q): insert symbol %q: %w", path, s.Name, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("ReindexFile(%q): commit: %w", path, err)
	}
	return fileID, nil
}
