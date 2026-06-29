package graph

import (
	"fmt"

	"gonum.org/v1/gonum/graph/simple"

	"github.com/contextbroker/context-broker/internal/db"
)

// SymbolNode wraps a db.Symbol to satisfy gonum's graph.Node interface.
type SymbolNode struct {
	Symbol db.Symbol
}

// ID returns the underlying symbol's unique database ID.
func (n SymbolNode) ID() int64 {
	return n.Symbol.ID
}

// DependencyGraph maintains an in-memory gonum directed graph of symbol dependencies.
type DependencyGraph struct {
	g     *simple.DirectedGraph
	nodes map[int64]SymbolNode
}

// NewDependencyGraph constructs an empty DependencyGraph.
func NewDependencyGraph() *DependencyGraph {
	return &DependencyGraph{
		g:     simple.NewDirectedGraph(),
		nodes: make(map[int64]SymbolNode),
	}
}

// Clear resets the graph.
func (dg *DependencyGraph) Clear() {
	dg.g = simple.NewDirectedGraph()
	dg.nodes = make(map[int64]SymbolNode)
}

// BuildFromDB syncs the in-memory graph with all symbols and edges stored in SQLite.
func (dg *DependencyGraph) BuildFromDB(indexer *db.Indexer) error {
	dg.Clear()

	// 1. Fetch all files from DB to load their symbols
	// We query directly or through indexer
	rows, err := indexer.DB().Query("SELECT id, file_id, name, type, start_line, end_line, COALESCE(signature, ''), COALESCE(docstring, '') FROM symbols")
	if err != nil {
		return fmt.Errorf("BuildFromDB load symbols: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var s db.Symbol
		if err := rows.Scan(&s.ID, &s.FileID, &s.Name, &s.Type, &s.StartLine, &s.EndLine, &s.Signature, &s.Docstring); err != nil {
			return fmt.Errorf("BuildFromDB scan symbol: %w", err)
		}
		node := SymbolNode{Symbol: s}
		dg.nodes[s.ID] = node
		dg.g.AddNode(node)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("BuildFromDB symbol rows: %w", err)
	}

	// 2. Load edges
	edgeRows, err := indexer.DB().Query("SELECT id, source_id, target_id, type FROM edges")
	if err != nil {
		return fmt.Errorf("BuildFromDB load edges: %w", err)
	}
	defer edgeRows.Close()

	for edgeRows.Next() {
		var e db.Edge
		if err := edgeRows.Scan(&e.ID, &e.SourceID, &e.TargetID, &e.Type); err != nil {
			return fmt.Errorf("BuildFromDB scan edge: %w", err)
		}
		srcNode := dg.g.Node(e.SourceID)
		tgtNode := dg.g.Node(e.TargetID)
		if srcNode != nil && tgtNode != nil {
			dg.g.SetEdge(dg.g.NewEdge(srcNode, tgtNode))
		}
	}
	return edgeRows.Err()
}

// GetNode returns the SymbolNode for a given symbol ID, if present.
func (dg *DependencyGraph) GetNode(symbolID int64) (SymbolNode, bool) {
	node, ok := dg.nodes[symbolID]
	return node, ok
}

// NodeCount returns the total number of nodes in the graph.
func (dg *DependencyGraph) NodeCount() int {
	return dg.g.Nodes().Len()
}

// EdgeCount returns total edges in the graph.
func (dg *DependencyGraph) EdgeCount() int {
	return dg.g.Edges().Len()
}
