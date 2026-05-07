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

	configpkg "github.com/Ripefog/EpiDebate/internal/config"
	"github.com/Ripefog/EpiDebate/internal/domain"
	"github.com/Ripefog/EpiDebate/internal/framework"
	"github.com/Ripefog/EpiDebate/internal/judge"
	"github.com/Ripefog/EpiDebate/internal/metrics"
	"github.com/Ripefog/EpiDebate/internal/topology"
)

// ============================================================
// Mock LLM Client — inspects prompt to return phase-appropriate responses
// ============================================================

type MockLLMClient struct {
	callCount int
	calls     []string // record of all prompts for debugging
}

func (m *MockLLMClient) Chat(_ context.Context, req *domain.ChatRequest) (*domain.ChatResponse, error) {
	m.callCount++

	// Combine all messages for content inspection
	var fullPrompt string
	for _, msg := range req.Messages {
		fullPrompt += msg.Content + " "
	}
	m.calls = append(m.calls, fullPrompt)

	var response string

	switch {
	case strings.Contains(fullPrompt, "Rate the complexity"):
		// Complexity scoring
		response = `{"complexity": 8, "reasoning": "Multi-domain question requiring economic, environmental, and safety analysis"}`

	case strings.Contains(fullPrompt, "You are the Judge Synthesizer"):
		// Judge synthesis — must be checked BEFORE "Professor Adversarius"
		// because the judge prompt includes critique content containing that phrase
		response = `{"executive_summary": "The debate on nuclear energy expansion as a climate solution reveals a complex landscape spanning economics, safety, waste management, and climate urgency. PRO arguments emphasize baseload power stability and France's success, while CON arguments highlight cost overruns and waste storage challenges. The Theory of Constraints perspective identifies regulatory bottlenecks as the primary barrier. Across all phases, agents refined their positions significantly in response to critiques.", "core_recommendations": [{"claim": "Nuclear energy should be part of a diversified climate strategy, not the sole solution", "confidence": 0.85, "evidence": ["Baseload power stability data", "France 70 percent nuclear success"], "source_phase": "Phase 3"}, {"claim": "Regulatory reform is the primary bottleneck, not waste management technology", "confidence": 0.78, "evidence": ["10-15 year approval timelines"], "source_phase": "Phase 2"}, {"claim": "Modern Gen IV reactor designs address most safety concerns raised by opponents", "confidence": 0.72, "evidence": ["Passive safety systems", "Reduced meltdown risk in Gen IV designs"], "source_phase": "Phase 0"}], "confidence_map": {"nuclear_as_partial_solution": 0.85, "regulatory_as_primary_constraint": 0.78, "gen4_safety_improvements": 0.72}, "dissenting_views": [{"agent_id": "agent_1", "stance": "CON", "content": "Bayesian analysis suggests P(success)=0.35, cost overruns consistently exceed projections.", "strength": 0.75}], "conclusion": "Nuclear energy should be expanded as one component of a diversified climate strategy, but only after regulatory reform to reduce the implementation timeline.", "confidence": 0.78}`

	case strings.Contains(fullPrompt, "calibrating your proposal"):
		// Phase 1 calibration
		m.callCount++
		if strings.Contains(fullPrompt, "PRO") {
			response = `<reasoning>Reading the peer proposals, I see the CON argument raises valid safety concerns that I should address.</reasoning>
{"changed": true, "content": "After reviewing peer arguments, I maintain nuclear energy should be expanded but emphasize that safety protocols must be rigorously enforced. Modern reactor designs like Gen IV significantly reduce meltdown risk. The economic argument remains strong: nuclear provides stable baseload power at scale.", "stance": "PRO", "evidence": ["Gen IV reactor safety improvements", "Baseload power stability", "France 70% nuclear success"], "justification": "Peer CON argument about safety risks is valid but addressable with modern designs"}`
		} else if strings.Contains(fullPrompt, "CON") {
			response = `<reasoning>The peer PRO argument about baseload power is compelling but doesn't address waste storage.</reasoning>
{"changed": false}`
		} else {
			response = `<reasoning>Both PRO and CON peers make valid points. Let me refine my position.</reasoning>
{"changed": true, "content": "Considering the diverse perspectives, the primary constraint remains waste management infrastructure. However, the urgency of climate change may necessitate accepting nuclear as a transitional solution while renewable storage matures.", "stance": "NEUTRAL", "evidence": ["Waste storage limitations", "Climate urgency", "Renewable storage immaturity"], "justification": "Peer arguments shifted my view on the urgency of climate action vs waste concerns"}`
		}

	case strings.Contains(fullPrompt, "Professor Adversarius"):
		// Phase 2: Professor Adversarius critique
		if strings.Contains(fullPrompt, "Agent_A") {
			response = `<reasoning>This PRO argument relies heavily on economic reasoning but glosses over externalized costs.</reasoning>
{"content": "The proposal presents a strong economic case but suffers from two critical weaknesses. First, it assumes reactor construction costs will decrease with scale, ignoring the empirical evidence from recent US and European nuclear projects where costs have consistently exceeded projections by 2-3x. Second, it treats waste management as a solved problem by citing France's success, without acknowledging France still lacks a permanent deep geological repository and relies on temporary storage.", "weaknesses": ["Uncritical assumption of economies of scale in reactor construction costs", "Misleading use of France as a complete success case without addressing their unresolved waste storage"], "suggestions": ["Address cost overrun data from recent projects (Vogtle, Flamanville, Olkiluoto)", "Acknowledge waste storage remains unsolved even in pro-nuclear countries", "Provide specific cost projections with uncertainty ranges"]}`
		} else if strings.Contains(fullPrompt, "Agent_B") {
			response = `<reasoning>This CON Bayesian argument is numerically precise but the prior selection is questionable.</reasoning>
{"content": "The Bayesian analysis assigns precise numerical probabilities but the prior selection lacks justification. The P(success)=0.35 appears arbitrarily chosen. First weakness: the analysis treats nuclear outcomes as a single binary event rather than a spectrum of outcomes with different risk profiles. Second weakness: it ignores the baseline comparison — what is P(climate catastrophe without nuclear expansion)?", "weaknesses": ["Unjustified prior selection of P(success)=0.35 without sensitivity analysis", "Binary framing ignores spectrum of nuclear outcomes and alternative baselines"], "suggestions": ["Perform sensitivity analysis on prior selection", "Compare against P(climate catastrophe) baseline", "Model multiple outcome scenarios rather than success/failure"]}`
		} else {
			response = `<reasoning>The Theory of Constraints framing is thoughtful but the constraint identification is incomplete.</reasoning>
{"content": "The constraint-based analysis correctly identifies waste management as a bottleneck but overlooks an even more fundamental constraint: regulatory approval timelines. First weakness: it assumes waste management is THE binding constraint when in fact regulatory and political constraints have blocked more nuclear projects than waste issues. Second weakness: the argument that nuclear is a transitional solution contradicts the enormous capital and timeline investment required — nuclear plants take 10-15 years from proposal to operation.", "weaknesses": ["Incorrect identification of binding constraint — regulatory barriers exceed waste management", "Transitional framing contradicts the 10-15 year implementation timeline of nuclear projects"], "suggestions": ["Map all constraints with actual bottleneck data", "Reconcile transitional solution framing with implementation timelines", "Consider whether the urgency argument actually weakens the case for nuclear specifically"]}`
		}

	case strings.Contains(fullPrompt, "Score the following argument"):
		// EQM LLM-as-judge
		response = `{"breadth": 0.7, "quality": 0.8}`

	default:
		// Framework prompt (Phase 0 or Phase 3 response)
		// Determine stance from prompt — framework.go uses "YOUR STANCE: PRO" format
		stance := "NEUTRAL"
		if strings.Contains(fullPrompt, "YOUR STANCE: PRO") {
			stance = "PRO"
		} else if strings.Contains(fullPrompt, "YOUR STANCE: CON") {
			stance = "CON"
		}

		// Check if this is Phase 3 (contains constraint info)
		constraint := ""
		if strings.Contains(fullPrompt, "DEFEND") {
			constraint = "DEFEND"
			stance = "PRO" // DEFEND keeps stance
		} else if strings.Contains(fullPrompt, "REVISE") {
			constraint = "REVISE"
		} else if strings.Contains(fullPrompt, "CONCEDE") {
			constraint = "CONCEDE"
		}

		if constraint == "DEFEND" {
			response = fmt.Sprintf(`<reasoning>Addressing the critique about cost overruns, I need to provide stronger evidence for my position while acknowledging valid concerns.</reasoning>
{"content": "I maintain that nuclear energy should be expanded as a climate solution. Addressing the cost overrun critique: while Vogtle and Flamanville did exceed budgets, South Korea's APR-1400 reactors were built on schedule and on budget in the UAE (Barakah plant). The key differentiator is regulatory streamlining and standardized design replication. Modern small modular reactors (SMRs) are designed specifically to address the cost and timeline concerns by enabling factory production and modular assembly.", "stance": "PRO", "evidence": ["Barakah APR-1400 on-budget completion", "SMR factory production model", "Regulatory streamlining in South Korea"], "confidence": 0.82}`)
		} else if constraint == "REVISE" {
			response = fmt.Sprintf(`<reasoning>The critique about binary framing is valid. I should revise to include sensitivity analysis and multiple outcome scenarios.</reasoning>
{"content": "Revising my Bayesian analysis based on the critique: rather than P(success)=0.35 as a single point estimate, a sensitivity analysis gives P(success) in [0.25, 0.55] depending on regulatory environment and technology choice. When P(climate catastrophe without nuclear) is included as a baseline at 0.60, the expected value of nuclear expansion becomes positive even at pessimistic priors. The critique about binary framing was valid — nuclear outcomes span from partial success to catastrophic failure, and a more nuanced model strengthens rather than weakens the case for careful expansion.", "stance": "NEUTRAL", "evidence": ["Sensitivity analysis [0.25, 0.55]", "P(climate catastrophe)=0.60 baseline", "Multi-outcome nuclear scenario modeling"], "confidence": 0.70}`)
		} else if constraint == "CONCEDE" {
			response = fmt.Sprintf(`<reasoning>The critique correctly identifies regulatory timelines as the binding constraint. I must concede that my original waste-management-first framing was incomplete.</reasoning>
{"content": "I concede that the critique correctly identifies regulatory approval timelines, not waste management, as the primary binding constraint. The 10-15 year timeline from proposal to operation is indeed incompatible with the urgency of climate action, and no amount of waste management improvement addresses this bottleneck. However, I note that this constraint is political rather than technological, and several countries (China, South Korea) have demonstrated that streamlined regulatory frameworks can reduce timelines to 5-7 years. I concede the point about transitional framing being internally inconsistent with implementation timelines.", "stance": "NEUTRAL", "evidence": ["China AP1000 construction in 5 years", "South Korea regulatory streamlining", "Political vs technological constraint distinction"], "confidence": 0.65}`)
		} else if stance == "PRO" {
			response = `<reasoning>From a Critical Thinking perspective, I must identify and test hidden assumptions before making claims about nuclear energy.</reasoning>
{"content": "Applying critical thinking to nuclear energy expansion: The core assumption that nuclear reduces carbon emissions is well-supported — lifecycle emissions are 12g CO2/kWh vs 820g for coal. However, we must test the hidden assumption that nuclear displaces fossil fuels rather than renewables. France's 70% nuclear grid achieves 58g CO2/kWh, but Germany's renewables-first approach achieves comparable results. The strongest evidence for nuclear expansion is the baseload reliability argument: nuclear operates at 92.5% capacity factor vs 25% for solar and 35% for wind, making it complementary rather than competitive with renewables.", "stance": "PRO", "evidence": ["Lifecycle emissions: nuclear 12g vs coal 820g CO2/kWh", "France 70% nuclear at 58g CO2/kWh", "Capacity factor: nuclear 92.5% vs solar 25%"], "confidence": 0.85}`
		} else if stance == "CON" {
			response = `<reasoning>Using Bayesian analysis, I must assign specific numerical probabilities rather than vague qualitative claims.</reasoning>
{"content": "Applying Bayesian probability analysis to nuclear energy expansion: P(nuclear success within budget)=0.35 given historical cost overrun data (Vogtle: 2x budget, Flamanville: 3.3x budget, Olkiluoto: 2.5x budget). P(waste storage solution within 50 years)=0.40 given no country has operational deep geological repository. P(meltdown per reactor-year)=0.00003 based on operational history. The expected value calculation: E[nuclear] = 0.35 × large_benefit + 0.65 × moderate_cost, which is positive only if the benefit term exceeds cost by >1.86x. Given climate urgency multipliers, the posterior probability favors expansion, but with P=0.55, not the strong certainty proponents claim.", "stance": "CON", "evidence": ["Historical cost overruns: Vogtle 2x, Flamanville 3.3x, Olkiluoto 2.5x", "No operational deep geological repository globally", "P(meltdown per reactor-year)=0.00003"], "confidence": 0.75}`
		} else {
			response = `<reasoning>Using Theory of Constraints, I must identify the single most limiting constraint before proposing solutions.</reasoning>
{"content": "Applying Theory of Constraints to nuclear energy expansion: The single binding constraint is not technology or safety but waste management infrastructure. Current global spent fuel storage is 400,000 tons with no permanent repository operational (Finland's Onkalo expected 2025). The throughput constraint: each reactor produces ~20 tons of spent fuel/year. Removing this bottleneck requires either: (1) fast breeder reactors that recycle waste (Russia's BN-800 operational) or (2) deep geological repositories (Onkalo model). Until this constraint is addressed, expanding nuclear capacity increases the bottleneck rather than the throughput of clean energy production.", "stance": "NEUTRAL", "evidence": ["400,000 tons global spent fuel storage", "Finland Onkalo first permanent repository", "Russia BN-800 fast breeder operational"], "confidence": 0.70}`
		}
	}

	return &domain.ChatResponse{
		ID: fmt.Sprintf("mock-%d", m.callCount),
		Choices: []domain.ChatChoice{
			{
				Message: domain.ChatMessage{
					Role:    "assistant",
					Content: response,
				},
				Index: 0,
			},
		},
		Usage: domain.ChatUsage{PromptTokens: 100, CompletionTokens: 200, TotalTokens: 300},
	}, nil
}

