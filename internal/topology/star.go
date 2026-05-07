package topology

import (
	"fmt"
	"math/rand"

	"github.com/Ripefog/EpiDebate/internal/domain"
)

// Star creates a star topology with anonymous agent aliases.
// A central hub agent collects and redistributes arguments.
// Peripheral agents only see arguments from the hub.
// Anonymity strips agent identity — each agent sees content only.
type Star struct {
	EnableAnon bool
}

func NewStar() *Star { return &Star{EnableAnon: true} }

func (t *Star) Build(profiles []*domain.AgentProfile, args []*domain.Argument) ([][]int, error) {
	n := len(profiles)
	if n < 2 {
		return zeroMatrix(n), nil
	}

	adj := zeroMatrix(n)

	// Pick a random hub agent
	hub := rand.Intn(n)

	for i := 0; i < n; i++ {
		if i == hub {
			continue
		}
		// Hub can see all agents
		adj[hub][i] = 1
		// All agents can see the hub
		adj[i][hub] = 1
	}

	// Assign anonymous aliases if enabled
	if t.EnableAnon {
		assignAnonymousAliases(profiles)
	}

	return adj, nil
}

func (t *Star) Name() string { return "star" }

// assignAnonymousAliases gives each agent a neutral alias like "Agent_A", "Agent_B", etc.
func assignAnonymousAliases(profiles []*domain.AgentProfile) {
	for i, p := range profiles {
		p.Alias = fmt.Sprintf("Agent_%c", 'A'+i)
	}
}
