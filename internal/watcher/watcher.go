package watcher

import (
	"context"
	"crypto/md5"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"

	"github.com/contextbroker/context-broker/internal/db"
	"github.com/contextbroker/context-broker/internal/parser"
)

// OnChangeCallback is called whenever a file is parsed and re-indexed.
type OnChangeCallback func(relPath string, symbols []db.Symbol)

// Watcher manages fsnotify file watching with debouncing and hash comparison.
type Watcher struct {
	rootDir  string
	indexer  *db.Indexer
	parser   parser.Parser
	debounce time.Duration
	fsw      *fsnotify.Watcher

	mu       sync.Mutex
	timers   map[string]*time.Timer
	exts     map[string]bool
}

// NewWatcher creates a new Watcher instance.
func NewWatcher(rootDir string, indexer *db.Indexer, p parser.Parser, debounceDuration time.Duration) (*Watcher, error) {
	fsw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, fmt.Errorf("failed to create fsnotify watcher: %w", err)
	}

	exts := make(map[string]bool)
	for _, ext := range p.SupportedExtensions() {
		exts[ext] = true
	}

	return &Watcher{
		rootDir:  rootDir,
		indexer:  indexer,
		parser:   p,
		debounce: debounceDuration,
		fsw:      fsw,
		timers:   make(map[string]*time.Timer),
		exts:     exts,
	}, nil
}

// Close stops the watcher and frees underlying resources.
func (w *Watcher) Close() error {
	w.mu.Lock()
	for _, timer := range w.timers {
		timer.Stop()
	}
	w.timers = make(map[string]*time.Timer)
	w.mu.Unlock()
	return w.fsw.Close()
}

// AddRecursive adds rootDir and all subdirectories to the fsnotify watcher.
func (w *Watcher) AddRecursive(dir string) error {
	return filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if strings.HasPrefix(name, ".") || name == "vendor" || name == "node_modules" || name == "venv" {
				return filepath.SkipDir
			}
			if err := w.fsw.Add(path); err != nil {
				return fmt.Errorf("watcher add %s: %w", path, err)
			}
		}
		return nil
	})
}

// Start begins processing filesystem events in a background goroutine until ctx is cancelled.
func (w *Watcher) Start(ctx context.Context, callback OnChangeCallback) error {
	if err := w.AddRecursive(w.rootDir); err != nil {
		return err
	}

	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case event, ok := <-w.fsw.Events:
				if !ok {
					return
				}
				w.handleEvent(event, callback)
			case _, ok := <-w.fsw.Errors:
				if !ok {
					return
				}
			}
		}
	}()

	return nil
}

func (w *Watcher) handleEvent(event fsnotify.Event, callback OnChangeCallback) {
	// If a new directory is created, watch it
	if event.Has(fsnotify.Create) {
		if fi, err := os.Stat(event.Name); err == nil && fi.IsDir() {
			_ = w.AddRecursive(event.Name)
			return
		}
	}

	// Filter by relevant file extension
	ext := filepath.Ext(event.Name)
	if !w.exts[ext] {
		return
	}

	// We care about Write, Create, and Remove events
	if !(event.Has(fsnotify.Write) || event.Has(fsnotify.Create) || event.Has(fsnotify.Remove) || event.Has(fsnotify.Rename)) {
		return
	}

	filePath := event.Name
	w.mu.Lock()
	if timer, exists := w.timers[filePath]; exists {
		timer.Stop()
	}

	// Set debounced timer
	w.timers[filePath] = time.AfterFunc(w.debounce, func() {
		w.processFileChange(filePath, event, callback)
		w.mu.Lock()
		delete(w.timers, filePath)
		w.mu.Unlock()
	})
	w.mu.Unlock()
}

func (w *Watcher) processFileChange(filePath string, event fsnotify.Event, callback OnChangeCallback) {
	rel, err := filepath.Rel(w.rootDir, filePath)
	if err != nil {
		rel = filePath
	}
	rel = filepath.ToSlash(rel)

	// Handle deletion / rename away
	if event.Has(fsnotify.Remove) || event.Has(fsnotify.Rename) {
		if _, err := os.Stat(filePath); os.IsNotExist(err) {
			_ = w.indexer.DeleteFile(rel)
			if callback != nil {
				callback(rel, nil)
			}
			return
		}
	}

	// Read file content
	src, err := os.ReadFile(filePath)
	if err != nil {
		return
	}

	// Compute MD5 hash to prevent unnecessary parsing on rapid saves without content changes
	hash := fmt.Sprintf("%x", md5.Sum(src))
	existingHash, _ := w.indexer.GetFileHash(rel)
	if existingHash == hash {
		return
	}

	// Parse file
	dbSymbols, _, err := parser.ParseAndIndex(w.parser, filepath.Base(filePath), src)
	if err != nil {
		return
	}

	// Re-index into SQLite atomically
	if _, err := w.indexer.ReindexFile(rel, hash, dbSymbols); err != nil {
		return
	}

	if callback != nil {
		callback(rel, dbSymbols)
	}
}
