package orchestrator

import "github.com/Ripefog/EpiDebate/internal/domain"

// PhasePipeline manages phase transitions and hard constraint enforcement.
type PhasePipeline struct {
	Phases []domain.PhaseConfig
}

func NewPhasePipeline(phases []domain.PhaseConfig) *PhasePipeline {
	return &PhasePipeline{Phases: phases}
}

// AssignHardConstraints assigns DEFEND/REVISE/CONCEDE to agents for Phase 3 (Star+Anon).
// Distribution: 60% DEFEND, 25% REVISE, 15% CONCEDE.
func (p *PhasePipeline) AssignHardConstraints(agents []*domain.AgentProfile) {
	total := len(agents)
	defendEnd := int(float64(total) * 0.6)
	reviseEnd := defendEnd + int(float64(total)*0.25)

	for i, agent := range agents {
		switch {
		case i < defendEnd:
			agent.HardConstraint = domain.Defend
		case i < reviseEnd:
			agent.HardConstraint = domain.Revise
		default:
			agent.HardConstraint = domain.Concede
		}
		agent.ConstraintLocked = true
	}
}

// ClearHardConstraints removes constraints after Phase 3.
func (p *PhasePipeline) ClearHardConstraints(agents []*domain.AgentProfile) {
	for _, agent := range agents {
		agent.HardConstraint = ""
		agent.ConstraintLocked = false
	}
}
