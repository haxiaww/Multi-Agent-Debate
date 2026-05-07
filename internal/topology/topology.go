package topology

import (
	"fmt"

	"github.com/Ripefog/EpiDebate/internal/domain"
)

// Builder creates Topology instances by name.
type Builder struct{}

func NewBuilder() *Builder { return &Builder{} }

func (b *Builder) BuildTopology(name string, profiles []*domain.AgentProfile, args []*domain.Argument) ([][]int, error) {
	switch name {
	case "null":
		return NewNull().Build(profiles, args)
	case "sparse_random":
		return NewSparseRandom().Build(profiles, args)
	case "star":
		return NewStar().Build(profiles, args)
	case "edws":
		return NewEDWS().Build(profiles, args)
	case "fully_connected":
		return NewFullyConnected().Build(profiles, args)
	case "anti_edws":
		return NewAntiEDWS().Build(profiles, args)
	case "cortex_style":
		// CortexDebate-style trust-weighted routing: connect most similar agents
		return NewCortexStyle().Build(profiles, args)
	default:
		return nil, fmt.Errorf("unknown topology: %s", name)
	}
}

// identityMatrix creates an N×N zero matrix.
func zeroMatrix(n int) [][]int {
	m := make([][]int, n)
	for i := range m {
		m[i] = make([]int, n)
	}
	return m
}
