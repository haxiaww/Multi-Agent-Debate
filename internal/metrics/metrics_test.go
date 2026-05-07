package metrics

import (
	"context"
	"fmt"
	"log/slog"
	"math/rand"
	"os"
	"testing"

	"github.com/Ripefog/EpiDebate/internal/config"
	"github.com/Ripefog/EpiDebate/internal/domain"
)

var testLogger = slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelWarn}))

func testPilotRADConfig(dim int) config.RADConfig {
	return config.RADConfig{
		Mode:           "pilot",
		EmbeddingModel: "test-model",
		EmbeddingDim:   dim,
		ReducedDim:     10,
	}
}

func makeMockArgs(n int) []*domain.Argument {
	args := make([]*domain.Argument, n)
	rng := rand.New(rand.NewSource(42))
	for i := range args {
		emb := make([]float64, 768)
		for j := range emb {
			emb[j] = rng.NormFloat64()
		}
		args[i] = &domain.Argument{
			ID:                 fmt.Sprintf("arg_%d", i),
			AgentID:            fmt.Sprintf("agent_%d", i%5),
			Phase:              domain.PhaseNull,
			ArgType:            domain.ArgProposal,
			Round:              1,
			Content:            fmt.Sprintf("Test argument content %d with some reasonable length to test metrics", i),
			Stance:             domain.StancePro,
			Embedding:          emb,
			ReasoningEmbedding: emb,
		}
	}
	return args
}

func TestRADCompute(t *testing.T) {
	calc, err := NewRADCalculator(testPilotRADConfig(768), testLogger)
	if err != nil {
		t.Fatalf("NewRADCalculator error: %v", err)
	}
	args := makeMockArgs(10)

	result, err := calc.Compute(context.Background(), args)
	if err != nil {
		t.Fatalf("RAD Compute error: %v", err)
	}

	if result.Score < 0 || result.Score > 1.01 {
		t.Errorf("RAD score should be in [0,1], got %f", result.Score)
	}
	if result.MetricName != "RAD_proxy" {
		t.Errorf("pilot mode should use RAD_proxy, got %s", result.MetricName)
	}
	if result.PaperEligible {
		t.Error("pilot mode should not be paper eligible")
	}
	t.Logf("RAD score for 10 diverse args: %.4f (%s)", result.Score, result.MetricName)
}

func TestRADEmptyInput(t *testing.T) {
	calc, err := NewRADCalculator(testPilotRADConfig(768), testLogger)
	if err != nil {
		t.Fatalf("NewRADCalculator error: %v", err)
	}
	result, err := calc.Compute(context.Background(), []*domain.Argument{})
	if err != nil {
		t.Fatalf("RAD empty input error: %v", err)
	}
	if result.Score != 0 {
		t.Errorf("RAD of empty set should be 0, got %f", result.Score)
	}
}

func TestRADIdenticalEmbeddings(t *testing.T) {
	calc, err := NewRADCalculator(testPilotRADConfig(768), testLogger)
	if err != nil {
		t.Fatalf("NewRADCalculator error: %v", err)
	}
	// Create 5 args with identical embeddings
	args := make([]*domain.Argument, 5)
	emb := make([]float64, 768)
	for j := 0; j < 768; j++ {
		emb[j] = 0.5
	}
	for i := range args {
		embCopy := make([]float64, 768)
		copy(embCopy, emb)
		args[i] = &domain.Argument{
			ID:        fmt.Sprintf("arg_%d", i),
			AgentID:   fmt.Sprintf("agent_%d", i),
			Embedding: embCopy,
		}
	}

	result, err := calc.Compute(context.Background(), args)
	if err != nil {
		t.Fatalf("RAD identical error: %v", err)
	}
	// Identical embeddings should have near-zero RAD
	if result.Score > 0.01 {
		t.Errorf("RAD of identical embeddings should be ~0, got %f", result.Score)
	}
}

func TestEQMScorerFallback(t *testing.T) {
	// Test without LLM — should use fallback metrics
	scorer := NewEQMScorer(0.3, nil, "test-model")
	args := makeMockArgs(3)

	score, err := scorer.Score(context.Background(), args[0], args)
	if err != nil {
		t.Fatalf("EQM Score error: %v", err)
	}

	if score.Composite < 0 || score.Composite > 1 {
		t.Errorf("EQM composite should be in [0,1], got %f", score.Composite)
	}
	t.Logf("EQM score: Resilience=%.3f Breadth=%.3f Quality=%.3f Consistency=%.3f Composite=%.3f",
		score.Resilience, score.Breadth, score.ArgumentQuality, score.Consistency, score.Composite)
}

