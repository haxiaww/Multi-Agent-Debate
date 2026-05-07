package topology

import (
	"sort"

	"github.com/Ripefog/EpiDebate/internal/domain"
)

// CortexStyle creates a sparse network where each agent connects to the K most
// SIMILAR agents based on argument content embeddings.
//
// This approximates the CortexDebate (ACL 2025) routing strategy:
// instead of connecting epistemically distant agents (EDWS), CortexStyle
// routes information through trusted (high-similarity) peers.
//
// Trust(i,j) = cosine_similarity(content_embedding_i, content_embedding_j).
// Each agent connects to the top-K most trusted peers.
//
// Key differences from other topologies:
//   - SparseRandom: random peer selection (no similarity consideration)
//   - EDWS: connects most DIVERSE agents (lowest cosine similarity)
//   - AntiEDWS: connects most similar agents using reasoning embeddings
//   - CortexStyle: connects most similar agents using content embeddings
//
// This implementation is an approximation of full CortexDebate, which uses
// Multi-Dimensional Scaling (MDS) projection. We use raw cosine similarity
// as a trust proxy. The topology is named "cortex_style" (not "cortex_debate")
// to reflect this approximation.
type CortexStyle struct {
	K int // Connections per agent (default: 3)
}

func NewCortexStyle() *CortexStyle { return &CortexStyle{K: 3} }

func (t *CortexStyle) Build(profiles []*domain.AgentProfile, args []*domain.Argument) ([][]int, error) {
	n := len(profiles)
	adj := zeroMatrix(n)
	if n <= 1 {
		return adj, nil
	}

	// Build per-agent embedding from argument content (NOT reasoning trace).
	// Falls back to BeliefState if no argument embedding exists.
	embeddings := make([][]float64, n)
	for i, p := range profiles {
		embeddings[i] = p.BeliefState // default fallback
		for k := len(args) - 1; k >= 0; k-- {
			if args[k].AgentID == p.ID && len(args[k].Embedding) > 0 {
				embeddings[i] = args[k].Embedding // content embedding
				break
			}
		}
	}

	for i := 0; i < n; i++ {
		similarities := make([]indexedDist, 0, n-1)

		for j := 0; j < n; j++ {
			if i == j {
				continue
			}
			// Trust = cosine similarity = 1 - epistemic distance
			dist := epistemicDistance(embeddings[i], embeddings[j])
			similarities = append(similarities, indexedDist{
				index: j,
				dist:  dist, // lower dist = higher similarity = higher trust
			})
		}

		// Sort by distance ASCENDING (most similar / highest trust first)
		sort.Slice(similarities, func(a, b int) bool {
			return similarities[a].dist < similarities[b].dist
		})

		// Connect to top-K most trusted (most similar) agents
		for c := 0; c < t.K && c < len(similarities); c++ {
			adj[i][similarities[c].index] = 1
		}
	}

	return adj, nil
}

func (t *CortexStyle) Name() string { return "cortex_style" }
