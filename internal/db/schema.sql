-- ═══════════════════════════════════════════════════════════════
-- Code Context Broker — Database Schema
-- ═══════════════════════════════════════════════════════════════

-- Files: every source file tracked by the broker
CREATE TABLE IF NOT EXISTS files (
    id        INTEGER PRIMARY KEY AUTOINCREMENT,
    path      TEXT    NOT NULL UNIQUE,
    hash      TEXT    NOT NULL,
    mod_time  TEXT    NOT NULL DEFAULT (datetime('now'))
);

-- Symbols: definitions extracted from AST (functions, classes, methods, etc.)
CREATE TABLE IF NOT EXISTS symbols (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    file_id    INTEGER NOT NULL REFERENCES files(id) ON DELETE CASCADE,
    name       TEXT    NOT NULL,
    type       TEXT    NOT NULL,
    start_line INTEGER NOT NULL,
    end_line   INTEGER NOT NULL,
    signature  TEXT,
    docstring  TEXT,
    UNIQUE(file_id, name, type, start_line)
);

-- Edges: relationships between symbols (calls, imports)
CREATE TABLE IF NOT EXISTS edges (
    id        INTEGER PRIMARY KEY AUTOINCREMENT,
    source_id INTEGER NOT NULL REFERENCES symbols(id) ON DELETE CASCADE,
    target_id INTEGER NOT NULL REFERENCES symbols(id) ON DELETE CASCADE,
    type      TEXT    NOT NULL,
    UNIQUE(source_id, target_id, type)
);

-- FTS5: full-text search over symbol metadata
CREATE VIRTUAL TABLE IF NOT EXISTS symbols_fts USING fts5(
    name,
    type,
    signature,
    docstring,
    content='symbols',
    content_rowid='id'
);

-- FTS5 sync triggers
CREATE TRIGGER IF NOT EXISTS symbols_ai AFTER INSERT ON symbols BEGIN
    INSERT INTO symbols_fts(rowid, name, type, signature, docstring)
    VALUES (new.id, new.name, new.type, new.signature, new.docstring);
END;

CREATE TRIGGER IF NOT EXISTS symbols_ad AFTER DELETE ON symbols BEGIN
    INSERT INTO symbols_fts(symbols_fts, rowid, name, type, signature, docstring)
    VALUES ('delete', old.id, old.name, old.type, old.signature, old.docstring);
END;

CREATE TRIGGER IF NOT EXISTS symbols_au AFTER UPDATE ON symbols BEGIN
    INSERT INTO symbols_fts(symbols_fts, rowid, name, type, signature, docstring)
    VALUES ('delete', old.id, old.name, old.type, old.signature, old.docstring);
    INSERT INTO symbols_fts(rowid, name, type, signature, docstring)
    VALUES (new.id, new.name, new.type, new.signature, new.docstring);
END;

-- Performance indexes
CREATE INDEX IF NOT EXISTS idx_symbols_file_id ON symbols(file_id);
CREATE INDEX IF NOT EXISTS idx_symbols_name    ON symbols(name);
CREATE INDEX IF NOT EXISTS idx_edges_source    ON edges(source_id);
CREATE INDEX IF NOT EXISTS idx_edges_target    ON edges(target_id);
