// Package db provides SQLite-backed storage for the Code Context Broker,
// including schema management, CRUD operations, and FTS5 full-text search.
package db

import (
	"database/sql"
	_ "embed"
	"fmt"
	"strings"

	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schemaSQL string

// OpenDB opens (or creates) a SQLite database at the given DSN, configures
// WAL mode, foreign keys, and a busy timeout, then initializes the schema.
//
// For production use, pass a file path like "context_broker.db".
// For tests, pass ":memory:" or "file::memory:?cache=shared".
func OpenDB(dsn string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("db.OpenDB: open %q: %w", dsn, err)
	}

	// CRITICAL: database/sql maintains a connection pool. Pragmas like
	// foreign_keys are per-connection state. If the pool opens a second
	// connection, it won't have the pragma set, causing FK violations
	// inside transactions. Pinning to a single connection avoids this.
	db.SetMaxOpenConns(1)

	// Verify the connection is alive.
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("db.OpenDB: ping: %w", err)
	}

	// Set pragmas for performance and correctness.
	pragmas := []string{
		"PRAGMA journal_mode=WAL",
		"PRAGMA foreign_keys=ON",
		"PRAGMA busy_timeout=5000",
	}
	for _, p := range pragmas {
		if _, err := db.Exec(p); err != nil {
			db.Close()
			return nil, fmt.Errorf("db.OpenDB: %s: %w", p, err)
		}
	}

	// Execute the schema DDL. We split on semicolons and execute each
	// statement individually because modernc.org/sqlite's Exec does not
	// reliably handle multi-statement strings containing CREATE TRIGGER.
	if err := execSchema(db, schemaSQL); err != nil {
		db.Close()
		return nil, fmt.Errorf("db.OpenDB: schema init: %w", err)
	}

	return db, nil
}

// execSchema splits the schema SQL into individual statements and executes
// each one. This is necessary because some SQLite drivers don't handle
// multi-statement execution well, especially with triggers and virtual tables.
func execSchema(db *sql.DB, schema string) error {
	// Split on semicolons that end statements. We need to be careful with
	// triggers which contain semicolons inside BEGIN...END blocks.
	stmts := splitStatements(schema)
	for _, stmt := range stmts {
		stmt = strings.TrimSpace(stmt)
		if stmt == "" {
			continue
		}
		if _, err := db.Exec(stmt); err != nil {
			return fmt.Errorf("executing %q: %w", truncate(stmt, 80), err)
		}
	}
	return nil
}

// splitStatements splits SQL text into individual statements, respecting
// BEGIN...END blocks used in triggers.
func splitStatements(sql string) []string {
	var stmts []string
	var current strings.Builder
	inTrigger := false

	lines := strings.Split(sql, "\n")
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		upper := strings.ToUpper(trimmed)

		// Skip pure comment lines
		if strings.HasPrefix(trimmed, "--") {
			continue
		}

		current.WriteString(line)
		current.WriteString("\n")

		// Detect trigger BEGIN
		if !inTrigger && strings.HasPrefix(upper, "CREATE TRIGGER") {
			inTrigger = true
			continue
		}

		if inTrigger {
			// Trigger END is signaled by "END;"
			if strings.HasPrefix(upper, "END;") {
				inTrigger = false
				stmts = append(stmts, current.String())
				current.Reset()
			}
			continue
		}

		// For non-trigger statements, split on semicolon
		if strings.HasSuffix(trimmed, ";") || strings.HasSuffix(trimmed, ");") {
			stmts = append(stmts, current.String())
			current.Reset()
		}
	}

	// Catch any trailing statement without semicolon
	if remaining := strings.TrimSpace(current.String()); remaining != "" {
		stmts = append(stmts, remaining)
	}

	return stmts
}

// truncate shortens a string for error messages.
func truncate(s string, maxLen int) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) > maxLen {
		return s[:maxLen] + "..."
	}
	return s
}
