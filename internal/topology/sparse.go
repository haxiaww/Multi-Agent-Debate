package topology

import (
	"math/rand"

	"github.com/Ripefog/EpiDebate/internal/domain"
)

// SparseRandom creates a sparse random network where each agent connects
// to exactly K other agents chosen uniformly at random (Erdos-Renyi G(n,k)).
// Default K=2 matches proposal Phase 1: "Sparse Random k=2 + Anonymization".
type SparseRandom struct {
	K    int     // Exact connections per agent (default: 2)
	Seed int64   // Random seed for reproducibility (0 = use default rng)
}

func NewSparseRandom() *SparseRandom {
	return &SparseRandom{K: 2, Seed: 0}
}

func NewSparseRandomWithK(k int) *SparseRandom {
	return &SparseRandom{K: k, Seed: 0}
}

func (t *SparseRandom) Build(profiles []*domain.AgentProfile, args []*domain.Argument) ([][]int, error) {
	n := len(profiles)
	adj := zeroMatrix(n)
	if n <= 1 {
		return adj, nil
	}

	// Ensure K doesn't exceed available peers
	k := t.K
	if k >= n {
		k = n - 1
	}

	rng := rand.New(rand.NewSource(t.Seed))
	if t.Seed == 0 {
		rng = rand.New(rand.NewSource(rand.Int63()))
	}

	for i := 0; i < n; i++ {
		// Collect all peer indices
		peers := make([]int, 0, n-1)
		for j := 0; j < n; j++ {
			if i != j {
				peers = append(peers, j)
			}
		}

		// Fisher-Yates shuffle of peers
		rng.Shuffle(len(peers), func(a, b int) {
			peers[a], peers[b] = peers[b], peers[a]
		})

		// Connect to first K shuffled peers
		for c := 0; c < k; c++ {
			adj[i][peers[c]] = 1
		}
	}

	return adj, nil
}

func (t *SparseRandom) Name() string { return "sparse_random" }
