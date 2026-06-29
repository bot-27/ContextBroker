package graph

import (
	"testing"

	"github.com/contextbroker/context-broker/internal/db"
)

func setupTestGraphDB(t *testing.T) (*db.Indexer, func()) {
	t.Helper()
	database, err := db.OpenDB(":memory:")
	if err != nil {
		t.Fatalf("OpenDB failed: %v", err)
	}
	indexer := db.NewIndexer(database)
	cleanup := func() {
		indexer.Close()
	}
	return indexer, cleanup
}

func TestGraphBuildAndCounts(t *testing.T) {
	indexer, cleanup := setupTestGraphDB(t)
	defer cleanup()

	fileID, _ := indexer.UpsertFile("test.go", "hash1")
	s1, _ := indexer.InsertSymbol(&db.Symbol{FileID: fileID, Name: "FuncA", Type: "function", StartLine: 1, EndLine: 5})
	s2, _ := indexer.InsertSymbol(&db.Symbol{FileID: fileID, Name: "FuncB", Type: "function", StartLine: 10, EndLine: 15})
	indexer.InsertEdge(s1, s2, "calls")

	dg := NewDependencyGraph()
	if err := dg.BuildFromDB(indexer); err != nil {
		t.Fatalf("BuildFromDB failed: %v", err)
	}

	if dg.NodeCount() != 2 {
		t.Errorf("expected 2 nodes, got %d", dg.NodeCount())
	}
	if dg.EdgeCount() != 1 {
		t.Errorf("expected 1 edge, got %d", dg.EdgeCount())
	}

	node, ok := dg.GetNode(s1)
	if !ok || node.Symbol.Name != "FuncA" {
		t.Errorf("GetNode failed for FuncA")
	}
}

func TestPageRank(t *testing.T) {
	indexer, cleanup := setupTestGraphDB(t)
	defer cleanup()

	fileID, _ := indexer.UpsertFile("test.go", "hash1")
	// Graph topology: A calls B, C calls B. B is critical!
	sA, _ := indexer.InsertSymbol(&db.Symbol{FileID: fileID, Name: "FuncA", Type: "function", StartLine: 1, EndLine: 5})
	sB, _ := indexer.InsertSymbol(&db.Symbol{FileID: fileID, Name: "FuncB", Type: "function", StartLine: 10, EndLine: 15})
	sC, _ := indexer.InsertSymbol(&db.Symbol{FileID: fileID, Name: "FuncC", Type: "function", StartLine: 20, EndLine: 25})

	indexer.InsertEdge(sA, sB, "calls")
	indexer.InsertEdge(sC, sB, "calls")

	dg := NewDependencyGraph()
	dg.BuildFromDB(indexer)

	ranks := dg.ComputePageRank(0.85, 100, 1e-6)

	if len(ranks) != 3 {
		t.Fatalf("expected 3 rank scores, got %d", len(ranks))
	}

	// B should have higher rank than A or C
	if ranks[sB] <= ranks[sA] || ranks[sB] <= ranks[sC] {
		t.Errorf("expected FuncB rank (%f) to be higher than FuncA (%f) and FuncC (%f)", ranks[sB], ranks[sA], ranks[sC])
	}
}

func TestBlastRadius(t *testing.T) {
	indexer, cleanup := setupTestGraphDB(t)
	defer cleanup()

	fileID, _ := indexer.UpsertFile("test.go", "hash1")
	// Chain: A calls B, B calls C
	sA, _ := indexer.InsertSymbol(&db.Symbol{FileID: fileID, Name: "FuncA", Type: "function", StartLine: 1, EndLine: 5})
	sB, _ := indexer.InsertSymbol(&db.Symbol{FileID: fileID, Name: "FuncB", Type: "function", StartLine: 10, EndLine: 15})
	sC, _ := indexer.InsertSymbol(&db.Symbol{FileID: fileID, Name: "FuncC", Type: "function", StartLine: 20, EndLine: 25})

	indexer.InsertEdge(sA, sB, "calls")
	indexer.InsertEdge(sB, sC, "calls")

	dg := NewDependencyGraph()
	dg.BuildFromDB(indexer)

	// Blast radius of C (if C changes, B and A are impacted)
	res, err := dg.GetBlastRadius(sC, 0)
	if err != nil {
		t.Fatalf("GetBlastRadius failed: %v", err)
	}

	if res.TotalCount != 2 {
		t.Fatalf("expected 2 impacted symbols for C, got %d", res.TotalCount)
	}

	// Verify depths: B should be depth 1, A should be depth 2
	depths := make(map[string]int)
	for _, imp := range res.Impacted {
		depths[imp.Symbol.Name] = imp.Depth
	}

	if depths["FuncB"] != 1 {
		t.Errorf("expected FuncB depth 1, got %d", depths["FuncB"])
	}
	if depths["FuncA"] != 2 {
		t.Errorf("expected FuncA depth 2, got %d", depths["FuncA"])
	}

	// Test maxDepth limiting (maxDepth = 1 should only return B)
	resLimit, _ := dg.GetBlastRadius(sC, 1)
	if resLimit.TotalCount != 1 || resLimit.Impacted[0].Symbol.Name != "FuncB" {
		t.Errorf("expected only FuncB for maxDepth=1, got %v", resLimit.Impacted)
	}
}
