package main

import (
	"bytes"
	"context"
	"crypto/md5"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/contextbroker/context-broker/internal/api"
	"github.com/contextbroker/context-broker/internal/db"
	"github.com/contextbroker/context-broker/internal/graph"
	mcpserver "github.com/contextbroker/context-broker/internal/mcp"
	"github.com/contextbroker/context-broker/internal/parser"
	"github.com/contextbroker/context-broker/internal/watcher"
)

func main() {
	targetDir := flag.String("dir", ".", "Target codebase directory to monitor and index")
	port := flag.Int("port", 7331, "HTTP API server port")
	runMCP := flag.Bool("mcp", false, "Run MCP server on stdio")
	dbPath := flag.String("db", "", "Custom SQLite database file path (defaults to <dir>/.contextbroker/context_broker.db)")
	flag.Parse()

	absTarget, err := filepath.Abs(*targetDir)
	if err != nil {
		log.Fatalf("Invalid target directory: %v", err)
	}

	// 1. Prepare persistent storage directory (.contextbroker/) inside target codebase
	brokerDir := filepath.Join(absTarget, ".contextbroker")
	if err := os.MkdirAll(brokerDir, 0755); err != nil {
		log.Fatalf("[Broker] Failed to create metadata directory %s: %v", brokerDir, err)
	}

	// Ensure .contextbroker/ is ignored by git
	ensureGitignore(absTarget, ".contextbroker/")

	finalDBPath := *dbPath
	if finalDBPath == "" {
		finalDBPath = filepath.Join(brokerDir, "context_broker.db")
	}

	log.Printf("[Broker] Starting Code Context Broker...")
	log.Printf("[Broker] Target codebase: %s", absTarget)
	log.Printf("[Broker] Persistent DB:   %s", finalDBPath)

	// 2. Initialize Database (Persistent SQLite WAL)
	database, err := db.OpenDB(finalDBPath)
	if err != nil {
		log.Fatalf("[Broker] Database init error: %v", err)
	}
	indexer := db.NewIndexer(database)
	defer indexer.Close()

	// 3. Initialize Graph and Parser
	depGraph := graph.NewDependencyGraph()
	codeParser := parser.NewMultiParser(
		parser.NewGoParser(),
		parser.NewPythonParser(),
		parser.NewJSParser(),
	)

	// 4. Perform Initial Scan & Re-index
	log.Printf("[Broker] Running scan and cache validation...")
	scanStart := time.Now()
	indexedCount := 0

	err = filepath.WalkDir(absTarget, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := d.Name()
		if d.IsDir() && (strings.HasPrefix(name, ".") || name == "vendor" || name == "node_modules" || name == "venv") {
			return filepath.SkipDir
		}
		if !d.IsDir() && codeParser.SupportsExtension(filepath.Ext(name)) {
			src, err := os.ReadFile(path)
			if err != nil {
				return nil
			}
			rel, _ := filepath.Rel(absTarget, path)
			rel = filepath.ToSlash(rel)
			hash := fmt.Sprintf("%x", md5.Sum(src))

			existingHash, _ := indexer.GetFileHash(rel)
			if existingHash != hash {
				symbols, _, err := parser.ParseAndIndex(codeParser, filepath.Base(path), src)
				if err == nil {
					_, _ = indexer.ReindexFile(rel, hash, symbols)
					indexedCount++
				}
			}
		}
		return nil
	})
	if err != nil {
		log.Printf("[Broker] Warning during scan: %v", err)
	}

	log.Printf("[Broker] Scan complete in %v (updated %d files)", time.Since(scanStart), indexedCount)

	// 5. Build In-Memory Graph from Persistent DB
	if err := depGraph.BuildFromDB(indexer); err != nil {
		log.Fatalf("[Broker] Graph build error: %v", err)
	}
	log.Printf("[Broker] Dependency graph loaded (%d nodes, %d edges)", depGraph.NodeCount(), depGraph.EdgeCount())

	// 6. Setup Watcher
	wt, err := watcher.NewWatcher(absTarget, indexer, codeParser, 500*time.Millisecond)
	if err != nil {
		log.Fatalf("[Broker] Watcher init error: %v", err)
	}
	defer wt.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// On change callback updates the in-memory graph
	err = wt.Start(ctx, func(relPath string, symbols []db.Symbol) {
		log.Printf("[Watcher] File updated: %s (re-building graph)", relPath)
		_ = depGraph.BuildFromDB(indexer)
	})
	if err != nil {
		log.Fatalf("[Broker] Watcher start error: %v", err)
	}
	log.Printf("[Broker] Background watcher active (500ms debounce)")

	// 7. Setup HTTP API Server
	apiServer := api.NewServer(indexer, depGraph)
	mux := http.NewServeMux()
	apiServer.RegisterRoutes(mux)

	addr := fmt.Sprintf(":%d", *port)
	httpServer := &http.Server{
		Addr:    addr,
		Handler: mux,
	}

	go func() {
		log.Printf("[Broker] HTTP API listening on http://localhost%s", addr)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Printf("[Broker] HTTP server error: %v", err)
		}
	}()

	// 8. Handle MCP or Graceful Shutdown
	mcpSrv := mcpserver.NewServer(indexer, depGraph)

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)

	if *runMCP {
		log.Printf("[Broker] Running MCP Server on stdio...")
		go func() {
			if err := mcpSrv.MCPServer().Run(ctx, &mcpsdk.StdioTransport{}); err != nil {
				log.Printf("[Broker] MCP server exited: %v", err)
			}
		}()
	}

	<-sigChan
	log.Printf("[Broker] Shutting down...")
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer shutdownCancel()
	_ = httpServer.Shutdown(shutdownCtx)
	log.Printf("[Broker] Clean shutdown complete. Database state is safely stored in %s", finalDBPath)
}

// ensureGitignore makes sure the specified entry exists in .gitignore.
func ensureGitignore(targetDir, entry string) {
	gitignorePath := filepath.Join(targetDir, ".gitignore")
	data, err := os.ReadFile(gitignorePath)
	if err == nil {
		if bytes.Contains(data, []byte(entry)) || bytes.Contains(data, []byte(strings.TrimSuffix(entry, "/"))) {
			return
		}
	}

	f, err := os.OpenFile(gitignorePath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return
	}
	defer f.Close()

	if len(data) > 0 && !bytes.HasSuffix(data, []byte("\n")) {
		_, _ = f.WriteString("\n")
	}
	_, _ = f.WriteString("# Code Context Broker cache\n" + entry + "\n")
}
