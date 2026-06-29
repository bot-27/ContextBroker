package graph

import (
	"fmt"

	"github.com/contextbroker/context-broker/internal/db"
)

// ImpactedSymbol represents a symbol affected by a change, including its traversal depth.
type ImpactedSymbol struct {
	Symbol db.Symbol `json:"symbol"`
	Depth  int       `json:"depth"`
}

// BlastRadiusResult contains the target symbol and all upstream dependencies impacted.
type BlastRadiusResult struct {
	TargetSymbol db.Symbol        `json:"target_symbol"`
	Impacted     []ImpactedSymbol `json:"impacted"`
	TotalCount   int              `json:"total_count"`
}

// GetBlastRadius computes the ripple effect of modifying targetSymbolID by traversing incoming edges.
// maxDepth controls how many levels upstream to explore (-1 or 0 for unlimited).
func (dg *DependencyGraph) GetBlastRadius(targetSymbolID int64, maxDepth int) (*BlastRadiusResult, error) {
	targetNode, ok := dg.nodes[targetSymbolID]
	if !ok {
		return nil, fmt.Errorf("symbol ID %d not found in graph", targetSymbolID)
	}

	result := &BlastRadiusResult{
		TargetSymbol: targetNode.Symbol,
		Impacted:     []ImpactedSymbol{},
	}

	if maxDepth <= 0 {
		maxDepth = 999999 // effectively unlimited
	}

	visited := make(map[int64]bool)
	visited[targetSymbolID] = true

	// BFS Queue holding (symbolID, depth)
	type queueItem struct {
		id    int64
		depth int
	}

	queue := []queueItem{{id: targetSymbolID, depth: 0}}

	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]

		if curr.depth >= maxDepth {
			continue
		}

		// Incoming edges point from callers to the current symbol
		inNodes := dg.g.To(curr.id)
		for inNodes.Next() {
			callerID := inNodes.Node().ID()
			if !visited[callerID] {
				visited[callerID] = true
				nextDepth := curr.depth + 1

				if callerNode, exists := dg.nodes[callerID]; exists {
					result.Impacted = append(result.Impacted, ImpactedSymbol{
						Symbol: callerNode.Symbol,
						Depth:  nextDepth,
					})
					queue = append(queue, queueItem{id: callerID, depth: nextDepth})
				}
			}
		}
	}

	result.TotalCount = len(result.Impacted)
	return result, nil
}