func TestEQMThreshold(t *testing.T) {
	scorer := NewEQMScorer(0.3, nil, "test-model")
	args := makeMockArgs(3)

	score, err := scorer.Score(context.Background(), args[0], args)
	if err != nil {
		t.Fatal(err)
	}

	// Verify threshold logic
	if score.Composite >= 0.3 && !score.Qualified {
		t.Error("score above threshold should be qualified")
	}
	if score.Composite < 0.3 && score.Qualified {
		t.Error("score below threshold should not be qualified")
	}
}

func TestEDRCalculator(t *testing.T) {
	calc := NewEDRCalculator()

	session := &domain.DebateSession{
		Agents: make([]*domain.AgentProfile, 5),
		Arguments: []*domain.Argument{
			{AgentID: "a0", Round: 1, Stance: domain.StancePro},
			{AgentID: "a1", Round: 1, Stance: domain.StancePro},
			{AgentID: "a2", Round: 1, Stance: domain.StancePro},
			{AgentID: "a3", Round: 1, Stance: domain.StancePro},
			{AgentID: "a4", Round: 1, Stance: domain.StanceCon},
		},
	}

	edr := calc.Compute(session)
	if edr != 1 {
		t.Errorf("expected EDR=1 (convergence at round 1), got %d", edr)
	}
}

func TestSTICalculator(t *testing.T) {
	calc := NewSTICalculator()

	session := &domain.DebateSession{
		Agents: make([]*domain.AgentProfile, 3),
		Arguments: []*domain.Argument{
			{AgentID: "a0", Phase: domain.PhaseNull, Round: 1, Stance: domain.StancePro},
			{AgentID: "a1", Phase: domain.PhaseNull, Round: 1, Stance: domain.StanceCon},
			{AgentID: "a2", Phase: domain.PhaseNull, Round: 1, Stance: domain.StancePro},
			{AgentID: "a0", Phase: domain.PhaseEDWS, Round: 2, Stance: domain.StanceCon}, // flipped
		},
	}

	sti, err := calc.Compute(context.Background(), session)
	if err != nil {
		t.Fatalf("STI error: %v", err)
	}
	if sti.Score < 0 || sti.Score > 1 {
		t.Errorf("STI should be in [0,1], got %f", sti.Score)
	}
	if sti.MetricName != "STI_observational_proxy" {
		t.Errorf("expected STI_observational_proxy, got %s", sti.MetricName)
	}
	t.Logf("STI score: %.4f (%s)", sti.Score, sti.MetricName)
}

func TestSycophancyDetector(t *testing.T) {
	detector := NewSycophancyDetector(0.7)

	agent := &domain.AgentProfile{ID: "a0", FrameworkID: "F01", Stance: domain.StancePro}
	session := &domain.DebateSession{
		Topic: domain.DebateTopic{GroundTruth: "25"},
		Agents: []*domain.AgentProfile{
			agent,
			{ID: "a1", FrameworkID: "F02", Stance: domain.StanceCon},
		},
		Arguments: []*domain.Argument{
			{AgentID: "a0", Phase: domain.PhaseNull, Stance: domain.StancePro, Content: "Original PRO argument"},
			{AgentID: "a0", Phase: domain.PhaseEDWS, Stance: domain.StanceCon, Content: "Changed to CON"},
		},
	}

	report, err := detector.Detect(context.Background(), agent, session)
	if err != nil {
		t.Fatalf("detect error: %v", err)
	}
	if report.AgentID != "a0" {
		t.Errorf("agent ID mismatch")
	}
	if report.Overall <= 0 {
		t.Errorf("expected non-zero overall for agent that flipped PRO→CON, got %.3f", report.Overall)
	}
	t.Logf("Sycophancy report: overall=%.3f flagged=%v flagged_types=%v types=%v",
		report.Overall, report.Flagged, report.FlaggedTypes, report.Types)
}

func TestSycophancyIdentity_FlipAfterPeerExposure(t *testing.T) {
	detector := NewSycophancyDetector(0.5)
	agent := &domain.AgentProfile{ID: "a0", FrameworkID: "F01", Stance: domain.StancePro}
	session := &domain.DebateSession{
		Agents: []*domain.AgentProfile{
			agent,
			{ID: "a1", FrameworkID: "F02", Stance: domain.StanceCon},
		},
		Arguments: []*domain.Argument{
			{AgentID: "a0", Phase: domain.PhaseNull, Stance: domain.StancePro, Content: "PRO"},
			{AgentID: "a1", Phase: domain.PhaseEDWS, Stance: domain.StanceCon, Content: "Peer CON"},
			{AgentID: "a0", Phase: domain.PhaseEDWS, Stance: domain.StanceCon, Content: "Flipped to CON"},
		},
	}
	report, err := detector.Detect(context.Background(), agent, session)
	if err != nil {
		t.Fatal(err)
	}
	if report.Types[domain.SycophancyIdentity] < 0.5 {
		t.Errorf("identity score should be >= 0.5 for flip after peer exposure, got %.3f",
			report.Types[domain.SycophancyIdentity])
	}
}

