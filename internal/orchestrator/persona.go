package orchestrator

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Ripefog/EpiDebate/internal/domain"
)

// buildPersonaPhase3Prompt builds a Phase 3 prompt for random-persona agents (T12).
// Includes DEFEND/REVISE/CONCEDE constraints but without framework-specific epistemic constraints.
func (e *Engine) buildPersonaPhase3Prompt(topic domain.DebateTopic, agent *domain.AgentProfile, proposal *domain.Argument, critique *domain.Argument, peers []*domain.Argument) string {
	persona := "You are a general-purpose debater."
	if agent.Metadata != nil {
		if p, ok := agent.Metadata["persona"]; ok && p != "" {
			persona = p
		}
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("[SYSTEM] %s\n\n", persona))
	sb.WriteString(fmt.Sprintf("TOPIC: %s\n", topic.Question))
	sb.WriteString(fmt.Sprintf("YOUR ASSIGNED CONSTRAINT: %s\n\n", agent.HardConstraint))

	if proposal != nil {
		sb.WriteString("YOUR PROPOSAL:\n")
		sb.WriteString(fmt.Sprintf("%s\n\n", proposal.Content))
	}

	if critique != nil {
		sb.WriteString("YOUR CRITIQUE FROM PROFESSOR ADVERSARIUS:\n")
		sb.WriteString(fmt.Sprintf("%s\n", critique.Content))
		if len(critique.Weaknesses) > 0 {
			sb.WriteString(fmt.Sprintf("Weaknesses identified: %s\n", strings.Join(critique.Weaknesses, "; ")))
		}
		sb.WriteString("\n")
	}

	if len(peers) > 0 {
		sb.WriteString(fmt.Sprintf("PEER INSIGHTS (%d most diverse peers):\n", len(peers)))
		for i, p := range peers {
			sb.WriteString(fmt.Sprintf("Peer_%d [%s]: %s\n", i+1, p.Stance, truncate(p.Content, 300)))
		}
		sb.WriteString("\n")
	}

	sb.WriteString("VALIDATION RULES:\n")
	switch agent.HardConstraint {
	case domain.Defend:
		sb.WriteString("- You chose DEFEND: support your original position with stronger evidence.\n")
	case domain.Revise:
		sb.WriteString("- You chose REVISE: cite specific critique points or peer insights that justify the revision.\n")
	case domain.Concede:
		sb.WriteString("- You chose CONCEDE: explain exactly which points you concede and why.\n")
	default:
		sb.WriteString("- Respond to the critique with your reasoning.\n")
	}
	sb.WriteString("- FORBIDDEN: 'both are valid', 'each has merit', or similar equivocal statements.\n\n")

	sb.WriteString("Respond with your argument in JSON format:\n")
	sb.WriteString(`{"content": "...", "stance": "PRO|CON|NEUTRAL", "evidence": ["..."], "confidence": 0.0-1.0}` + "\n")

	return sb.String()
}

// parsePersonaResponse parses a JSON response from a random-persona agent.
func parsePersonaResponse(raw string) (*domain.FrameworkResponse, error) {
	cleaned := extractJSON(raw)
	var result struct {
		Content    string   `json:"content"`
		Stance     string   `json:"stance"`
		Evidence   []string `json:"evidence"`
		Confidence float64  `json:"confidence"`
	}
	if err := json.Unmarshal([]byte(cleaned), &result); err != nil {
		return &domain.FrameworkResponse{Content: raw, Stance: domain.StanceNeut}, err
	}
	return &domain.FrameworkResponse{
		Content:  result.Content,
		Stance:   domain.Stance(result.Stance),
		Evidence: result.Evidence,
	}, nil
}
