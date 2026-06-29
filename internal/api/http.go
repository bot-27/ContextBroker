package api

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/contextbroker/context-broker/internal/db"
	"github.com/contextbroker/context-broker/internal/graph"
)

// Server encapsulates the HTTP REST API handlers.
type Server struct {
	indexer *db.Indexer
	graph   *graph.DependencyGraph
}

// NewServer initializes an API server instance.
func NewServer(indexer *db.Indexer, dg *graph.DependencyGraph) *Server {
	return &Server{
		indexer: indexer,
		graph:   dg,
	}
}

// RegisterRoutes registers endpoints on an http.ServeMux.
func (s *Server) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/v1/search", s.handleSearch)
	mux.HandleFunc("/api/v1/symbol", s.handleSymbol)
	mux.HandleFunc("/api/v1/dependencies", s.handleDependencies)
	mux.HandleFunc("/api/v1/blast-radius", s.handleBlastRadius)
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	if q == "" {
		http.Error(w, "missing parameter 'q'", http.StatusBadRequest)
		return
	}
	limitStr := r.URL.Query().Get("limit")
	limit := 20
	if limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 {
			limit = l
		}
	}

	results, err := s.indexer.SearchSymbols(q, limit)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, results)
}

func (s *Server) handleSymbol(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	if name == "" {
		http.Error(w, "missing parameter 'name'", http.StatusBadRequest)
		return
	}
	symbols, err := s.indexer.GetSymbolByName(name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, symbols)
}

func (s *Server) handleDependencies(w http.ResponseWriter, r *http.Request) {
	idStr := r.URL.Query().Get("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		http.Error(w, "invalid or missing 'id'", http.StatusBadRequest)
		return
	}

	outgoing, err := s.indexer.GetEdgesFrom(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	incoming, err := s.indexer.GetEdgesTo(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	response := map[string]interface{}{
		"symbol_id": id,
		"outgoing":  outgoing,
		"incoming":  incoming,
	}
	writeJSON(w, response)
}

func (s *Server) handleBlastRadius(w http.ResponseWriter, r *http.Request) {
	idStr := r.URL.Query().Get("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		http.Error(w, "invalid or missing 'id'", http.StatusBadRequest)
		return
	}
	depthStr := r.URL.Query().Get("depth")
	depth := 0
	if depthStr != "" {
		if d, err := strconv.Atoi(depthStr); err == nil {
			depth = d
		}
	}

	res, err := s.graph.GetBlastRadius(id, depth)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	writeJSON(w, res)
}

func writeJSON(w http.ResponseWriter, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(data)
}
