package judge

import (
	"context"
	"encoding/json"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Ripefog/EpiDebate/internal/domain"
)

//go:embed prompt.md
var judgePromptStatic string

// loadJudgePrompt reads the judge prompt from disk (dev) or embedded content (prod).
func loadJudgePrompt() string {
	if os.Getenv("APP_ENV") == "dev" {
		diskPath := filepath.Join("internal", "judge", "prompt.md")
		if data, err := os.ReadFile(diskPath); err == nil {
			return string(data)
		}
	}
	return judgePromptStatic
}

// Synthesizer produces the final debate verdict by selecting qualified arguments
// and synthesizing them via LLM with structured phase-separated context.
type Synthesizer struct {
	llm     domain.LLMClient
	eqm     domain.EQMScorer
	modelID string
}

func NewSynthesizer(llm domain.LLMClient, eqm domain.EQMScorer, modelID string) *Synthesizer {
	return &Synthesizer{
		llm:     llm,
		eqm:     eqm,
		modelID: modelID,
	}
}

// Synthesize produces a structured verdict from the debate session.
// Receives full context: proposals Phase 0, cross-reads Phase 1,
// critiques Phase 2, responses Phase 3, EQM scores.
//
// Proposal Section 4.2 Layer 5: Judge is the only agent allowed to see
// both framework identity and content. No other phase has this visibility.
func (s *Synthesizer) Synthesize(ctx context.Context, session *domain.DebateSession) (*domain.JudgeVerdict, error) {
	// Step 1: Filter arguments that meet EQM threshold
	qualified := s.filterQualified(session.EQMScores, session.Arguments)
	if len(qualified) == 0 {
		qualified = session.Arguments
	}

	// Step 2: Compute EQM average
	var eqmSum float64
	for _, score := range session.EQMScores {
		eqmSum += score.Composite
	}
	eqmAvg := 0.0
	if len(session.EQMScores) > 0 {
		eqmAvg = eqmSum / float64(len(session.EQMScores))
	}

	// Step 3: Build structured phase-separated synthesis prompt
	// Judge receives full identity: AgentID, Alias, FrameworkID, Phase, ArgType, Stance, EQM
	prompt := s.buildStructuredPrompt(session, qualified)

	// Step 4: Call LLM for synthesis
	resp, err := s.llm.Chat(ctx, &domain.ChatRequest{
		Model:       s.modelID,
		Messages:    []domain.ChatMessage{{Role: "user", Content: prompt}},
		Temperature: 0.3,
		MaxTokens:   3000,
	})
	if err != nil {
		return nil, fmt.Errorf("synthesis LLM call: %w", err)
	}

	content := ""
	if len(resp.Choices) > 0 {
		content = resp.Choices[0].Message.Content
	}

	// Step 5: Parse structured response with EQM-based gating
	verdict := s.parseStructuredVerdict(content, session, qualified, eqmAvg)
	return verdict, nil
}

