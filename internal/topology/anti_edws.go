package topology

import (
	"sort"

	"github.com/Ripefog/EpiDebate/internal/domain"
)

// AntiEDWS is the inverted EDWS topology: connects each agent to the K most
// SIMILAR agents (lowest epistemic distance) instead of the most diverse.
// Used in T5 ablation to test the diversity hypothesis.
type AntiEDWS struct {
	K int // Connections per agent (default: 3)
}

func NewAntiEDWS() *AntiEDWS { return &AntiEDWS{K: 3} }

func (t *AntiEDWS) Build(profiles []*domain.AgentProfile, args []*domain.Argument) ([][]int, error) {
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

	for i := 0; i < n; i++ {
		distances := make([]indexedDist, 0, n-1)

		for j := 0; j < n; j++ {
			if i == j {
				continue
			}
			d := epistemicDistance(embeddings[i], embeddings[j])
			distances = append(distances, indexedDist{index: j, dist: d})
		}

		// Sort by distance ASCENDING (most similar first — inverted EDWS)
		sort.Slice(distances, func(a, b int) bool {
			return distances[a].dist < distances[b].dist
		})

		// Connect to top-K most similar agents
		for c := 0; c < t.K && c < len(distances); c++ {
			adj[i][distances[c].index] = 1
		}
	}

	return adj, nil
}

func (t *AntiEDWS) Name() string { return "anti_edws" }
