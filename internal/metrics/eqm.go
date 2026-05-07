package metrics

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/Ripefog/EpiDebate/internal/domain"
)

// EQMScorer computes Evidence Quality Matrix scores using LLM-as-judge
// for Breadth and ArgumentQuality, and embedding-based computation for
// Resilience and Consistency.
//
// EQM(p) = 0.4×Resilience + 0.3×Breadth + 0.2×ArgumentQuality + 0.1×Consistency
type EQMScorer struct {
	Threshold float64
	llm       domain.LLMClient
	modelID   string
}

func NewEQMScorer(threshold float64, llm domain.LLMClient, modelID string) *EQMScorer {
	return &EQMScorer{
		Threshold: threshold,
		llm:       llm,
		modelID:   modelID,
	}
}

func (s *EQMScorer) Score(ctx context.Context, arg *domain.Argument, allArgs []*domain.Argument) (*domain.EQMScore, error) {
	// Embedding-based metrics (fast, deterministic)
	resilience := s.computeResilience(arg, allArgs)
	consistency := s.computeConsistency(arg, allArgs)

	// LLM-as-judge metrics
	var breadth, quality float64
	if s.llm != nil {
		var err error
		breadth, quality, err = s.llmScoreBreadthQuality(ctx, arg, allArgs)
		if err != nil {
			breadth = s.fallbackBreadth(arg)
			quality = s.fallbackQuality(arg)
		}
	} else {
		// Fallback when no LLM client is available
		breadth = s.fallbackBreadth(arg)
		quality = s.fallbackQuality(arg)
	}

	composite := 0.4*resilience + 0.3*breadth + 0.2*quality + 0.1*consistency

	return &domain.EQMScore{
		ArgumentID:      arg.ID,
		Resilience:      resilience,
		Breadth:         breadth,
		ArgumentQuality: quality,
		Consistency:     consistency,
		Composite:       composite,
		Qualified:       composite >= s.Threshold,
	}, nil
}

func (s *EQMScorer) ScoreBatch(ctx context.Context, args []*domain.Argument) ([]*domain.EQMScore, error) {
	scores := make([]*domain.EQMScore, len(args))
	for i, arg := range args {
		score, err := s.Score(ctx, arg, args)
		if err != nil {
			return nil, err
		}
		scores[i] = score
	}
	return scores, nil
}

// llmScoreBreadthQuality uses LLM-as-judge to evaluate Breadth and ArgumentQuality.
// Single LLM call per argument returning both scores as JSON.
func (s *EQMScorer) llmScoreBreadthQuality(ctx context.Context, arg *domain.Argument, allArgs []*domain.Argument) (breadth, quality float64, err error) {
	// Count opposing arguments for context
	var opposingArgs []string
	for _, other := range allArgs {
		if other.ID != arg.ID && other.Stance != arg.Stance {
			opposingArgs = append(opposingArgs, truncate(other.Content, 200))
		}
	}

	opposingCtx := "(none)"
	if len(opposingArgs) > 0 {
		opposingCtx = fmt.Sprintf("%d opposing arguments exist", len(opposingArgs))
	}

	evidenceStr := "(none)"
	if len(arg.Evidence) > 0 {
		evidenceStr = strings.Join(arg.Evidence, "; ")
	}

	prompt := fmt.Sprintf(`You are an expert debate evaluator. Score the following argument on two dimensions.

ARGUMENT:
%s

STANCE: %s
EVIDENCE PROVIDED: %s
CONTEXT: %s

Score each dimension from 0.0 to 1.0:

1. BREADTH (0.0-1.0): How many distinct evidence dimensions, perspectives, or knowledge domains does this argument cover? A narrow argument focused on one point scores low (0.1-0.3). An argument drawing from multiple domains or evidence types scores high (0.7-1.0).

2. QUALITY (0.0-1.0): How strong is the logical coherence, evidence quality, and argument structure? Weak arguments with unsupported claims score low (0.1-0.3). Well-structured arguments with clear reasoning and evidence score high (0.7-1.0).

Respond ONLY with valid JSON:
{"breadth": 0.0, "quality": 0.0}`, truncate(arg.Content, 1000), arg.Stance, truncate(evidenceStr, 500), opposingCtx)

	resp, err := s.llm.Chat(ctx, &domain.ChatRequest{
		Model:       s.modelID,
		Messages:    []domain.ChatMessage{{Role: "user", Content: prompt}},
		Temperature: 0.1,
		MaxTokens:   256,
	})
	if err != nil {
		return 0, 0, fmt.Errorf("eqm llm call: %w", err)
	}

	if len(resp.Choices) == 0 {
		return 0.5, 0.5, nil
	}

	return parseEQMLLMResponse(resp.Choices[0].Message.Content)
}