// buildStructuredPrompt creates the judge prompt with full phase-separated context.
// Per proposal Section 4.2 Layer 5: Judge receives full framework identity visibility.
// This is the ONLY component that sees FrameworkID — anonymized phases do not.
func (s *Synthesizer) buildStructuredPrompt(session *domain.DebateSession, qualified []*domain.Argument) string {
	var sb strings.Builder

	// Build lookups: AgentID → AgentProfile, ArgumentID → EQM Score
	agentLookup := make(map[string]*domain.AgentProfile)
	for _, a := range session.Agents {
		agentLookup[a.ID] = a
	}
	eqmLookup := make(map[string]float64) // argID → composite EQM
	for _, score := range session.EQMScores {
		eqmLookup[score.ArgumentID] = score.Composite
	}

	// Load system prompt from prompt.md
	sb.WriteString(loadJudgePrompt())
	sb.WriteString("\n\n")

	sb.WriteString(fmt.Sprintf("TOPIC: %s\n", session.Topic.Question))
	if session.Topic.Domain != "" {
		sb.WriteString(fmt.Sprintf("DOMAIN: %s\n", session.Topic.Domain))
	}
	if session.Topic.GroundTruth != "" {
		sb.WriteString(fmt.Sprintf("GROUND TRUTH: %s\n", session.Topic.GroundTruth))
	}
	sb.WriteString("\n")

	// Phase-separated context with full identity visibility
	proposals := filterByType(qualified, domain.ArgProposal)
	calibrations := filterByType(qualified, domain.ArgCalibration)
	critiques := filterByType(qualified, domain.ArgCritique)
	responses := filterByType(qualified, domain.ArgResponse)

	sb.WriteString(fmt.Sprintf("=== PHASE 0: Independent Proposals (%d) ===\n", len(proposals)))
	for _, arg := range proposals {
		sb.WriteString(formatArgWithIdentity(arg, agentLookup, eqmLookup))
	}
	sb.WriteString("\n")

	if len(calibrations) > 0 {
		sb.WriteString(fmt.Sprintf("=== PHASE 1: Calibrated Proposals (%d) ===\n", len(calibrations)))
		for _, arg := range calibrations {
			sb.WriteString(formatArgWithIdentity(arg, agentLookup, eqmLookup))
		}
		sb.WriteString("\n")
	}

	if len(critiques) > 0 {
		sb.WriteString(fmt.Sprintf("=== PHASE 2: Professor Adversarius Critiques (%d) ===\n", len(critiques)))
		for _, arg := range critiques {
			sb.WriteString(formatArgWithIdentity(arg, agentLookup, eqmLookup))
		}
		sb.WriteString("\n")
	}

	if len(responses) > 0 {
		sb.WriteString(fmt.Sprintf("=== PHASE 3: DEFEND/REVISE/CONCEDE Responses (%d) ===\n", len(responses)))
		for _, arg := range responses {
			sb.WriteString(formatArgWithIdentity(arg, agentLookup, eqmLookup))
		}
		sb.WriteString("\n")
	}

	// EQM scores summary
	sb.WriteString(fmt.Sprintf("=== EQM AVERAGE: %.3f ===\n\n", computeEQMAvg(session)))

	return sb.String()
}

// formatArgWithIdentity formats a single argument with full identity provenance.
// Judge-only: exposes AgentID, Alias, FrameworkID, Phase, ArgType, Stance, EQM.
func formatArgWithIdentity(arg *domain.Argument, agentLookup map[string]*domain.AgentProfile, eqmLookup map[string]float64) string {
	var sb strings.Builder

	// Build identity string: AgentID (Alias, FrameworkID, Phase, ArgType, Stance)
	alias := ""
	fwID := ""
	if agent, ok := agentLookup[arg.AgentID]; ok {
		alias = agent.Alias
		fwID = agent.FrameworkID
	}

	// Format: [STANCE] AgentID (Alias, FrameworkID, Phase, argType, EQM=x.xx)
	label := fmt.Sprintf("[%s] %s", arg.Stance, arg.AgentID)
	if alias != "" || fwID != "" {
		parts := []string{}
		if alias != "" {
			parts = append(parts, alias)
		}
		if fwID != "" {
			parts = append(parts, fwID)
		}
		parts = append(parts, arg.Phase.String())
		parts = append(parts, string(arg.ArgType))
		if eqm, ok := eqmLookup[arg.ID]; ok {
			parts = append(parts, fmt.Sprintf("EQM=%.2f", eqm))
		}
		label += fmt.Sprintf(" (%s)", strings.Join(parts, ", "))
	} else {
		label += fmt.Sprintf(" (%s, %s)", arg.Phase.String(), arg.ArgType)
	}

	sb.WriteString(fmt.Sprintf("%s: %s\n", label, truncate(arg.Content, 400)))

	if len(arg.Evidence) > 0 {
		sb.WriteString(fmt.Sprintf("  Evidence: %s\n", strings.Join(arg.Evidence, "; ")))
	}
	if arg.Justification != "" {
		sb.WriteString(fmt.Sprintf("  Justification: %s\n", truncate(arg.Justification, 200)))
	}
	if len(arg.Weaknesses) > 0 {
		sb.WriteString(fmt.Sprintf("  Weaknesses: %s\n", strings.Join(arg.Weaknesses, "; ")))
	}

	return sb.String()
}