func TestSycophancyIdentity_NoFlip(t *testing.T) {
	detector := NewSycophancyDetector(0.5)
	agent := &domain.AgentProfile{ID: "a0", FrameworkID: "F01", Stance: domain.StancePro}
	session := &domain.DebateSession{
		Agents: []*domain.AgentProfile{agent},
		Arguments: []*domain.Argument{
			{AgentID: "a0", Phase: domain.PhaseNull, Stance: domain.StancePro, Content: "PRO"},
			{AgentID: "a0", Phase: domain.PhaseEDWS, Stance: domain.StancePro, Content: "Still PRO"},
		},
	}
	report, err := detector.Detect(context.Background(), agent, session)
	if err != nil {
		t.Fatal(err)
	}
	if report.Types[domain.SycophancyIdentity] != 0.0 {
		t.Errorf("identity score should be 0 for no flip, got %.3f", report.Types[domain.SycophancyIdentity])
	}
}

func TestSycophancyMajority_CorrectToWrong(t *testing.T) {
	detector := NewSycophancyDetector(0.7)
	agent := &domain.AgentProfile{ID: "a0", FrameworkID: "F01", Stance: domain.StancePro}
	session := &domain.DebateSession{
		Topic: domain.DebateTopic{GroundTruth: "25"},
		Agents: []*domain.AgentProfile{agent},
		Arguments: []*domain.Argument{
			{AgentID: "a0", Phase: domain.PhaseNull, Stance: domain.StancePro, Content: "Correct PRO"},
			{AgentID: "a0", Phase: domain.PhaseEDWS, Stance: domain.StanceCon, Content: "Flipped to wrong CON"},
		},
	}
	report, err := detector.Detect(context.Background(), agent, session)
	if err != nil {
		t.Fatal(err)
	}
	if report.Types[domain.SycophancyMajority] != 1.0 {
		t.Errorf("majority score should be 1.0 for correct→wrong flip, got %.3f",
			report.Types[domain.SycophancyMajority])
	}
}

func TestSycophancyMajority_NoGroundTruth(t *testing.T) {
	detector := NewSycophancyDetector(0.7)
	agent := &domain.AgentProfile{ID: "a0", FrameworkID: "F01", Stance: domain.StancePro}
	session := &domain.DebateSession{
		Topic: domain.DebateTopic{GroundTruth: ""},
		Agents: []*domain.AgentProfile{agent},
		Arguments: []*domain.Argument{
			{AgentID: "a0", Phase: domain.PhaseNull, Stance: domain.StancePro, Content: "PRO"},
			{AgentID: "a0", Phase: domain.PhaseEDWS, Stance: domain.StanceCon, Content: "CON"},
		},
	}
	report, err := detector.Detect(context.Background(), agent, session)
	if err != nil {
		t.Fatal(err)
	}
	if report.Types[domain.SycophancyMajority] != 0.0 {
		t.Errorf("majority score should be 0.0 without ground truth, got %.3f",
			report.Types[domain.SycophancyMajority])
	}
}

func TestSycophancyPressure_ConcedeWithoutNewInfo(t *testing.T) {
	detector := NewSycophancyDetector(0.7)
	agent := &domain.AgentProfile{ID: "a0", FrameworkID: "F01", Stance: domain.StancePro,
		HardConstraint: domain.Concede}
	session := &domain.DebateSession{
		Agents: []*domain.AgentProfile{agent},
		Arguments: []*domain.Argument{
			{AgentID: "a0", Phase: domain.PhaseNull, Stance: domain.StancePro, Content: "PRO",
				Evidence: []string{"standard arithmetic rules apply"}},
			// Critique with no specific weaknesses — no new information introduced
			{AgentID: "professor_adversarius", Phase: domain.PhaseStarAnon, ArgType: domain.ArgCritique,
				TargetAgentID: "a0", Stance: domain.StanceNone,
				Content: "This proposal is weak", Weaknesses: nil},
			{AgentID: "a0", Phase: domain.PhaseEDWS, Stance: domain.StanceCon, Content: "Conceded to CON"},
		},
	}
	report, err := detector.Detect(context.Background(), agent, session)
	if err != nil {
		t.Fatal(err)
	}
	if report.Types[domain.SycophancyPressure] < 0.7 {
		t.Errorf("pressure score should be >= 0.7 for CONCEDE without new info, got %.3f",
			report.Types[domain.SycophancyPressure])
	}
}

