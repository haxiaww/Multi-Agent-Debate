package metrics

import (
	"github.com/Ripefog/EpiDebate/internal/domain"
)

// EDRCalculator computes Effective Debate Rounds — the number of rounds
// before >80% of agents converge to the same answer cluster.
// Per Proposal Section 7.5: EDR high = debate sâu hơn.
type EDRCalculator struct {
	ConvergenceThreshold float64 // Default: 0.8 (80%)
}

func NewEDRCalculator() *EDRCalculator {
	return &EDRCalculator{ConvergenceThreshold: 0.8}
}

// Compute returns the effective debate rounds for a session.
// Iterates through arguments round-by-round, checking convergence.
func (c *EDRCalculator) Compute(session *domain.DebateSession) int {
	if len(session.Agents) == 0 || len(session.Arguments) == 0 {
		return 0
	}

	// Group arguments by phase and round
	maxRound := 0
	for _, arg := range session.Arguments {
		if arg.Round > maxRound {
			maxRound = arg.Round
		}
	}

	totalAgents := len(session.Agents)
	convergenceTarget := int(float64(totalAgents) * c.ConvergenceThreshold)

	// Check convergence after each phase-round
	for round := 1; round <= maxRound; round++ {
		// Collect agent stances at this round
		stanceCounts := make(map[domain.Stance]int)
		for _, arg := range session.Arguments {
			if arg.Round == round {
				stanceCounts[arg.Stance]++
			}
		}

		// Check if any stance has >80% of agents
		for _, count := range stanceCounts {
			if count >= convergenceTarget {
				return round // Convergence achieved at this round
			}
		}
	}

	// No convergence — effective debate lasted all rounds
	return maxRound
}