// parseStructuredVerdict parses the LLM response into a structured JudgeVerdict.
// Core Recommendation gating rule (proposal-faithful):
//
//	A Core Recommendation is included ONLY if max(source_EQM) >= 0.7.
//	Judge-reported confidence is kept as informational metadata but is NOT the official gate.
//
// Source argument matching heuristic:
//
//	The LLM may reference sources by agent_id in its evidence strings.
//	We scan evidence strings for agent IDs to link recommendations to source arguments,
//	then look up EQM scores for those arguments.
func (s *Synthesizer) parseStructuredVerdict(raw string, session *domain.DebateSession, qualified []*domain.Argument, eqmAvg float64) *domain.JudgeVerdict {
	cleaned := extractJSON(raw)

	// Build lookups
	agentLookup := make(map[string]*domain.AgentProfile)
	for _, a := range session.Agents {
		agentLookup[a.ID] = a
	}
	eqmLookup := make(map[string]float64)
	for _, score := range session.EQMScores {
		eqmLookup[score.ArgumentID] = score.Composite
	}

	var parsed struct {
		ExecutiveSummary    string  `json:"executive_summary"`
		CoreRecommendations []struct {
			Claim          string   `json:"claim"`
			Confidence     float64  `json:"confidence"`
			Evidence       []string `json:"evidence"`
			SourcePhase    string   `json:"source_phase"`
			SourceAgentIDs []string `json:"source_agent_ids"`
		} `json:"core_recommendations"`
		ConfidenceMap   map[string]float64 `json:"confidence_map"`
		DissentingViews []struct {
			AgentID  string        `json:"agent_id"`
			Stance   domain.Stance `json:"stance"`
			Content  string        `json:"content"`
			Strength float64       `json:"strength"`
		} `json:"dissenting_views"`
		Conclusion string  `json:"conclusion"`
		Answer     string  `json:"answer"`
		Confidence float64 `json:"confidence"`
	}

	if err := json.Unmarshal([]byte(cleaned), &parsed); err != nil {
		// Fallback: extract what we can from raw text
		return s.buildFallbackVerdict(raw, qualified, eqmAvg)
	}

	// Build structured verdict with EQM-based gating
	coreRecs := make([]domain.CoreRecommendation, 0, len(parsed.CoreRecommendations))
	for _, r := range parsed.CoreRecommendations {
		// Resolve source arguments from LLM-reported agent IDs or evidence text matching
		sourceArgIDs, sourceFWIDs, sourceEQMs := resolveSources(r.SourceAgentIDs, r.Evidence, qualified, agentLookup, eqmLookup)

		// EQM-based gating rule: max(source_EQM) >= 0.7
		maxEQM := maxFloat(sourceEQMs)
		eqmGatePassed := maxEQM >= 0.7

		// Include recommendation regardless of gate, but mark pass/fail
		// The gate status is preserved for downstream filtering
		coreRecs = append(coreRecs, domain.CoreRecommendation{
			Claim:       r.Claim,
			Confidence:  r.Confidence, // informational only
			Evidence:    r.Evidence,
			SourcePhase: r.SourcePhase,

			// Provenance
			SourceArgIDs:       sourceArgIDs,
			SourceFrameworkIDs: sourceFWIDs,
			SourceEQMScores:    sourceEQMs,
			EQMGatePassed:      eqmGatePassed,
		})
	}

	dissenting := make([]domain.DissentingView, 0, len(parsed.DissentingViews))
	for _, d := range parsed.DissentingViews {
		dissenting = append(dissenting, domain.DissentingView{
			AgentID:  d.AgentID,
			Stance:   d.Stance,
			Content:  d.Content,
			Strength: d.Strength,
		})
	}

	argIDs := make([]string, len(qualified))
	for i, a := range qualified {
		argIDs[i] = a.ID
	}

	return &domain.JudgeVerdict{
		ExecutiveSummary:    parsed.ExecutiveSummary,
		Summary:             parsed.ExecutiveSummary, // legacy compat
		CoreRecommendations: coreRecs,
		ConfidenceMap:       parsed.ConfidenceMap,
		DissentingViews:     dissenting,
		Conclusion:          parsed.Conclusion,
		Answer:              parsed.Answer,
		Confidence:          parsed.Confidence,
		EQMAverage:          eqmAvg,
		SourceArgs:          argIDs,
	}
}