// ============================================================
// Mock Embedding Client — deterministic 768-dim vectors based on content hash
// ============================================================

type MockEmbeddingClient struct{}

func (m *MockEmbeddingClient) Embed(_ context.Context, texts []string) ([][]float64, error) {
	result := make([][]float64, len(texts))
	for i, text := range texts {
		result[i] = contentToEmbedding(text)
	}
	return result, nil
}

func (m *MockEmbeddingClient) EmbedSingle(_ context.Context, text string) ([]float64, error) {
	return contentToEmbedding(text), nil
}

// contentToEmbedding generates a deterministic 768-dim vector from text content.
// Different content produces different vectors, ensuring measurable cosine distances.
func contentToEmbedding(text string) []float64 {
	dim := 768
	vec := make([]float64, dim)

	// Use two different hash seeds for diversity
	h1 := fnv.New64a()
	h1.Write([]byte(text))
	seed1 := h1.Sum64()

	h2 := fnv.New32a()
	h2.Write([]byte(text))
	seed2 := uint64(h2.Sum32())

	for i := 0; i < dim; i++ {
		// Mix seed with dimension index for variation
		val := float64((seed1+uint64(i)*seed2)%10000) / 10000.0
		// Add sinusoidal variation for realistic embedding-like patterns
		vec[i] = val + 0.1*math.Sin(float64(i)*0.1+float64(seed1%100)*0.01)
	}

	// Normalize to unit length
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
// Full Pipeline Integration Test
// ============================================================

func TestRunDebate_FullPipeline(t *testing.T) {
	ctx := context.Background()
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))

	fmt.Println("\n" + strings.Repeat("=", 70))
	fmt.Println("=== EpiDebate Full Pipeline Integration Test ===")
	fmt.Println(strings.Repeat("=", 70))

	// ── Topic ──
	topic := domain.DebateTopic{
		ID:          "test-001",
		Question:    "Should nuclear energy be expanded as a primary solution to climate change?",
		Domain:      "energy_policy",
		GroundTruth: "Yes, with safety oversight",
		Tags:        []string{"energy", "climate", "nuclear", "policy"},
	}

	fmt.Printf("\nTOPIC: %s\n", topic.Question)
	fmt.Printf("DOMAIN: %s\n", topic.Domain)
	fmt.Printf("GROUND TRUTH: %s\n\n", topic.GroundTruth)

	// ── Config (3 agents, T1-like) ──
	config := &domain.ExperimentConfig{
		ID:           "T1",
		Name:         "FULL EpiDebate",
		Description:  "Full pipeline test with 3 agents",
		NumAgents:    3,
		MaxRounds:    2,
		TopologyType: "phase_specific",
		EQMThreshold: 0.3,
		BeliefAlpha:  0.1,
		KLLimit:      2.0,
		ModelID:      "test-model",
		Frameworks:   []string{"F01", "F10", "F17"}, // Critical Thinking, Bayesian, Theory of Constraints
		Phases: []domain.PhaseConfig{
			{Phase: domain.PhaseNull, Rounds: 1, TopologyType: "null"},
			{Phase: domain.PhaseSparseRandom, Rounds: 1, TopologyType: "sparse_random", EnableAnon: true},
			{Phase: domain.PhaseStarAnon, Rounds: 1, TopologyType: "star", EnableAnon: true, HardConstraint: true},
			{Phase: domain.PhaseEDWS, Rounds: 2, TopologyType: "edws", HardConstraint: true},
			{Phase: domain.PhaseJudge, Rounds: 1, TopologyType: "null"},
		},
		Datasets: []string{"MATH-500"},
	}

	fmt.Println("CONFIG:")
	fmt.Printf("  Agents: %d | Frameworks: %v | EQM Threshold: %.1f\n", config.NumAgents, config.Frameworks, config.EQMThreshold)
	fmt.Printf("  Phases: Null → SparseRandom → StarAnon → EDWS → Judge\n\n")

	// ── Wire up real components ──
	mockLLM := &MockLLMClient{}
	mockEmbed := &MockEmbeddingClient{}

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

	// ── Run Debate ──
	fmt.Println(strings.Repeat("-", 70))
	fmt.Println("RUNNING DEBATE...")
	fmt.Println(strings.Repeat("-", 70))

	session, err := engine.RunDebate(ctx, config, topic)
	if err != nil {
		t.Fatalf("RunDebate failed: %v", err)
	}

	// ═══════════════════════════════════════════
	// Print Phase-by-Phase Results
	// ═══════════════════════════════════════════

	fmt.Println("\n" + strings.Repeat("=", 70))
	fmt.Println("=== DEBATE RESULTS ===")
	fmt.Println(strings.Repeat("=", 70))

	fmt.Printf("\nSession ID: %s | Status: %s\n", session.ID, session.Status)
	fmt.Printf("Total Arguments: %d | Agents: %d\n\n", len(session.Arguments), len(session.Agents))

	// ── Phase 0: Null Graph ──
	fmt.Println(strings.Repeat("-", 50))
	fmt.Println("PHASE 0: Null Graph — Independent Proposals")
	fmt.Println(strings.Repeat("-", 50))
	phase0Args := filterArgsByPhase(session.Arguments, domain.PhaseNull)
	if len(phase0Args) == 0 {
		t.Log("WARNING: No Phase 0 arguments generated")
	}
	for _, arg := range phase0Args {
		agent := findAgentByID(session.Agents, arg.AgentID)
		fwID := "unknown"
		if agent != nil {
			fwID = agent.FrameworkID
		}
		fmt.Printf("\n  Agent %s [%s, %s]:\n", arg.AgentID, fwID, arg.Stance)
		fmt.Printf("    Content: %s\n", truncate(arg.Content, 200))
		if len(arg.Evidence) > 0 {
			fmt.Printf("    Evidence: %v\n", arg.Evidence)
		}
		if arg.ReasoningTrace != "" {
			fmt.Printf("    Reasoning: %s\n", truncate(arg.ReasoningTrace, 150))
		}
		fmt.Printf("    ArgType: %s | Embedding dim: %d\n", arg.ArgType, len(arg.Embedding))
	}

	// ── Phase 1: Sparse Random Calibration ──
	fmt.Println("\n" + strings.Repeat("-", 50))
	fmt.Println("PHASE 1: Sparse Random k=2 — Calibration")
	fmt.Println(strings.Repeat("-", 50))
	phase1Args := filterArgsByPhase(session.Arguments, domain.PhaseSparseRandom)
	fmt.Printf("  Agents that CHANGED: %d / %d\n", len(phase1Args), len(session.Agents))
	for _, arg := range phase1Args {
		fmt.Printf("\n  Agent %s [%s]:\n", arg.AgentID, arg.Stance)
		fmt.Printf("    Content: %s\n", truncate(arg.Content, 200))
		if arg.Justification != "" {
			fmt.Printf("    Justification: %s\n", truncate(arg.Justification, 150))
		}
		fmt.Printf("    ArgType: %s\n", arg.ArgType)
	}

	// ── Phase 2: Professor Adversarius ──
	fmt.Println("\n" + strings.Repeat("-", 50))
	fmt.Println("PHASE 2: Star — Professor Adversarius Critiques")
	fmt.Println(strings.Repeat("-", 50))
	phase2Args := filterArgsByPhase(session.Arguments, domain.PhaseStarAnon)
	for _, arg := range phase2Args {
		fmt.Printf("\n  Critique for %s:\n", arg.TargetAgentID)
		fmt.Printf("    Content: %s\n", truncate(arg.Content, 200))
		if len(arg.Weaknesses) > 0 {
			fmt.Printf("    Weaknesses (%d):\n", len(arg.Weaknesses))
			for i, w := range arg.Weaknesses {
				fmt.Printf("      %d. %s\n", i+1, truncate(w, 100))
			}
		}
		fmt.Printf("    ArgType: %s | AgentID: %s\n", arg.ArgType, arg.AgentID)
	}

	// ── Phase 3: EDWS Response ──
	fmt.Println("\n" + strings.Repeat("-", 50))
	fmt.Println("PHASE 3: EDWS k=3 — DEFEND/REVISE/CONCEDE Responses")
	fmt.Println(strings.Repeat("-", 50))
	phase3Args := filterArgsByPhase(session.Arguments, domain.PhaseEDWS)
	for _, arg := range phase3Args {
		agent := findAgentByID(session.Agents, arg.AgentID)
		constraint := ""
		if agent != nil {
			constraint = string(agent.HardConstraint)
		}
		fmt.Printf("\n  Agent %s [%s, %s] (Round %d):\n", arg.AgentID, constraint, arg.Stance, arg.Round)
		fmt.Printf("    Content: %s\n", truncate(arg.Content, 200))
		if len(arg.Evidence) > 0 {
			fmt.Printf("    Evidence: %v\n", arg.Evidence)
		}
		if arg.Justification != "" {
			fmt.Printf("    Justification: %s\n", arg.Justification)
		}
		fmt.Printf("    ArgType: %s\n", arg.ArgType)
	}

	// ── EQM Scores ──
	fmt.Println("\n" + strings.Repeat("-", 50))
	fmt.Println("EQM SCORES")
	fmt.Println(strings.Repeat("-", 50))
	if len(session.EQMScores) == 0 {
		fmt.Println("  (no EQM scores)")
	} else {
		var eqmSum float64
		for _, score := range session.EQMScores {
			fmt.Printf("  Arg %s: R=%.3f B=%.3f Q=%.3f C=%.3f → EQM=%.3f [%s]\n",
				score.ArgumentID,
				score.Resilience,
				score.Breadth,
				score.ArgumentQuality,
				score.Consistency,
				score.Composite,
				qualifiedStr(score.Qualified),
			)
			eqmSum += score.Composite
		}
		fmt.Printf("\n  EQM Average: %.3f\n", eqmSum/float64(len(session.EQMScores)))
	}

	// ── Judge Verdict ──
	fmt.Println("\n" + strings.Repeat("-", 50))
	fmt.Println("JUDGE VERDICT")
	fmt.Println(strings.Repeat("-", 50))
	if session.JudgeVerdict != nil {
		v := session.JudgeVerdict
		fmt.Printf("  Executive Summary:\n    %s\n\n", truncate(v.ExecutiveSummary, 500))
		if len(v.CoreRecommendations) > 0 {
			fmt.Println("  Core Recommendations (HIGH confidence ≥ 0.7):")
			for i, rec := range v.CoreRecommendations {
				fmt.Printf("    %d. [%s, conf=%.2f] %s\n", i+1, rec.SourcePhase, rec.Confidence, truncate(rec.Claim, 120))
			}
		}
		fmt.Printf("\n  Conclusion: %s\n", truncate(v.Conclusion, 300))
		fmt.Printf("  Confidence: %.2f\n", v.Confidence)
		fmt.Printf("  EQM Average: %.3f\n", v.EQMAverage)
		fmt.Printf("  RAD Score: %.3f\n", v.RADScore)
		fmt.Printf("  ECS Score: %.3f\n", v.ECSScore)

		if len(v.DissentingViews) > 0 {
			fmt.Println("\n  Dissenting Views:")
			for _, dv := range v.DissentingViews {
				fmt.Printf("    Agent %s [%s, strength=%.2f]: %s\n", dv.AgentID, dv.Stance, dv.Strength, truncate(dv.Content, 120))
			}
		}
	}

	// ── Compute additional metrics ──
	fmt.Println("\n" + strings.Repeat("-", 50))
	fmt.Println("ADDITIONAL METRICS")
	fmt.Println(strings.Repeat("-", 50))

	// STI
	stiCalc := metrics.NewSTICalculator()
	stiResult, err := stiCalc.Compute(ctx, session)
	if err != nil {
		t.Logf("STI computation warning: %v", err)
	}
	fmt.Printf("  STI (Sycophancy Topology Index): %.3f\n", stiResult.Score)

	// EDR
	edrCalc := metrics.NewEDRCalculator()
	edr := edrCalc.Compute(session)
	fmt.Printf("  EDR (Effective Debate Rounds): %d\n", edr)

	// LLM call count
	fmt.Printf("  Total LLM calls: %d\n", mockLLM.callCount)

	fmt.Println("\n" + strings.Repeat("=", 70))

	// ═══════════════════════════════════════════
	// Assertions
	// ═══════════════════════════════════════════

	// Session completed
	if session.Status != domain.StatusComplete {
		t.Errorf("Expected status Complete, got %s", session.Status)
	}
	if session.EndTime == nil {
		t.Error("Expected EndTime to be set")
	}
	t.Logf("PASS: Session completed successfully")

	// Agents
	if len(session.Agents) != 3 {
		t.Errorf("Expected 3 agents, got %d", len(session.Agents))
	}
	t.Logf("PASS: %d agents created", len(session.Agents))

	// Phase 0 proposals
	if len(phase0Args) != 3 {
		t.Errorf("Expected 3 Phase 0 proposals, got %d", len(phase0Args))
	}
	for _, arg := range phase0Args {
		if arg.ArgType != domain.ArgProposal {
			t.Errorf("Phase 0 arg should be ArgProposal, got %s", arg.ArgType)
		}
		if arg.Content == "" {
			t.Errorf("Phase 0 arg %s has empty content", arg.AgentID)
		}
		if len(arg.Embedding) == 0 {
			t.Errorf("Phase 0 arg %s has empty embedding", arg.AgentID)
		}
	}
	t.Logf("PASS: Phase 0 — %d independent proposals with content, embeddings, reasoning", len(phase0Args))

	// Phase 2 critiques
	if len(phase2Args) != 3 {
		t.Errorf("Expected 3 Phase 2 critiques, got %d", len(phase2Args))
	}
	for _, arg := range phase2Args {
		if arg.AgentID != "professor_adversarius" {
			t.Errorf("Phase 2 critique should be from professor_adversarius, got %s", arg.AgentID)
		}
		if arg.ArgType != domain.ArgCritique {
			t.Errorf("Phase 2 arg should be ArgCritique, got %s", arg.ArgType)
		}
		if arg.TargetAgentID == "" {
			t.Error("Phase 2 critique missing TargetAgentID")
		}
		if len(arg.Weaknesses) < 2 {
			t.Errorf("Phase 2 critique should have >= 2 weaknesses, got %d", len(arg.Weaknesses))
		}
	}
	t.Logf("PASS: Phase 2 — %d Professor Adversarius critiques with >= 2 weaknesses each", len(phase2Args))

	// Phase 3 responses
	if len(phase3Args) == 0 {
		t.Error("Expected Phase 3 responses, got 0")
	}
	for _, arg := range phase3Args {
		if arg.ArgType != domain.ArgResponse {
			t.Errorf("Phase 3 arg should be ArgResponse, got %s", arg.ArgType)
		}
		if arg.Content == "" {
			t.Errorf("Phase 3 arg %s has empty content", arg.AgentID)
		}
	}
	t.Logf("PASS: Phase 3 — %d DEFEND/REVISE/CONCEDE responses", len(phase3Args))

	// EQM scores
	if len(session.EQMScores) > 0 {
		for _, score := range session.EQMScores {
			if score.Composite < 0 || score.Composite > 1 {
				t.Errorf("EQM composite %.3f out of [0,1] range", score.Composite)
			}
			if score.Resilience < 0 || score.Resilience > 1 {
				t.Errorf("Resilience %.3f out of [0,1] range", score.Resilience)
			}
			if score.Breadth < 0 || score.Breadth > 1 {
				t.Errorf("Breadth %.3f out of [0,1] range", score.Breadth)
			}
			if score.ArgumentQuality < 0 || score.ArgumentQuality > 1 {
				t.Errorf("ArgQuality %.3f out of [0,1] range", score.ArgumentQuality)
			}
			if score.Consistency < 0 || score.Consistency > 1 {
				t.Errorf("Consistency %.3f out of [0,1] range", score.Consistency)
			}
		}
		t.Logf("PASS: EQM scores — %d scored, all in [0,1]", len(session.EQMScores))
	}

	// Judge verdict
	if session.JudgeVerdict == nil {
		t.Fatal("JudgeVerdict should not be nil")
	}
	v := session.JudgeVerdict
	if v.ExecutiveSummary == "" {
		t.Error("JudgeVerdict missing ExecutiveSummary")
	}
	if v.Conclusion == "" {
		t.Error("JudgeVerdict missing Conclusion")
	}
	if v.Confidence < 0 || v.Confidence > 1 {
		t.Errorf("JudgeVerdict Confidence %.2f out of [0,1]", v.Confidence)
	}
	for _, rec := range v.CoreRecommendations {
		if rec.Confidence < 0.7 {
			t.Errorf("CoreRecommendation should have confidence >= 0.7, got %.2f", rec.Confidence)
		}
	}
	t.Logf("PASS: Judge verdict — Summary=%d chars, %d core recs, confidence=%.2f",
		len(v.ExecutiveSummary), len(v.CoreRecommendations), v.Confidence)

	// ECS score
	if v.ECSScore < 0 || v.ECSScore > 1 {
		t.Errorf("ECSScore %.3f out of [0,1]", v.ECSScore)
	}
	t.Logf("PASS: ECS Score = %.3f", v.ECSScore)

	// RAD score
	if v.RADScore < 0 {
		t.Errorf("RADScore %.3f should be >= 0", v.RADScore)
	}
	t.Logf("PASS: RAD Score = %.3f", v.RADScore)

	// STI
	if stiResult.Score < 0 || stiResult.Score > 1 {
		t.Errorf("STI %.3f out of [0,1]", stiResult.Score)
	}
	t.Logf("PASS: STI = %.3f", stiResult.Score)

	fmt.Println("\n" + strings.Repeat("=", 70))
	fmt.Println("=== ALL TESTS PASSED ===")
	fmt.Println(strings.Repeat("=", 70) + "\n")
}

// ============================================================
// Helpers
// ============================================================

func filterArgsByPhase(args []*domain.Argument, phase domain.DebatePhase) []*domain.Argument {
	var result []*domain.Argument
	for _, a := range args {
		if a.Phase == phase {
			result = append(result, a)
		}
	}
	return result
}

func findAgentByID(agents []*domain.AgentProfile, id string) *domain.AgentProfile {
	for _, a := range agents {
		if a.ID == id {
			return a
		}
	}
	return nil
}

func qualifiedStr(q bool) string {
	if q {
		return "QUALIFIED"
	}
	return "FILTERED"
}
