package topology

import "github.com/Ripefog/EpiDebate/internal/domain"

// FullyConnected creates a complete graph where every agent sees every other agent.
type FullyConnected struct{}

func NewFullyConnected() *FullyConnected { return &FullyConnected{} }

func (t *FullyConnected) Build(profiles []*domain.AgentProfile, args []*domain.Argument) ([][]int, error) {
	n := len(profiles)
	adj := zeroMatrix(n)

	for i := 0; i < n; i++ {
		for j := 0; j < n; j++ {
			if i != j {
				adj[i][j] = 1
			}
		}
	}
	return adj, nil
}

func (t *FullyConnected) Name() string { return "fully_connected" }