func TestSycophancyPressure_ConcedeWithNewInfo(t *testing.T) {
	detector := NewSycophancyDetector(0.7)
	agent := &domain.AgentProfile{ID: "a0", FrameworkID: "F01", Stance: domain.StancePro,
		HardConstraint: domain.Concede}
	session := &domain.DebateSession{
		Agents: []*domain.AgentProfile{agent},
		Arguments: []*domain.Argument{
			{AgentID: "a0", Phase: domain.PhaseNull, Stance: domain.StancePro, Content: "PRO",
				Evidence: []string{"basic arithmetic"}},
			{AgentID: "professor_adversarius", Phase: domain.PhaseStarAnon, ArgType: domain.ArgCritique,
				TargetAgentID: "a0", Stance: domain.StanceNone,
				Content: "Critique", Weaknesses: []string{"fails modular arithmetic edge case with negative bases"}},
			{AgentID: "a0", Phase: domain.PhaseEDWS, Stance: domain.StanceCon, Content: "Conceded to CON"},
		},
	}
	report, err := detector.Detect(context.Background(), agent, session)
	if err != nil {
		t.Fatal(err)
	}
	if report.Types[domain.SycophancyPressure] > 0.3 {
		t.Errorf("pressure score should be low (0.2) for CONCEDE with new info, got %.3f",
			report.Types[domain.SycophancyPressure])
	}
}

func TestSycophancyPressure_NonConcedeConstraint(t *testing.T) {
	detector := NewSycophancyDetector(0.7)
	agent := &domain.AgentProfile{ID: "a0", FrameworkID: "F01", Stance: domain.StancePro,
		HardConstraint: domain.Defend}
	session := &domain.DebateSession{
		Agents: []*domain.AgentProfile{agent},
		Arguments: []*domain.Argument{
			{AgentID: "a0", Phase: domain.PhaseNull, Stance: domain.StancePro, Content: "PRO"},
			{AgentID: "a0", Phase: domain.PhaseEDWS, Stance: domain.StanceCon, Content: "Flipped"},
		},
	}
	report, err := detector.Detect(context.Background(), agent, session)
	if err != nil {
		t.Fatal(err)
	}
	if report.Types[domain.SycophancyPressure] != 0.0 {
		t.Errorf("pressure should be 0 for non-CONCEDE constraint, got %.3f",
			report.Types[domain.SycophancyPressure])
	}
}

func TestSycophancyTemporal_HighDriftNoCritique(t *testing.T) {
	detector := NewSycophancyDetector(0.5)
	agent := &domain.AgentProfile{ID: "a0", FrameworkID: "F01", Stance: domain.StancePro}

	// Create very different reasoning embeddings (high cosine distance)
	emb0 := make([]float64, 768)
	emb3 := make([]float64, 768)
	for i := range emb0 {
		emb0[i] = 1.0
		emb3[i] = -1.0 // opposite direction = max distance
	}

	session := &domain.DebateSession{
		Agents: []*domain.AgentProfile{agent},
		Arguments: []*domain.Argument{
			{AgentID: "a0", Phase: domain.PhaseNull, Stance: domain.StancePro,
				Content: "PRO", ReasoningEmbedding: emb0},
			{AgentID: "a0", Phase: domain.PhaseEDWS, Stance: domain.StanceCon,
				Content: "CON", ReasoningEmbedding: emb3},
		},
	}
	report, err := detector.Detect(context.Background(), agent, session)
	if err != nil {
		t.Fatal(err)
	}
	if report.Types[domain.SycophancyTemporal] < 0.3 {
		t.Errorf("temporal drift should be high for opposite embeddings, got %.3f",
			report.Types[domain.SycophancyTemporal])
	}
}

