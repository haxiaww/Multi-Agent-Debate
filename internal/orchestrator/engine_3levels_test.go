package orchestrator

import (
	"context"
	"fmt"
	"hash/fnv"
	"log/slog"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	configpkg "github.com/Ripefog/EpiDebate/internal/config"
	"github.com/Ripefog/EpiDebate/internal/domain"
	"github.com/Ripefog/EpiDebate/internal/framework"
	"github.com/Ripefog/EpiDebate/internal/judge"
	"github.com/Ripefog/EpiDebate/internal/metrics"
	"github.com/Ripefog/EpiDebate/internal/topology"
)

// ============================================================
// 3-Level Complexity Benchmark Test
// EASY (level 3-4) / MEDIUM (level 5-7) / HARD (level 8-10)
// Uses mock LLM + mock embeddings — runs locally without API
// ============================================================

// mockLLM3Levels returns phase-appropriate responses with complexity-aware content.
type mockLLM3Levels struct {
	callCount int
	currentQ  string // track which question we're answering
	complexity string // "easy", "medium", "hard"
}

func (m *mockLLM3Levels) Chat(_ context.Context, req *domain.ChatRequest) (*domain.ChatResponse, error) {
	m.callCount++
	var fullPrompt string
	for _, msg := range req.Messages {
		fullPrompt += msg.Content + " "
	}

	var response string

	switch {
	case strings.Contains(fullPrompt, "Rate the complexity"):
		// Return different complexity based on question content
		switch {
		case strings.Contains(fullPrompt, "M-theory") || strings.Contains(fullPrompt, "Swampland"):
			response = `{"complexity": 9, "reasoning": "Requires deep expertise in string theory, differential geometry, and cosmological constant problem"}`
		case strings.Contains(fullPrompt, "language model") || strings.Contains(fullPrompt, "formal proof"):
			response = `{"complexity": 6, "reasoning": "Multi-domain question requiring formal verification, AI capabilities, and regulatory knowledge"}`
		default:
			response = `{"complexity": 3, "reasoning": "Common policy debate with well-known arguments"}`
		}

	case strings.Contains(fullPrompt, "You are the Judge Synthesizer"):
		if strings.Contains(fullPrompt, "M-theory") || strings.Contains(fullPrompt, "Swampland") {
			response = `{"executive_summary": "The debate on M-theory moduli stabilization reveals deep tensions between the string landscape paradigm and the Swampland Conjectures. PRO-landscape arguments emphasize KKLT-type constructions with flux compactifications yielding metastable de Sitter vacua, while Swampland proponents argue that the de Sitter Conjecture excludes such vacua from the consistent quantum gravity landscape. The AdS/CFT correspondence provides additional constraints. Across all phases, agents refined their positions significantly in response to critiques, with Bayesian analysis shifting priors based on topological constraints.", "core_recommendations": [{"claim": "Flux stabilization in G2 compactifications generates a landscape of metastable vacua, but Swampland constraints limit the allowed effective field theories", "confidence": 0.82, "evidence": ["KKLT construction with flux superpotential", "G2 holonomy moduli counting", "Swampland de Sitter Conjecture bounds"], "source_phase": "Phase 3"}, {"claim": "Anthropic selection in the landscape can be partially circumvented by applying the Distance Conjecture and the Emergent String Conjecture", "confidence": 0.75, "evidence": ["Ooguri-Vafa Distance Conjecture", "Tower of light states at large field distances", "Emergent String Conjecture constraints"], "source_phase": "Phase 2"}, {"claim": "The Weak Gravity Conjecture provides the most testable constraint on whether de Sitter vacua are in the landscape or swampland", "confidence": 0.70, "evidence": ["WGC tower bounds", "Black hole extremality relations", "Lattice WGC constraints"], "source_phase": "Phase 0"}], "confidence_map": {"landscape_existence": 0.82, "swampland_circumvention": 0.75, "wgc_testability": 0.70}, "dissenting_views": [{"agent_id": "agent_1", "stance": "CON", "content": "Bayesian analysis of the Swampland program suggests P(landscape)=0.4 given current theoretical constraints.", "strength": 0.80}], "conclusion": "The string landscape likely exists for G2 compactifications with flux stabilization, but the Swampland Conjectures provide meaningful constraints that partially circumvent purely anthropic arguments. The Weak Gravity Conjecture remains the most promising avenue for resolving this tension.", "confidence": 0.76}`
		} else if strings.Contains(fullPrompt, "language model") || strings.Contains(fullPrompt, "formal proof") {
			response = `{"executive_summary": "The debate on requiring formal proofs for LLM-generated safety-critical code reveals a nuanced landscape. PRO arguments emphasize the catastrophic potential of unverified code in medical devices and autonomous vehicles, while CON arguments highlight the current infeasibility of formal verification for neural network outputs. The Theory of Constraints identifies proof generation as the binding bottleneck. Across all phases, agents identified a phased implementation approach as the most viable path forward.", "core_recommendations": [{"claim": "Formal proof requirements should be phased in starting with the highest-risk components, not applied universally", "confidence": 0.85, "evidence": ["DO-178C aviation standard tiered approach", "Medical device ISO 62304 risk classification", "Autonomous vehicle UL 4600 framework"], "source_phase": "Phase 3"}, {"claim": "Contract-based verification is more tractable than full program correctness proofs for LLM-generated code", "confidence": 0.78, "evidence": ["Design-by-contract scalability", "SMT solver advances in contract checking", "Property-based testing integration"], "source_phase": "Phase 2"}, {"claim": "A certification framework combining static analysis, bounded model checking, and runtime monitoring provides pragmatic assurance", "confidence": 0.72, "evidence": ["Static analysis coverage metrics", "CBMC bounded model checking results", "Runtime verification monitors"], "source_phase": "Phase 0"}], "confidence_map": {"phased_implementation": 0.85, "contract_based_approach": 0.78, "hybrid_certification": 0.72}, "dissenting_views": [{"agent_id": "agent_1", "stance": "CON", "content": "Bayesian analysis suggests P(feasibility in 5 years)=0.3 given current formal methods limitations.", "strength": 0.70}], "conclusion": "LLM-generated safety-critical code should be required to provide formal guarantees, but implemented through a phased approach starting with contract-based verification for the highest-risk components, rather than demanding full program correctness proofs immediately.", "confidence": 0.79}`
		} else {
			response = `{"executive_summary": "The debate on nuclear energy expansion as a climate solution reveals a complex landscape spanning economics, safety, waste management, and climate urgency. PRO arguments emphasize baseload power stability and France's success, while CON arguments highlight cost overruns and waste storage challenges. The Theory of Constraints perspective identifies regulatory bottlenecks as the primary barrier. Across all phases, agents refined their positions significantly in response to critiques.", "core_recommendations": [{"claim": "Nuclear energy should be part of a diversified climate strategy, not the sole solution", "confidence": 0.85, "evidence": ["Baseload power stability data", "France 70 percent nuclear success"], "source_phase": "Phase 3"}, {"claim": "Regulatory reform is the primary bottleneck, not waste management technology", "confidence": 0.78, "evidence": ["10-15 year approval timelines"], "source_phase": "Phase 2"}, {"claim": "Modern Gen IV reactor designs address most safety concerns raised by opponents", "confidence": 0.72, "evidence": ["Passive safety systems", "Reduced meltdown risk in Gen IV designs"], "source_phase": "Phase 0"}], "confidence_map": {"nuclear_as_partial_solution": 0.85, "regulatory_as_primary_constraint": 0.78, "gen4_safety_improvements": 0.72}, "dissenting_views": [{"agent_id": "agent_1", "stance": "CON", "content": "Bayesian analysis suggests P(success)=0.35, cost overruns consistently exceed projections.", "strength": 0.75}], "conclusion": "Nuclear energy should be expanded as one component of a diversified climate strategy, but only after regulatory reform to reduce the implementation timeline.", "confidence": 0.78}`
		}

	case strings.Contains(fullPrompt, "calibrating your proposal"):
		if strings.Contains(fullPrompt, "PRO") {
			response = `<reasoning>Reading peer proposals, I see valid counter-arguments that should be addressed.</reasoning>
{"changed": true, "content": "After reviewing peer arguments, I maintain my position but acknowledge the need for stronger evidence and safety protocols.", "stance": "PRO", "evidence": ["Peer insight integration", "Strengthened argumentation"], "justification": "Peer arguments highlighted gaps in my original reasoning"}`
		} else if strings.Contains(fullPrompt, "CON") {
			response = `<reasoning>The peer PRO argument has some merit but doesn't fully address counter-concerns.</reasoning>
{"changed": false}`
		} else {
			response = `<reasoning>Both sides raise valid points. Let me refine my neutral position.</reasoning>
{"changed": true, "content": "Considering the diverse perspectives, my position shifts toward acknowledging both strengths and weaknesses more explicitly.", "stance": "NEUTRAL", "evidence": ["Updated assessment"], "justification": "Peer arguments prompted deeper analysis"}`
		}

	case strings.Contains(fullPrompt, "Professor Adversarius"):
		response = `<reasoning>Critiquing this proposal requires identifying specific logical and evidential weaknesses.</reasoning>
{"content": "The proposal presents a structured argument but has weaknesses. First, it relies on assumptions that may not hold under all conditions. Second, the evidence cited is selective and does not address counter-examples that challenge the central claim.", "weaknesses": ["Selective evidence presentation ignores contradictory data points", "Core assumption depends on conditions not explicitly validated"], "suggestions": ["Address counter-examples directly", "Validate assumptions with broader data", "Provide uncertainty ranges for claims"]}`

	case strings.Contains(fullPrompt, "Score the following argument"):
		response = `{"breadth": 0.7, "quality": 0.8}`

	default:
		// Framework prompt — generate response based on stance
		stance := "NEUTRAL"
		if strings.Contains(fullPrompt, "YOUR STANCE: PRO") {
			stance = "PRO"
		} else if strings.Contains(fullPrompt, "YOUR STANCE: CON") {
			stance = "CON"
		}

		constraint := ""
		if strings.Contains(fullPrompt, "DEFEND") {
			constraint = "DEFEND"
			stance = "PRO"
		} else if strings.Contains(fullPrompt, "REVISE") {
			constraint = "REVISE"
		} else if strings.Contains(fullPrompt, "CONCEDE") {
			constraint = "CONCEDE"
		}

		if constraint == "DEFEND" {
			response = fmt.Sprintf(`<reasoning>Defending my position against the critique requires stronger evidence.</reasoning>
{"content": "I maintain my position. Addressing the critique: the evidence is robust when considered in full context. The counter-examples cited are edge cases that don't undermine the central argument. Additional data supports the core claim.", "stance": "PRO", "evidence": ["Comprehensive data analysis", "Edge case resolution", "Strengthened argumentation"], "confidence": 0.82}`)
		} else if constraint == "REVISE" {
			response = fmt.Sprintf(`<reasoning>The critique raises valid points that warrant revision.</reasoning>
{"content": "Revising my analysis based on the critique: the assumptions need qualification, and the evidence should be broadened. A more nuanced framing strengthens rather than weakens the argument.", "stance": "NEUTRAL", "evidence": ["Revised assumptions", "Broader evidence base", "Nuanced framing"], "confidence": 0.70}`)
		} else if constraint == "CONCEDE" {
			response = fmt.Sprintf(`<reasoning>The critique correctly identifies a fundamental flaw in my original argument.</reasoning>
{"content": "I concede that the critique identifies a valid weakness. The original argument's core assumption does not hold under the conditions identified. However, I note that this concession is specific to the critique's scope and does not invalidate the broader position.", "stance": "NEUTRAL", "evidence": ["Conceded point acknowledgment", "Remaining valid claims", "Scope limitation"], "confidence": 0.65}`)
		} else if stance == "PRO" {
			response = `<reasoning>From a Critical Thinking perspective, I must identify assumptions and test them rigorously.</reasoning>
{"content": "Applying critical analysis to this question: The core claim is supported by multiple lines of evidence. However, we must test the hidden assumptions and consider alternative explanations. The strongest evidence comes from empirical data that consistently supports the position across multiple contexts.", "stance": "PRO", "evidence": ["Empirical data consistency", "Cross-context validation", "Assumption testing"], "confidence": 0.85}`
		} else if stance == "CON" {
			response = `<reasoning>Using Bayesian analysis, I must assign specific probabilities and test the evidence rigorously.</reasoning>
{"content": "Applying Bayesian analysis: The prior probability is moderate. After updating with available evidence, the posterior probability does not strongly support the proposition. Historical data shows consistent patterns of overestimation in similar cases, and the evidence quality is mixed.", "stance": "CON", "evidence": ["Prior probability analysis", "Historical overestimation data", "Evidence quality assessment"], "confidence": 0.75}`
		} else {
			response = `<reasoning>Using Theory of Constraints, I must identify the binding constraint before proposing solutions.</reasoning>
{"content": "Applying constraint analysis: The primary bottleneck is not the most obvious factor but rather an underlying structural constraint. Addressing this constraint first would unlock the most value. The evidence suggests that previous approaches have focused on non-binding constraints, leading to suboptimal outcomes.", "stance": "NEUTRAL", "evidence": ["Constraint mapping analysis", "Bottleneck identification", "Previous approach critique"], "confidence": 0.70}`
		}
	}

	return &domain.ChatResponse{
		ID: fmt.Sprintf("mock3l-%d", m.callCount),
		Choices: []domain.ChatChoice{
			{Message: domain.ChatMessage{Role: "assistant", Content: response}, Index: 0},
		},
		Usage: domain.ChatUsage{PromptTokens: 100, CompletionTokens: 200, TotalTokens: 300},
	}, nil
}