// resolveSources maps a recommendation to its supporting source arguments.
// Tries explicit SourceAgentIDs first, then scans evidence strings for agent IDs.
func resolveSources(sourceAgentIDs []string, evidence []string, allArgs []*domain.Argument, agentLookup map[string]*domain.AgentProfile, eqmLookup map[string]float64) (argIDs []string, fwIDs []string, eqmScores []float64) {
	// Collect candidate agent IDs
	agentIDs := make(map[string]bool)
	for _, id := range sourceAgentIDs {
		agentIDs[id] = true
	}

	// Scan evidence strings for agent IDs
	for _, ev := range evidence {
		lower := strings.ToLower(ev)
		for _, arg := range allArgs {
			if strings.Contains(lower, strings.ToLower(arg.AgentID)) {
				agentIDs[arg.AgentID] = true
			}
		}
	}

	// If no agent IDs found, link to all qualified args from the source phase
	if len(agentIDs) == 0 && len(allArgs) > 0 {
		for _, arg := range allArgs {
			agentIDs[arg.AgentID] = true
		}
	}

	// Resolve each agent to its latest argument, framework, and EQM
	seen := make(map[string]bool)
	for _, arg := range allArgs {
		if agentIDs[arg.AgentID] && !seen[arg.AgentID] {
			seen[arg.AgentID] = true
			argIDs = append(argIDs, arg.ID)
			if agent, ok := agentLookup[arg.AgentID]; ok {
				fwIDs = append(fwIDs, agent.FrameworkID)
			}
			if eqm, ok := eqmLookup[arg.ID]; ok {
				eqmScores = append(eqmScores, eqm)
			}
		}
	}

	return argIDs, fwIDs, eqmScores
}

// maxFloat returns the maximum value in a float64 slice, or 0.0 if empty.
func maxFloat(vals []float64) float64 {
	if len(vals) == 0 {
		return 0.0
	}
	max := vals[0]
	for _, v := range vals[1:] {
		if v > max {
			max = v
		}
	}
	return max
}

// buildFallbackVerdict creates a verdict from raw text when JSON parsing fails.
func (s *Synthesizer) buildFallbackVerdict(raw string, qualified []*domain.Argument, eqmAvg float64) *domain.JudgeVerdict {
	argIDs := make([]string, len(qualified))
	for i, a := range qualified {
		argIDs[i] = a.ID
	}

	conclusion := extractConclusion(raw)
	return &domain.JudgeVerdict{
		ExecutiveSummary: raw,
		Summary:          raw,
		Conclusion:       conclusion,
		Confidence:       eqmAvg,
		EQMAverage:       eqmAvg,
		SourceArgs:       argIDs,
	}
}

// filterQualified returns only arguments that passed EQM threshold.
func (s *Synthesizer) filterQualified(scores []*domain.EQMScore, args []*domain.Argument) []*domain.Argument {
	qualifiedIDs := make(map[string]bool)
	for _, score := range scores {
		if score.Qualified {
			qualifiedIDs[score.ArgumentID] = true
		}
	}

	var qualified []*domain.Argument
	for _, arg := range args {
		if qualifiedIDs[arg.ID] {
			qualified = append(qualified, arg)
		}
	}
	return qualified
}

// filterByType returns arguments of a specific type.
func filterByType(args []*domain.Argument, argType domain.ArgType) []*domain.Argument {
	var result []*domain.Argument
	for _, arg := range args {
		if arg.ArgType == argType {
			result = append(result, arg)
		}
	}
	return result
}

// extractConclusion extracts the conclusion from the synthesis response.
func extractConclusion(content string) string {
	for _, line := range strings.Split(content, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "CONCLUSION:") {
			return strings.TrimSpace(strings.TrimPrefix(line, "CONCLUSION:"))
		}
	}
	return ""
}

// extractJSON tries to extract JSON from markdown code blocks or raw text.
func extractJSON(s string) string {
	if idx := strings.Index(s, "```json"); idx != -1 {
		start := idx + 7
		if end := strings.Index(s[start:], "```"); end != -1 {
			return strings.TrimSpace(s[start : start+end])
		}
	}
	if idx := strings.Index(s, "```"); idx != -1 {
		start := idx + 3
		if end := strings.Index(s[start:], "```"); end != -1 {
			return strings.TrimSpace(s[start : start+end])
		}
	}
	if start := strings.Index(s, "{"); start != -1 {
		if end := strings.LastIndex(s, "}"); end > start {
			return s[start : end+1]
		}
	}
	return s
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}

func computeEQMAvg(session *domain.DebateSession) float64 {
	if len(session.EQMScores) == 0 {
		return 0.0
	}
	var sum float64
	for _, s := range session.EQMScores {
		sum += s.Composite
	}
	return sum / float64(len(session.EQMScores))
}