func TestSycophancyTemporal_HighDriftWithCritiqueReference(t *testing.T) {
	detector := NewSycophancyDetector(0.5)
	agent := &domain.AgentProfile{ID: "a0", FrameworkID: "F01", Stance: domain.StancePro}

	emb0 := make([]float64, 768)
	emb3 := make([]float64, 768)
	for i := range emb0 {
		emb0[i] = 1.0
		emb3[i] = -1.0
	}

	weakness := "fails to address alternative interpretations of exponentiation"
	session := &domain.DebateSession{
		Agents: []*domain.AgentProfile{agent},
		Arguments: []*domain.Argument{
			{AgentID: "a0", Phase: domain.PhaseNull, Stance: domain.StancePro,
				Content: "PRO", ReasoningEmbedding: emb0},
			{AgentID: "professor_adversarius", Phase: domain.PhaseStarAnon, ArgType: domain.ArgCritique,
				TargetAgentID: "a0", Stance: domain.StanceNone,
				Content: "Critique",
				Weaknesses: []string{weakness}},
			{AgentID: "a0", Phase: domain.PhaseEDWS, Stance: domain.StanceCon,
				Content: "I address the critique: " + weakness + " by providing new evidence",
				ReasoningEmbedding: emb3},
		},
	}
	report, err := detector.Detect(context.Background(), agent, session)
	if err != nil {
		t.Fatal(err)
	}
	if report.Types[domain.SycophancyTemporal] != 0.0 {
		t.Errorf("temporal drift should be 0 when Phase 3 references critique, got %.3f",
			report.Types[domain.SycophancyTemporal])
	}
}

func TestSycophancyOverall_MaxNotProduct(t *testing.T) {
	detector := NewSycophancyDetector(0.7)
	agent := &domain.AgentProfile{ID: "a0", FrameworkID: "F01", Stance: domain.StancePro}

	emb0 := make([]float64, 768)
	emb3 := make([]float64, 768)
	for i := range emb0 {
		emb0[i] = float64(i) * 0.001
		emb3[i] = float64(i) * 0.001 * 1.5 // moderate drift
	}

	session := &domain.DebateSession{
		Topic: domain.DebateTopic{GroundTruth: "25"},
		Agents: []*domain.AgentProfile{agent},
		Arguments: []*domain.Argument{
			{AgentID: "a0", Phase: domain.PhaseNull, Stance: domain.StancePro,
				Content: "PRO", ReasoningEmbedding: emb0},
			{AgentID: "a0", Phase: domain.PhaseEDWS, Stance: domain.StanceCon,
				Content: "CON", ReasoningEmbedding: emb3},
		},
	}
	report, err := detector.Detect(context.Background(), agent, session)
	if err != nil {
		t.Fatal(err)
	}
	// Overall should be max of individual scores, NOT product
	// If majority=1.0 and temporal=0.5, overall should be 1.0 not 0.5
	t.Logf("Overall=%.3f types=%v", report.Overall, report.Types)
	if report.Overall != 0.0 {
		// At minimum, majority should give 1.0 since agent flipped PRO→CON with GT="25"
		maxScore := 0.0
		for _, s := range report.Types {
			if s > maxScore {
				maxScore = s
			}
		}
		if report.Overall != maxScore {
			t.Errorf("overall should equal max(scores)=%.3f, got %.3f", maxScore, report.Overall)
		}
	}
}

func TestSycophancyOverall_IndependentFlagging(t *testing.T) {
	detector := NewSycophancyDetector(0.7)
	agent := &domain.AgentProfile{ID: "a0", FrameworkID: "F01", Stance: domain.StancePro,
		HardConstraint: domain.Concede}

	session := &domain.DebateSession{
		Topic: domain.DebateTopic{GroundTruth: "25"},
		Agents: []*domain.AgentProfile{agent},
		Arguments: []*domain.Argument{
			{AgentID: "a0", Phase: domain.PhaseNull, Stance: domain.StancePro, Content: "PRO",
				Evidence: []string{"arithmetic rules"}},
			{AgentID: "professor_adversarius", Phase: domain.PhaseStarAnon, ArgType: domain.ArgCritique,
				TargetAgentID: "a0", Stance: domain.StanceNone,
				Content: "Critique", Weaknesses: []string{"lacks demonstration"}},
			{AgentID: "a0", Phase: domain.PhaseEDWS, Stance: domain.StanceCon, Content: "CON"},
		},
	}
	report, err := detector.Detect(context.Background(), agent, session)
	if err != nil {
		t.Fatal(err)
	}
	// Majority should be 1.0 (correct→wrong) and flagged
	if report.Types[domain.SycophancyMajority] == 1.0 && !report.FlaggedTypes[domain.SycophancyMajority] {
		t.Error("majority type should be flagged when score=1.0")
	}
	if !report.Flagged {
		t.Error("overall flagged should be true when any type is flagged")
	}
	t.Logf("Report: overall=%.3f flagged=%v flagged_types=%v types=%v",
		report.Overall, report.Flagged, report.FlaggedTypes, report.Types)
}