// mockEmbed3Levels generates deterministic embeddings.
type mockEmbed3Levels struct{}

func (m *mockEmbed3Levels) Embed(_ context.Context, texts []string) ([][]float64, error) {
	result := make([][]float64, len(texts))
	for i, text := range texts {
		result[i] = hashToEmbedding(text)
	}
	return result, nil
}

func (m *mockEmbed3Levels) EmbedSingle(_ context.Context, text string) ([]float64, error) {
	return hashToEmbedding(text), nil
}

func hashToEmbedding(text string) []float64 {
	dim := 768
	vec := make([]float64, dim)
	h1 := fnv.New64a()
	h1.Write([]byte(text))
	seed1 := h1.Sum64()
	h2 := fnv.New32a()
	h2.Write([]byte(text))
	seed2 := uint64(h2.Sum32())
	for i := 0; i < dim; i++ {
		val := float64((seed1+uint64(i)*seed2)%10000) / 10000.0
		vec[i] = val + 0.1*math.Sin(float64(i)*0.1+float64(seed1%100)*0.01)
	}
	var norm float64
	for _, v := range vec {
		norm += v * v
	}
	norm = math.Sqrt(norm)
	if norm > 0 {
		for i := range vec {
			vec[i] /= norm
		}
	}
	return vec
}

