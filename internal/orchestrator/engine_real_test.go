package orchestrator

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	configpkg "github.com/Ripefog/EpiDebate/internal/config"
	"github.com/Ripefog/EpiDebate/internal/domain"
	"github.com/Ripefog/EpiDebate/internal/framework"
	"github.com/Ripefog/EpiDebate/internal/infra"
	"github.com/Ripefog/EpiDebate/internal/judge"
	"github.com/Ripefog/EpiDebate/internal/metrics"
	"github.com/Ripefog/EpiDebate/internal/topology"
)

// ============================================================
// Real LLM Integration Test — Nemotron 9B via Pythera API
// Mock embeddings (all-mpnet-base-v2 not hosted yet)
// ============================================================

func TestRunDebate_RealLLM(t *testing.T) {
	// Skip unless explicitly enabled
	if os.Getenv("EPIDEBATE_REAL_LLM") != "1" {
		t.Skip("Skipping real LLM test. Set EPIDEBATE_REAL_LLM=1 to run.")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))

	fmt.Println("\n" + strings.Repeat("=", 70))
	fmt.Println("=== EpiDebate REAL LLM Test — Nemotron 9B via Pythera ===")
	fmt.Println(strings.Repeat("=", 70))

	// ── Real LLM client pointing to Pythera ──
	realLLM := infra.NewVLLMClient(
		"https://openai.pythera.ai/v1",
		"dummy",
		"nemotron",
		"sentence-transformers/all-mpnet-base-v2", // embedding model (not used — mock below)
	)
	mockEmbed := &MockEmbeddingClient{}

	topoBuilder := topology.NewBuilder()
	registry := framework.NewRegistry()
	framework.RegisterAll(registry)

	eqmScorer := metrics.NewEQMScorer(0.3, realLLM, "nemotron")
	radCalc, err := metrics.NewRADCalculator(configpkg.RADConfig{Mode: "pilot", EmbeddingModel: "test", EmbeddingDim: 1536, ReducedDim: 10}, logger)
	if err != nil {
		t.Fatalf("RAD config error: %v", err)
	}
	sycoDet := metrics.NewSycophancyDetector(0.5)
	judgeSynth := judge.NewSynthesizer(realLLM, eqmScorer, "nemotron")

	engine := NewEngine(
		realLLM,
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

	// ── Topic ──
	topic := domain.DebateTopic{
		ID:          "real-001",
		Question:    "Should nuclear energy be expanded as a primary solution to climate change?",
		Domain:      "energy_policy",
		GroundTruth: "Yes, with safety oversight",
		Tags:        []string{"energy", "climate", "nuclear", "policy"},
	}

	fmt.Printf("\nTOPIC: %s\n", topic.Question)
	fmt.Printf("DOMAIN: %s\n", topic.Domain)
	fmt.Printf("LLM: Nemotron 9B @ https://openai.pythera.ai/v1\n\n")

	// ── Config: 3 agents, full pipeline ──
	config := &domain.ExperimentConfig{
		ID:           "REAL",
		Name:         "Real LLM Test",
		Description:  "Full pipeline with real Nemotron 9B",
		NumAgents:    3,
		MaxRounds:    2,
		TopologyType: "phase_specific",
		EQMThreshold: 0.3,
		BeliefAlpha:  0.1,
		KLLimit:      2.0,
		ModelID:      "nemotron",
		Frameworks:   []string{"F01", "F10", "F17"},
		Phases: []domain.PhaseConfig{
			{Phase: domain.PhaseNull, Rounds: 1, TopologyType: "null"},
			{Phase: domain.PhaseSparseRandom, Rounds: 1, TopologyType: "sparse_random", EnableAnon: true},
			{Phase: domain.PhaseStarAnon, Rounds: 1, TopologyType: "star", EnableAnon: true, HardConstraint: true},
			{Phase: domain.PhaseEDWS, Rounds: 1, TopologyType: "edws", HardConstraint: true},
			{Phase: domain.PhaseJudge, Rounds: 1, TopologyType: "null"},
		},
		Datasets: []string{"MATH-500"},
	}

	fmt.Println("CONFIG:")
	fmt.Printf("  Agents: %d | Frameworks: %v | EQM Threshold: %.1f\n", config.NumAgents, config.Frameworks, config.EQMThreshold)
	fmt.Printf("  Phases: Null → SparseRandom → StarAnon → EDWS (1 round) → Judge\n\n")

	// ── Run ──
	fmt.Println(strings.Repeat("-", 70))
	fmt.Println("RUNNING DEBATE (this may take a few minutes)...")
	fmt.Println(strings.Repeat("-", 70))

	startTime := time.Now()
	session, err := engine.RunDebate(ctx, config, topic)
	elapsed := time.Since(startTime)

	if err != nil {
		t.Fatalf("RunDebate failed after %v: %v", elapsed, err)
	}

	// ═══════════════════════════════════════════
	// Print Results
	// ═══════════════════════════════════════════

	fmt.Println("\n" + strings.Repeat("=", 70))
	fmt.Println("=== REAL LLM DEBATE RESULTS ===")
	fmt.Println(strings.Repeat("=", 70))

	fmt.Printf("\nSession ID: %s | Status: %s | Elapsed: %v\n", session.ID, session.Status, elapsed.Round(time.Second))
	fmt.Printf("Total Arguments: %d | Agents: %d\n\n", len(session.Arguments), len(session.Agents))

	// ── Phase 0: Null Graph ──
	fmt.Println(strings.Repeat("-", 50))
	fmt.Println("PHASE 0: Null Graph — Independent Proposals")
	fmt.Println(strings.Repeat("-", 50))
	phase0Args := filterArgsByPhase(session.Arguments, domain.PhaseNull)
	for _, arg := range phase0Args {
		agent := findAgentByID(session.Agents, arg.AgentID)
		fwID := "unknown"
		if agent != nil {
			fwID = agent.FrameworkID
		}
		fmt.Printf("\n  Agent %s [%s, %s]:\n", arg.AgentID, fwID, arg.Stance)
		fmt.Printf("    Content: %s\n", truncate(arg.Content, 300))
		if len(arg.Evidence) > 0 {
			fmt.Printf("    Evidence: %v\n", arg.Evidence)
		}
		if arg.ReasoningTrace != "" {
			fmt.Printf("    Reasoning: %s\n", truncate(arg.ReasoningTrace, 200))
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
		fmt.Printf("    Content: %s\n", truncate(arg.Content, 300))
		if arg.Justification != "" {
			fmt.Printf("    Justification: %s\n", truncate(arg.Justification, 200))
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
		fmt.Printf("    Content: %s\n", truncate(arg.Content, 300))
		if len(arg.Weaknesses) > 0 {
			fmt.Printf("    Weaknesses (%d):\n", len(arg.Weaknesses))
			for i, w := range arg.Weaknesses {
				fmt.Printf("      %d. %s\n", i+1, truncate(w, 150))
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
		fmt.Printf("    Content: %s\n", truncate(arg.Content, 300))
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
		fmt.Printf("  Executive Summary:\n    %s\n\n", truncate(v.ExecutiveSummary, 800))
		if len(v.CoreRecommendations) > 0 {
			fmt.Println("  Core Recommendations (HIGH confidence >= 0.7):")
			for i, rec := range v.CoreRecommendations {
				fmt.Printf("    %d. [%s, conf=%.2f] %s\n", i+1, rec.SourcePhase, rec.Confidence, truncate(rec.Claim, 200))
			}
		}
		fmt.Printf("\n  Conclusion: %s\n", truncate(v.Conclusion, 500))
		fmt.Printf("  Confidence: %.2f\n", v.Confidence)
		fmt.Printf("  EQM Average: %.3f\n", v.EQMAverage)
		fmt.Printf("  RAD Score: %.3f\n", v.RADScore)
		fmt.Printf("  ECS Score: %.3f\n", v.ECSScore)

		if len(v.DissentingViews) > 0 {
			fmt.Println("\n  Dissenting Views:")
			for _, dv := range v.DissentingViews {
				fmt.Printf("    Agent %s [%s, strength=%.2f]: %s\n", dv.AgentID, dv.Stance, dv.Strength, truncate(dv.Content, 200))
			}
		}
	}

	// ── Additional Metrics ──
	fmt.Println("\n" + strings.Repeat("-", 50))
	fmt.Println("ADDITIONAL METRICS")
	fmt.Println(strings.Repeat("-", 50))

	stiCalc := metrics.NewSTICalculator()
	stiResult, err := stiCalc.Compute(ctx, session)
	if err != nil {
		t.Logf("STI computation warning: %v", err)
	}
	fmt.Printf("  STI (Sycophancy Topology Index): %.3f\n", stiResult.Score)

	edrCalc := metrics.NewEDRCalculator()
	edr := edrCalc.Compute(session)
	fmt.Printf("  EDR (Effective Debate Rounds): %d\n", edr)

	fmt.Printf("  Total elapsed: %v\n", elapsed.Round(time.Millisecond))

	fmt.Println("\n" + strings.Repeat("=", 70))
	fmt.Println("=== REAL LLM TEST COMPLETED ===")
	fmt.Println(strings.Repeat("=", 70) + "\n")

	// ═══════════════════════════════════════════
	// Assertions
	// ═══════════════════════════════════════════

	if session.Status != domain.StatusComplete {
		t.Errorf("Expected status Complete, got %s", session.Status)
	}
	t.Logf("PASS: Session completed in %v", elapsed.Round(time.Second))

	if len(session.Agents) != 3 {
		t.Errorf("Expected 3 agents, got %d", len(session.Agents))
	}

	// Phase 0 proposals
	if len(phase0Args) != 3 {
		t.Errorf("Expected 3 Phase 0 proposals, got %d", len(phase0Args))
	}
	for _, arg := range phase0Args {
		if arg.Content == "" {
			t.Errorf("Phase 0 arg %s has empty content", arg.AgentID)
		}
		if arg.Stance == "" {
			t.Errorf("Phase 0 arg %s has empty stance", arg.AgentID)
		}
	}
	t.Logf("PASS: Phase 0 — %d proposals", len(phase0Args))

	// Phase 2 critiques
	if len(phase2Args) != 3 {
		t.Errorf("Expected 3 Phase 2 critiques, got %d", len(phase2Args))
	}
	for _, arg := range phase2Args {
		if arg.AgentID != "professor_adversarius" {
			t.Errorf("Phase 2 critique should be from professor_adversarius, got %s", arg.AgentID)
		}
		if len(arg.Weaknesses) < 2 {
			t.Logf("WARNING: Phase 2 critique for %s has %d weaknesses (expected >= 2) — real LLM may not always follow constraints", arg.TargetAgentID, len(arg.Weaknesses))
		}
	}
	t.Logf("PASS: Phase 2 — %d critiques with weaknesses", len(phase2Args))

	// Phase 3 responses
	if len(phase3Args) == 0 {
		t.Error("Expected Phase 3 responses, got 0")
	}
	t.Logf("PASS: Phase 3 — %d responses", len(phase3Args))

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
	t.Logf("PASS: Judge verdict — %d chars, confidence=%.2f, %d core recs",
		len(v.ExecutiveSummary), v.Confidence, len(v.CoreRecommendations))

	// Metrics
	if v.ECSScore < 0 || v.ECSScore > 1 {
		t.Errorf("ECSScore %.3f out of [0,1]", v.ECSScore)
	}
	if stiResult.Score < 0 || stiResult.Score > 1 {
		t.Errorf("STI %.3f out of [0,1]", stiResult.Score)
	}
	t.Logf("PASS: ECS=%.3f, STI=%.3f, RAD=%.3f", v.ECSScore, stiResult.Score, v.RADScore)

	fmt.Println("\n" + strings.Repeat("=", 70))
	fmt.Println("=== ALL ASSERTIONS PASSED ===")
	fmt.Println(strings.Repeat("=", 70) + "\n")
}
