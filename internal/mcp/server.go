package mcp

import (
	"context"
	"encoding/json"
	"fmt"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/contextbroker/context-broker/internal/db"
	"github.com/contextbroker/context-broker/internal/graph"
)

// Server encapsulates the MCP Server instance and tools.
type Server struct {
	mcpServer *mcpsdk.Server
	indexer   *db.Indexer
	graph     *graph.DependencyGraph
}

// NewServer initializes and registers all codebase intelligence tools.
func NewServer(indexer *db.Indexer, dg *graph.DependencyGraph) *Server {
	impl := &mcpsdk.Implementation{
		Name:    "context-broker",
		Version: "1.0.0",
	}

	s := mcpsdk.NewServer(impl, nil)
	srv := &Server{
		mcpServer: s,
		indexer:   indexer,
		graph:     dg,
	}

	srv.registerTools()
	return srv
}

// MCPServer returns the underlying MCP server.
func (s *Server) MCPServer() *mcpsdk.Server {
	return s.mcpServer
}

type SearchInput struct {
	Query string `json:"query"`
}

type SymbolInput struct {
	Name string `json:"name"`
}

type DepInput struct {
	SymbolID int64 `json:"symbol_id"`
}

type BlastInput struct {
	SymbolID int64 `json:"symbol_id"`
	MaxDepth int   `json:"max_depth"`
}

func (s *Server) registerTools() {
	// 1. search_codebase
	mcpsdk.AddTool(s.mcpServer, &mcpsdk.Tool{
		Name:        "search_codebase",
		Description: "Perform full-text search across symbol names, signatures, and docstrings in the codebase.",
	}, func(ctx context.Context, req *mcpsdk.CallToolRequest, input SearchInput) (*mcpsdk.CallToolResult, any, error) {
		results, err := s.indexer.SearchSymbols(input.Query, 20)
		if err != nil {
			return nil, nil, fmt.Errorf("search failed: %w", err)
		}
		bytes, _ := json.MarshalIndent(results, "", "  ")
		res := &mcpsdk.CallToolResult{
			Content: []mcpsdk.Content{
				&mcpsdk.TextContent{Text: string(bytes)},
			},
		}
		return res, nil, nil
	})

	// 2. get_symbol_definition
	mcpsdk.AddTool(s.mcpServer, &mcpsdk.Tool{
		Name:        "get_symbol_definition",
		Description: "Retrieve exact symbol definitions, location, signature, and docstrings by name.",
	}, func(ctx context.Context, req *mcpsdk.CallToolRequest, input SymbolInput) (*mcpsdk.CallToolResult, any, error) {
		symbols, err := s.indexer.GetSymbolByName(input.Name)
		if err != nil {
			return nil, nil, fmt.Errorf("get_symbol_definition failed: %w", err)
		}
		bytes, _ := json.MarshalIndent(symbols, "", "  ")
		res := &mcpsdk.CallToolResult{
			Content: []mcpsdk.Content{
				&mcpsdk.TextContent{Text: string(bytes)},
			},
		}
		return res, nil, nil
	})

	// 3. get_dependencies
	mcpsdk.AddTool(s.mcpServer, &mcpsdk.Tool{
		Name:        "get_dependencies",
		Description: "Get direct incoming and outgoing dependency edges for a specific symbol ID.",
	}, func(ctx context.Context, req *mcpsdk.CallToolRequest, input DepInput) (*mcpsdk.CallToolResult, any, error) {
		outgoing, err := s.indexer.GetEdgesFrom(input.SymbolID)
		if err != nil {
			return nil, nil, err
		}
		incoming, err := s.indexer.GetEdgesTo(input.SymbolID)
		if err != nil {
			return nil, nil, err
		}

		data := map[string]interface{}{
			"symbol_id": input.SymbolID,
			"outgoing":  outgoing,
			"incoming":  incoming,
		}
		bytes, _ := json.MarshalIndent(data, "", "  ")
		res := &mcpsdk.CallToolResult{
			Content: []mcpsdk.Content{
				&mcpsdk.TextContent{Text: string(bytes)},
			},
		}
		return res, nil, nil
	})

	// 4. get_blast_radius
	mcpsdk.AddTool(s.mcpServer, &mcpsdk.Tool{
		Name:        "get_blast_radius",
		Description: "Calculate downstream and upstream blast radius / ripple impact if a symbol changes.",
	}, func(ctx context.Context, req *mcpsdk.CallToolRequest, input BlastInput) (*mcpsdk.CallToolResult, any, error) {
		blastRes, err := s.graph.GetBlastRadius(input.SymbolID, input.MaxDepth)
		if err != nil {
			return nil, nil, err
		}
		bytes, _ := json.MarshalIndent(blastRes, "", "  ")
		res := &mcpsdk.CallToolResult{
			Content: []mcpsdk.Content{
				&mcpsdk.TextContent{Text: string(bytes)},
			},
		}
		return res, nil, nil
	})
}
