package topology

import (
	"math"
	"sort"

	"github.com/Ripefog/EpiDebate/internal/domain"
)

// EDWS (Epistemic Distance-Weighted Sparse) creates a sparse network
// where each agent connects to the K agents with highest epistemic distance
// in the embedding space (using cosine similarity).
//
// Epistemic distance = 1 - cosine_similarity(embedding_i, embedding_j).
// Higher distance → more diverse perspectives → stronger connection.
type EDWS struct {
	K              int     // Number of connections per agent (default: 2)
	DistanceThreshold float64 // Minimum distance to form connection (default: 0.3)
}

func NewEDWS() *EDWS { return &EDWS{K: 3, DistanceThreshold: 0.3} }

func (t *EDWS) Build(profiles []*domain.AgentProfile, args []*domain.Argument) ([][]int, error) {
	n := len(profiles)
	adj := zeroMatrix(n)

	// Build per-agent embedding: latest argument embedding with BeliefState fallback
	embeddings := make([][]float64, n)
	for i, p := range profiles {
		embeddings[i] = p.BeliefState // default fallback
		for k := len(args) - 1; k >= 0; k-- {
			if args[k].AgentID == p.ID && len(args[k].ReasoningEmbedding) > 0 {
				embeddings[i] = args[k].ReasoningEmbedding
				break
			}
		}
	}

	// Compute pairwise epistemic distances from embeddings
	for i := 0; i < n; i++ {
		distances := make([]indexedDist, 0, n-1)

		for j := 0; j < n; j++ {
			if i == j {
				continue
			}
			d := epistemicDistance(embeddings[i], embeddings[j])
			distances = append(distances, indexedDist{index: j, dist: d})
		}

		// Sort by distance descending (most epistemically distant first)
		sort.Slice(distances, func(a, b int) bool {
			return distances[a].dist > distances[b].dist
		})

		// Connect to top-K most distant agents (above threshold)
		count := 0
		for _, d := range distances {
			if count >= t.K {
				break
			}
			if d.dist >= t.DistanceThreshold {
				adj[i][d.index] = 1
				count++
			}
		}
	}

	return adj, nil
}

func (t *EDWS) Name() string { return "edws" }

type indexedDist struct {
	index int
	dist  float64
}

// epistemicDistance computes 1 - cosine_similarity between two vectors.
func epistemicDistance(a, b []float64) float64 {
	if len(a) == 0 || len(b) == 0 || len(a) != len(b) {
		return 1.0 // Maximum distance if no belief state
	}

	var dot, normA, normB float64
	for i := range a {
		dot += a[i] * b[i]
		normA += a[i] * a[i]
		normB += b[i] * b[i]
	}

	if normA == 0 || normB == 0 {
		return 1.0
	}

	cosSim := dot / (math.Sqrt(normA) * math.Sqrt(normB))
	return 1.0 - cosSim
}
