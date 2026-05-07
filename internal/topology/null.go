package topology

import (
	"github.com/Ripefog/EpiDebate/internal/domain"
)

// Null topology — no communication, each agent reasons independently.
// Adjacency matrix is all zeros (agents cannot see each other).
type Null struct{}

func NewNull() *Null { return &Null{} }

func (t *Null) Build(profiles []*domain.AgentProfile, args []*domain.Argument) ([][]int, error) {
	return zeroMatrix(len(profiles)), nil
}

func (t *Null) Name() string { return "null" }