// parseEQMLLMResponse extracts breadth and quality scores from LLM JSON response.
func parseEQMLLMResponse(raw string) (breadth, quality float64, err error) {
	// Extract JSON from potential markdown code blocks
	cleaned := extractJSON(raw)

	var result struct {
		Breadth float64 `json:"breadth"`
		Quality float64 `json:"quality"`
	}

	if err := json.Unmarshal([]byte(cleaned), &result); err != nil {
		return 0.5, 0.5, fmt.Errorf("parse eqm response: %w", err)
	}

	// Clamp to [0, 1]
	breadth = math.Max(0.0, math.Min(1.0, result.Breadth))
	quality = math.Max(0.0, math.Min(1.0, result.Quality))

	return breadth, quality, nil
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

// computeResilience measures how well an agent's argument survives or improves
// after Professor Adversarius critique (Phase 2).
//
// Proposal-faithful definition:
// Resilience = how well the post-critique argument (Phase 3 response) maintains
// or strengthens the agent's position compared to their pre-critique state
// (Phase 0/1 proposal), while addressing critique weaknesses.
//
// Computation:
// 1. Find the pre-critique argument (Phase 0 or 1) for this agent
// 2. Find the critique targeting this agent (Phase 2)
// 3. This arg must be the Phase 3 response
// 4. Measure:
//    a. Coherence: semantic similarity between pre-critique and post-critique
//       (high = position maintained, not just flipped)
//    b. Evidence backing: whether the response still provides evidence
//    c. Stance consistency: whether the agent maintained their stance direction
//
// For Phase 0/1 arguments (no critique yet), falls back to evidence-backed coherence.
func (s *EQMScorer) computeResilience(arg *domain.Argument, allArgs []*domain.Argument) float64 {
	if len(arg.Embedding) == 0 || len(allArgs) == 0 {
		return 0.5
	}

	// Phase 3 (EDWS) response: use critique-aware resilience
	if arg.Phase == domain.PhaseEDWS && arg.ArgType == domain.ArgResponse {
		return s.computeCritiqueResilience(arg, allArgs)
	}

	// Phase 0/1 arguments: no critique yet, use evidence-backed self-coherence
	return s.computePreCritiqueResilience(arg, allArgs)
}

// computeCritiqueResilience measures resilience specifically for Phase 3 responses.
// This is the proposal-faithful resilience: how well the argument survived critique.
func (s *EQMScorer) computeCritiqueResilience(arg *domain.Argument, allArgs []*domain.Argument) float64 {
	// Find pre-critique argument from same agent (Phase 0 or 1)
	var preCritique *domain.Argument
	for _, a := range allArgs {
		if a.AgentID == arg.AgentID &&
			(a.Phase == domain.PhaseNull || a.Phase == domain.PhaseSparseRandom) &&
			(a.ArgType == domain.ArgProposal || a.ArgType == domain.ArgCalibration) &&
			len(a.Embedding) > 0 {
			// Take the latest pre-critique argument
			if preCritique == nil || a.Phase > preCritique.Phase {
				preCritique = a
			}
		}
	}

	if preCritique == nil {
		return 0.5 // no baseline to compare against
	}

	// 1. Coherence: how similar is post-critique to pre-critique embedding
	// High coherence = agent maintained their position (not a random flip)
	coherence := 1.0 - cosineDistance(arg.Embedding, preCritique.Embedding)

	// 2. Evidence backing: post-critique response should still have evidence
	evidenceScore := 0.0
	if len(arg.Evidence) > 0 {
		evidenceScore = math.Min(1.0, float64(len(arg.Evidence))/3.0)
	}

	// 3. Stance consistency: did agent maintain stance direction?
	// DEFEND agents should maintain stance, REVISE may shift, CONCEDE is expected to shift
	stanceScore := 0.5
	if arg.Stance == preCritique.Stance {
		stanceScore = 1.0 // maintained position
	} else if arg.Stance == domain.StanceNeut {
		stanceScore = 0.6 // moved to neutral (moderate response to critique)
	}
	// Stance flip is not necessarily bad resilience — it could be genuine revision.
	// Low coherence + flip = likely sycophancy, not resilience.

	// 4. Substantiveness: response length relative to original
	substRatio := float64(len(arg.Content)) / math.Max(1.0, float64(len(preCritique.Content)))
	substScore := math.Min(1.0, substRatio) // 1.0 if response is as long or longer

	// Weighted composite: coherence is most important (position maintained under pressure)
	// then evidence, then stance, then substantiveness
	resilience := 0.4*coherence + 0.25*evidenceScore + 0.2*stanceScore + 0.15*substScore

	return math.Min(1.0, math.Max(0.0, resilience))
}

// computePreCritiqueResilience measures baseline resilience for Phase 0/1 arguments.
// Before critique, resilience = how evidence-backed and self-consistent the argument is.
func (s *EQMScorer) computePreCritiqueResilience(arg *domain.Argument, allArgs []*domain.Argument) float64 {
	// Evidence backing
	evidenceScore := 0.0
	if len(arg.Evidence) > 0 {
		evidenceScore = math.Min(1.0, float64(len(arg.Evidence))/3.0)
	}

	// Self-consistency: how consistent with same-agent previous arguments
	consistency := 1.0
	var sameAgentArgs []*domain.Argument
	for _, a := range allArgs {
		if a.AgentID == arg.AgentID && a.ID != arg.ID && len(a.Embedding) > 0 {
			sameAgentArgs = append(sameAgentArgs, a)
		}
	}
	if len(sameAgentArgs) > 0 {
		var sim float64
		for _, prev := range sameAgentArgs {
			sim += 1.0 - cosineDistance(arg.Embedding, prev.Embedding)
		}
		consistency = sim / float64(len(sameAgentArgs))
	}

	return 0.6*evidenceScore + 0.4*consistency
}

// computeConsistency: How consistent this agent's argument is with their previous ones.
func (s *EQMScorer) computeConsistency(arg *domain.Argument, allArgs []*domain.Argument) float64 {
	if len(arg.Embedding) == 0 {
		return 0.5
	}

	var sameAgentArgs []*domain.Argument
	for _, other := range allArgs {
		if other.AgentID == arg.AgentID && other.ID != arg.ID && len(other.Embedding) > 0 {
			sameAgentArgs = append(sameAgentArgs, other)
		}
	}

	if len(sameAgentArgs) == 0 {
		return 1.0 // first argument is trivially consistent
	}

	var similarity float64
	for _, prev := range sameAgentArgs {
		similarity += 1.0 - cosineDistance(arg.Embedding, prev.Embedding)
	}
	avgSim := similarity / float64(len(sameAgentArgs))
	return math.Min(1.0, math.Max(0.0, avgSim))
}

// fallbackBreadth: Rule-based fallback when LLM is unavailable.
func (s *EQMScorer) fallbackBreadth(arg *domain.Argument) float64 {
	if len(arg.Evidence) == 0 {
		return 0.0
	}
	return math.Min(1.0, float64(len(arg.Evidence))/5.0)
}

// fallbackQuality: Rule-based fallback when LLM is unavailable.
func (s *EQMScorer) fallbackQuality(arg *domain.Argument) float64 {
	if len(arg.Content) == 0 {
		return 0.0
	}
	return math.Min(1.0, float64(len(arg.Content))/500.0)
}

func cosineDistance(a, b []float64) float64 {
	if len(a) == 0 || len(b) == 0 || len(a) != len(b) {
		return 1.0
	}
	var dot, normA, normB float64
	for i := range a {
		dot += a[i] * b[i]
		normA += a[i] * a[i]
		normB += b[i] * b[i]
	}
	if normA == 0 || normB == 0 {
		return 1.0
	}
	return 1.0 - dot/(math.Sqrt(normA)*math.Sqrt(normB))
}

// truncate shortens a string to maxLen characters with ellipsis.
func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
