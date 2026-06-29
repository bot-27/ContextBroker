package graph

import (
	"math"

	"gonum.org/v1/gonum/graph"
)

// PageRankResult maps symbol ID to calculated PageRank score.
type PageRankResult map[int64]float64

// ComputePageRank calculates the criticality of each symbol in the graph using power iteration.
// Default recommendations: dampingFactor = 0.85, maxIterations = 100, tolerance = 1e-6.
func (dg *DependencyGraph) ComputePageRank(dampingFactor float64, maxIterations int, tolerance float64) PageRankResult {
	result := make(PageRankResult)
	nodesIter := dg.g.Nodes()
	numNodes := nodesIter.Len()

	if numNodes == 0 {
		return result
	}

	n := float64(numNodes)
	initialRank := 1.0 / n

	// Track active nodes
	nodesList := make([]graph.Node, 0, numNodes)
	for nodesIter.Next() {
		node := nodesIter.Node()
		nodesList = append(nodesList, node)
		result[node.ID()] = initialRank
	}

	if numNodes == 1 {
		return result
	}

	// Precalculate out-degrees
	outDegrees := make(map[int64]int)
	for _, node := range nodesList {
		outDegrees[node.ID()] = dg.g.From(node.ID()).Len()
	}

	// Power iteration loop
	for iter := 0; iter < maxIterations; iter++ {
		nextRank := make(PageRankResult)
		danglingSum := 0.0

		// Calculate rank contributed by dangling nodes (out-degree == 0)
		for _, node := range nodesList {
			id := node.ID()
			if outDegrees[id] == 0 {
				danglingSum += result[id]
			}
		}

		danglingShare := danglingSum / n
		diff := 0.0

		for _, node := range nodesList {
			vID := node.ID()
			inNodes := dg.g.To(vID)
			inSum := 0.0

			for inNodes.Next() {
				uID := inNodes.Node().ID()
				outDeg := outDegrees[uID]
				if outDeg > 0 {
					inSum += result[uID] / float64(outDeg)
				}
			}

			newRank := (1.0-dampingFactor)/n + dampingFactor*(inSum+danglingShare)
			nextRank[vID] = newRank
			diff += math.Abs(newRank - result[vID])
		}

		result = nextRank

		if diff < tolerance {
			break
		}
	}

	return result
}