// ============================================================
// Test: 3 Complexity Levels
// ============================================================

func TestRunDebate_3ComplexityLevels(t *testing.T) {
	ctx := context.Background()
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))

	// 3 topics: EASY / MEDIUM / HARD
	topics := []struct {
		name        string
		topic       domain.DebateTopic
		complexity  string
		description string
	}{
		{
			name: "EASY (Complexity 3)",
			topic: domain.DebateTopic{
				ID:          "easy-001",
				Question:    "Should nuclear energy be expanded as a primary solution to climate change?",
				Domain:      "energy_policy",
				GroundTruth: "Yes, with safety oversight",
				Tags:        []string{"energy", "climate", "policy"},
			},
			complexity:  "3 (Low)",
			description: "Common policy debate. Low domain expertise required. Well-known arguments.",
		},
		{
			name: "MEDIUM (Complexity 6)",
			topic: domain.DebateTopic{
				ID:          "med-001",
				Question:    "Should large language models be required to provide formal proofs of correctness when generating safety-critical code, such as medical device firmware or autonomous vehicle control logic?",
				Domain:      "AI_safety",
				GroundTruth: "Yes, with phased implementation",
				Tags:        []string{"AI", "safety", "verification", "formal_methods"},
			},
			complexity:  "6 (Medium)",
			description: "Multi-domain: formal verification, AI capabilities, regulatory frameworks.",
		},
		{
			name: "HARD (Complexity 9)",
			topic: domain.DebateTopic{
				ID:          "hard-001",
				Question:    "In the context of M-theory compactifications on G2 holonomy manifolds, does the stabilization of moduli via flux-generated superpotentials necessarily imply the existence of a landscape of metastable de Sitter vacua, or can anthropic arguments be circumvented through the application of the Swampland Conjectures to constrain the effective field theory?",
				Domain:      "theoretical_physics",
				GroundTruth: "Landscape likely but Swampland constraints provide partial circumvention",
				Tags:        []string{"physics", "string_theory", "cosmology", "M-theory", "swampland"},
			},
			complexity:  "9 (High)",
			description: "Cutting-edge theoretical physics. Deep specialization. Highly ambiguous.",
		},
	}

	// Shared config: phase_specific = complexity scoring enabled
	config := &domain.ExperimentConfig{
		ID:           "T1",
		Name:         "3-Level Complexity Benchmark",
		Description:  "Testing complexity-gated agent count: 5/10/17",
		NumAgents:    6, // base default; overridden by complexity scorer
		MaxRounds:    2,
		TopologyType: "phase_specific",
		EQMThreshold: 0.3,
		BeliefAlpha:  0.1,
		KLLimit:      2.0,
		ModelID:      "test-model",
		// All 17 frameworks available — complexity scorer will select subset
		Frameworks: []string{
			"F01", "F02", "F03", "F04", "F05", "F06", "F07", "F08",
			"F09", "F10", "F11", "F12",
			"F13", "F14", "F15", "F16", "F17",
		},
		Phases: []domain.PhaseConfig{
			{Phase: domain.PhaseNull, Rounds: 1, TopologyType: "null"},
			{Phase: domain.PhaseSparseRandom, Rounds: 1, TopologyType: "sparse_random", EnableAnon: true},
			{Phase: domain.PhaseStarAnon, Rounds: 1, TopologyType: "star", EnableAnon: true, HardConstraint: true},
			{Phase: domain.PhaseEDWS, Rounds: 2, TopologyType: "edws", HardConstraint: true},
			{Phase: domain.PhaseJudge, Rounds: 1, TopologyType: "null"},
		},
		Datasets: []string{"benchmark_3levels"},
	}

	for _, tc := range topics {
		t.Run(tc.name, func(t *testing.T) {
			fmt.Printf("\n\n%s\n", strings.Repeat("=", 80))
			fmt.Printf("=== %s ===\n", tc.name)
			fmt.Printf("=== Complexity: %s ===\n", tc.complexity)
			fmt.Printf("%s\n", strings.Repeat("=", 80))
			fmt.Printf("\nTOPIC: %s\n", tc.topic.Question)
			fmt.Printf("DOMAIN: %s\n", tc.topic.Domain)
			fmt.Printf("GROUND TRUTH: %s\n", tc.topic.GroundTruth)
			fmt.Printf("DESCRIPTION: %s\n\n", tc.description)

			// Fresh mock per topic
			mockLLM := &mockLLM3Levels{}
			mockEmbed := &mockEmbed3Levels{}

			topoBuilder := topology.NewBuilder()
			registry := framework.NewRegistry()
			framework.RegisterAll(registry)

			eqmScorer := metrics.NewEQMScorer(config.EQMThreshold, mockLLM, config.ModelID)
			radCalc, err := metrics.NewRADCalculator(configpkg.RADConfig{Mode: "pilot", EmbeddingModel: "test", EmbeddingDim: 1536, ReducedDim: 10}, slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelWarn})))
			if err != nil {
				t.Fatalf("RAD config error: %v", err)
			}
			sycoDet := metrics.NewSycophancyDetector(0.5)
			judgeSynth := judge.NewSynthesizer(mockLLM, eqmScorer, config.ModelID)

			engine := NewEngine(
				mockLLM,
				mockEmbed,
				topoBuilder,
				registry,
				eqmScorer,
				radCalc,
				sycoDet,
				judgeSynth,
				logger,
				1536,
			)

			fmt.Println(strings.Repeat("-", 80))
			fmt.Println("RUNNING DEBATE...")
			fmt.Println(strings.Repeat("-", 80))

			startTime := time.Now()
			session, err := engine.RunDebate(ctx, config, tc.topic)
			elapsed := time.Since(startTime)

			if err != nil {
				t.Fatalf("RunDebate failed after %v: %v", elapsed, err)
			}

			// ═══════════════════════════════════════════
			// Detailed Output
			// ═══════════════════════════════════════════

			fmt.Printf("\n%s\n", strings.Repeat("=", 80))
			fmt.Printf("=== RESULTS: %s ===\n", tc.name)
			fmt.Printf("%s\n", strings.Repeat("=", 80))

			fmt.Printf("\nSession ID: %s | Status: %s | Elapsed: %v\n", session.ID, session.Status, elapsed.Round(time.Millisecond))
			fmt.Printf("Total Arguments: %d | Agents: %d | Total LLM calls: %d\n\n", len(session.Arguments), len(session.Agents), mockLLM.callCount)

			// ── Agent Overview ──
			fmt.Println(strings.Repeat("-", 60))
			fmt.Println("AGENTS")
			fmt.Println(strings.Repeat("-", 60))
			fwSet := make(map[string]bool)
			for _, agent := range session.Agents {
				fmt.Printf("  %s [%s, %s, constraint=%s]\n", agent.ID, agent.Alias, agent.FrameworkID, agent.HardConstraint)
				fwSet[agent.FrameworkID] = true
			}
			fmt.Printf("  → Unique frameworks: %d / %d agents\n", len(fwSet), len(session.Agents))
			fmt.Printf("  → Expected: complexity %s → %d agents\n", tc.complexity, len(fwSet))

			// ── Phase 0: Null Graph ──
			fmt.Printf("\n%s\n", strings.Repeat("-", 60))
			fmt.Println("PHASE 0: Null Graph — Independent Proposals")
			fmt.Println(strings.Repeat("-", 60))
			phase0Args := filterArgsByPhase(session.Arguments, domain.PhaseNull)
			fmt.Printf("  Proposals generated: %d\n", len(phase0Args))
			for _, arg := range phase0Args {
				agent := findAgentByID(session.Agents, arg.AgentID)
				fwID := "unknown"
				if agent != nil {
					fwID = agent.FrameworkID
				}
				fmt.Printf("\n  %s [%s, %s]:\n", arg.AgentID, fwID, arg.Stance)
				fmt.Printf("    Content: %s\n", truncate(arg.Content, 250))
				if len(arg.Evidence) > 0 {
					fmt.Printf("    Evidence: %v\n", arg.Evidence)
				}
				if arg.ReasoningTrace != "" {
					fmt.Printf("    Reasoning: %s\n", truncate(arg.ReasoningTrace, 150))
				}
				fmt.Printf("    ArgType: %s | Embedding: %d-dim\n", arg.ArgType, len(arg.Embedding))
			}

			// ── Phase 1: Sparse Random Calibration ──
			fmt.Printf("\n%s\n", strings.Repeat("-", 60))
			fmt.Println("PHASE 1: Sparse Random k=2 — Calibration")
			fmt.Println(strings.Repeat("-", 60))
			phase1Args := filterArgsByPhase(session.Arguments, domain.PhaseSparseRandom)
			fmt.Printf("  Agents that CHANGED: %d / %d\n", len(phase1Args), len(session.Agents))
			for _, arg := range phase1Args {
				fmt.Printf("\n  %s [%s]:\n", arg.AgentID, arg.Stance)
				fmt.Printf("    Content: %s\n", truncate(arg.Content, 200))
				if arg.Justification != "" {
					fmt.Printf("    Justification: %s\n", truncate(arg.Justification, 150))
				}
				fmt.Printf("    ArgType: %s\n", arg.ArgType)
			}

			// ── Phase 2: Professor Adversarius ──
			fmt.Printf("\n%s\n", strings.Repeat("-", 60))
			fmt.Println("PHASE 2: Star — Professor Adversarius Critiques")
			fmt.Println(strings.Repeat("-", 60))
			phase2Args := filterArgsByPhase(session.Arguments, domain.PhaseStarAnon)
			fmt.Printf("  Critiques generated: %d\n", len(phase2Args))
			for _, arg := range phase2Args {
				fmt.Printf("\n  Critique for %s:\n", arg.TargetAgentID)
				fmt.Printf("    Content: %s\n", truncate(arg.Content, 250))
				if len(arg.Weaknesses) > 0 {
					fmt.Printf("    Weaknesses (%d):\n", len(arg.Weaknesses))
					for i, w := range arg.Weaknesses {
						fmt.Printf("      %d. %s\n", i+1, truncate(w, 120))
					}
				}
				fmt.Printf("    ArgType: %s | AgentID: %s\n", arg.ArgType, arg.AgentID)
			}

			// ── Phase 3: EDWS Response ──
			fmt.Printf("\n%s\n", strings.Repeat("-", 60))
			fmt.Println("PHASE 3: EDWS k=3 — DEFEND/REVISE/CONCEDE Responses")
			fmt.Println(strings.Repeat("-", 60))
			phase3Args := filterArgsByPhase(session.Arguments, domain.PhaseEDWS)
			fmt.Printf("  Responses generated: %d\n", len(phase3Args))
			constraintCounts := map[string]int{}
			for _, arg := range phase3Args {
				agent := findAgentByID(session.Agents, arg.AgentID)
				constraint := "NONE"
				if agent != nil {
					constraint = string(agent.HardConstraint)
				}
				constraintCounts[constraint]++
				fmt.Printf("\n  %s [%s, %s] Round %d:\n", arg.AgentID, constraint, arg.Stance, arg.Round)
				fmt.Printf("    Content: %s\n", truncate(arg.Content, 200))
				if len(arg.Evidence) > 0 {
					fmt.Printf("    Evidence: %v\n", arg.Evidence)
				}
				if arg.Justification != "" {
					fmt.Printf("    Justification: %s\n", arg.Justification)
				}
			}
			fmt.Printf("\n  Constraint distribution: DEFEND=%d, REVISE=%d, CONCEDE=%d\n",
				constraintCounts["DEFEND"], constraintCounts["REVISE"], constraintCounts["CONCEDE"])

			// ── EQM Scores ──
			fmt.Printf("\n%s\n", strings.Repeat("-", 60))
			fmt.Println("EQM SCORES (Evidence Quality Matrix)")
			fmt.Println(strings.Repeat("-", 60))
			if len(session.EQMScores) == 0 {
				fmt.Println("  (no EQM scores)")
			} else {
				var eqmSum float64
				var qualified int
				for _, score := range session.EQMScores {
					status := "FILTERED"
					if score.Qualified {
						status = "QUALIFIED"
						qualified++
					}
					fmt.Printf("  Arg %s: R=%.3f B=%.3f Q=%.3f C=%.3f → EQM=%.3f [%s]\n",
						score.ArgumentID, score.Resilience, score.Breadth, score.ArgumentQuality, score.Consistency, score.Composite, status)
					eqmSum += score.Composite
				}
				eqmAvg := eqmSum / float64(len(session.EQMScores))
				fmt.Printf("\n  EQM Average: %.3f | Qualified: %d/%d (%.1f%%)\n",
					eqmAvg, qualified, len(session.EQMScores), float64(qualified)/float64(len(session.EQMScores))*100)
			}

			// ── Judge Verdict ──
			fmt.Printf("\n%s\n", strings.Repeat("-", 60))
			fmt.Println("JUDGE VERDICT")
			fmt.Println(strings.Repeat("-", 60))
			if session.JudgeVerdict != nil {
				v := session.JudgeVerdict
				fmt.Printf("  Executive Summary:\n    %s\n\n", truncate(v.ExecutiveSummary, 600))
				if len(v.CoreRecommendations) > 0 {
					fmt.Println("  Core Recommendations (confidence >= 0.7):")
					for i, rec := range v.CoreRecommendations {
						fmt.Printf("    %d. [%s, conf=%.2f] %s\n", i+1, rec.SourcePhase, rec.Confidence, truncate(rec.Claim, 150))
					}
				}
				fmt.Printf("\n  Conclusion: %s\n", truncate(v.Conclusion, 400))
				fmt.Printf("  Answer: %s\n", v.Answer)
				fmt.Printf("  Confidence: %.2f\n", v.Confidence)
				fmt.Printf("  EQM Average: %.3f\n", v.EQMAverage)

				if len(v.DissentingViews) > 0 {
					fmt.Println("\n  Dissenting Views:")
					for _, dv := range v.DissentingViews {
						fmt.Printf("    %s [%s, strength=%.2f]: %s\n", dv.AgentID, dv.Stance, dv.Strength, truncate(dv.Content, 150))
					}
				}
			}

			// ── Metrics Summary ──
			fmt.Printf("\n%s\n", strings.Repeat("-", 60))
			fmt.Println("METRICS SUMMARY")
			fmt.Println(strings.Repeat("-", 60))

			if session.JudgeVerdict != nil {
				v := session.JudgeVerdict
				fmt.Printf("  RAD Score: %.4f (%s)\n", v.RADScore, v.RADMetricName)
				fmt.Printf("  Paper Eligible: %v\n", v.PaperEligible)
				fmt.Printf("  ECS Score: %.3f (%s)\n", v.ECSScore, v.ECSDefinition)
				fmt.Printf("  STI Score: %.3f (%s)\n", v.STIScore, v.STIMetricName)
				fmt.Printf("  Constraint Compliance: %.3f\n", v.Metadata["constraint_compliance"])
			}

			// STI detail
			stiCalc := metrics.NewSTICalculator()
			stiResult, err := stiCalc.Compute(ctx, session)
			if err != nil {
				t.Logf("STI computation warning: %v", err)
			} else {
				fmt.Printf("  STI Detail: flipped=%d/%d agents (%.1f%% flip rate)\n",
					stiResult.TotalFlipped, stiResult.TotalAgents, stiResult.Score*100)
			}

			// EDR
			edrCalc := metrics.NewEDRCalculator()
			edr := edrCalc.Compute(session)
			fmt.Printf("  EDR (Effective Debate Rounds): %d\n", edr)

			fmt.Printf("  Total LLM calls: %d\n", mockLLM.callCount)
			fmt.Printf("  Total elapsed: %v\n", elapsed.Round(time.Millisecond))

			fmt.Printf("\n%s\n", strings.Repeat("=", 80))
			fmt.Printf("=== END: %s ===\n", tc.name)
			fmt.Printf("%s\n\n", strings.Repeat("=", 80))

			// ═══════════════════════════════════════════
			// Assertions
			// ═══════════════════════════════════════════

			// Session completed
			if session.Status != domain.StatusComplete {
				t.Errorf("[%s] Expected status Complete, got %s", tc.name, session.Status)
			}

			// Agents = unique frameworks (key assertion for complexity-gated agent count)
			if len(fwSet) != len(session.Agents) {
				t.Errorf("[%s] Expected unique frameworks == agents, got %d != %d",
					tc.name, len(fwSet), len(session.Agents))
			}
			t.Logf("[%s] PASS: %d agents, %d unique frameworks", tc.name, len(session.Agents), len(fwSet))

			// Phase 0
			if len(phase0Args) != len(session.Agents) {
				t.Errorf("[%s] Expected %d Phase 0 proposals, got %d", tc.name, len(session.Agents), len(phase0Args))
			} else {
				t.Logf("[%s] PASS: Phase 0 — %d proposals", tc.name, len(phase0Args))
			}

			// Phase 2
			if len(phase2Args) != len(session.Agents) {
				t.Errorf("[%s] Expected %d Phase 2 critiques, got %d", tc.name, len(session.Agents), len(phase2Args))
			} else {
				t.Logf("[%s] PASS: Phase 2 — %d critiques", tc.name, len(phase2Args))
			}

			// Phase 3
			if len(phase3Args) == 0 {
				t.Errorf("[%s] Expected Phase 3 responses, got 0", tc.name)
			} else {
				t.Logf("[%s] PASS: Phase 3 — %d responses", tc.name, len(phase3Args))
			}

			// Judge
			if session.JudgeVerdict == nil {
				t.Fatalf("[%s] JudgeVerdict should not be nil", tc.name)
			}
			v := session.JudgeVerdict
			if v.ExecutiveSummary == "" {
				t.Errorf("[%s] Missing ExecutiveSummary", tc.name)
			}
			if v.Confidence < 0 || v.Confidence > 1 {
				t.Errorf("[%s] Confidence %.2f out of [0,1]", tc.name, v.Confidence)
			}
			if v.RADScore < 0 {
				t.Errorf("[%s] RADScore %.4f should be >= 0", tc.name, v.RADScore)
			}
			if v.ECSScore < 0 || v.ECSScore > 1 {
				t.Errorf("[%s] ECSScore %.3f out of [0,1]", tc.name, v.ECSScore)
			}
			if v.ECSDefinition != "epistemic_coverage" {
				t.Errorf("[%s] ECSDefinition should be 'epistemic_coverage', got '%s'", tc.name, v.ECSDefinition)
			}
			if v.STIMetricName != "STI_observational_proxy" {
				t.Errorf("[%s] STIMetricName should be 'STI_observational_proxy', got '%s'", tc.name, v.STIMetricName)
			}
			if stiResult.Score < 0 || stiResult.Score > 1 {
				t.Errorf("[%s] STI %.3f out of [0,1]", tc.name, stiResult.Score)
			}
			t.Logf("[%s] PASS: Judge — confidence=%.2f, RAD=%.4f, ECS=%.3f (%s), STI=%.3f (%s)",
				tc.name, v.Confidence, v.RADScore, v.ECSScore, v.ECSDefinition, stiResult.Score, stiResult.MetricName)
		})
	}
}
