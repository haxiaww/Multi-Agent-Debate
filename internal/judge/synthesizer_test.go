package judge

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Ripefog/EpiDebate/internal/domain"
)

// mockLLMClient captures the prompt sent to the LLM and returns a preset response.
type mockLLMClient struct {
	lastPrompt string
	response   string
}

func (m *mockLLMClient) Chat(_ context.Context, req *domain.ChatRequest) (*domain.ChatResponse, error) {
	m.lastPrompt = req.Messages[0].Content
	return &domain.ChatResponse{
		Choices: []domain.ChatChoice{
			{Message: domain.ChatMessage{Role: "assistant", Content: m.response}},
		},
	}, nil
}

// mockEQMScorer returns fixed EQM scores.
type mockEQMScorer struct{}

func (m *mockEQMScorer) Score(_ context.Context, _ *domain.Argument, _ []*domain.Argument) (*domain.EQMScore, error) {
	return &domain.EQMScore{Composite: 0.75, Qualified: true}, nil
}

func (m *mockEQMScorer) ScoreBatch(_ context.Context, args []*domain.Argument) ([]*domain.EQMScore, error) {
	scores := make([]*domain.EQMScore, len(args))
	for i := range scores {
		scores[i] = &domain.EQMScore{ArgumentID: args[i].ID, Composite: 0.75, Qualified: true}
	}
	return scores, nil
}

// buildTestSession creates a minimal debate session for testing.
func buildTestSession() *domain.DebateSession {
	return &domain.DebateSession{
		ID:   "test-session",
		Topic: domain.DebateTopic{
			ID:          "topic-1",
			Question:    "Is 25 the correct answer?",
			Domain:      "math",
			GroundTruth: "25",
		},
		Agents: []*domain.AgentProfile{
			{ID: "agent_0", Alias: "Agent_A", FrameworkID: "F01", Stance: domain.StancePro},
			{ID: "agent_1", Alias: "Agent_B", FrameworkID: "F07", Stance: domain.StanceCon},
			{ID: "agent_2", Alias: "Agent_C", FrameworkID: "F03", Stance: domain.StancePro},
		},
		Arguments: []*domain.Argument{
			{
				ID:      "arg_0",
				AgentID: "agent_0",
				Phase:   domain.PhaseNull,
				ArgType: domain.ArgProposal,
				Content: "The answer is 25 based on standard arithmetic",
				Stance:  domain.StancePro,
				Evidence: []string{"standard arithmetic rules apply"},
			},
			{
				ID:      "arg_1",
				AgentID: "agent_1",
				Phase:   domain.PhaseNull,
				ArgType: domain.ArgProposal,
				Content: "The answer is not 25 because of edge cases",
				Stance:  domain.StanceCon,
				Evidence: []string{"edge case analysis"},
			},
			{
				ID:      "arg_2",
				AgentID: "agent_2",
				Phase:   domain.PhaseNull,
				ArgType: domain.ArgProposal,
				Content: "Supporting that 25 is correct with additional proof",
				Stance:  domain.StancePro,
				Evidence: []string{"proof by induction"},
			},
		},
		EQMScores: []*domain.EQMScore{
			{ArgumentID: "arg_0", Composite: 0.85, Qualified: true},
			{ArgumentID: "arg_1", Composite: 0.60, Qualified: true}, // qualified for visibility test
			{ArgumentID: "arg_2", Composite: 0.72, Qualified: true},
		},
		StartTime: time.Now(),
	}
}

// --- Test 1: Judge sees FrameworkID in synthesis prompt ---

func TestBuildStructuredPrompt_ContainsFrameworkID(t *testing.T) {
	session := buildTestSession()
	synth := NewSynthesizer(&mockLLMClient{}, &mockEQMScorer{}, "test-model")

	qualified := synth.filterQualified(session.EQMScores, session.Arguments)
	prompt := synth.buildStructuredPrompt(session, qualified)

	// Verify FrameworkIDs appear in the prompt
	for _, fw := range []string{"F01", "F07", "F03"} {
		if !strings.Contains(prompt, fw) {
			t.Errorf("Judge prompt missing FrameworkID %q — Judge must see full framework identity", fw)
		}
	}

	// Verify agent aliases appear
	for _, alias := range []string{"Agent_A", "Agent_B", "Agent_C"} {
		if !strings.Contains(prompt, alias) {
			t.Errorf("Judge prompt missing alias %q", alias)
		}
	}

	// Verify agent IDs appear
	for _, id := range []string{"agent_0", "agent_1", "agent_2"} {
		if !strings.Contains(prompt, id) {
			t.Errorf("Judge prompt missing agent ID %q", id)
		}
	}

	// Verify EQM scores appear in the prompt
	if !strings.Contains(prompt, "EQM=") {
		t.Error("Judge prompt missing EQM scores — must show per-argument EQM for auditability")
	}

	// Verify phase section headers
	if !strings.Contains(prompt, "PHASE 0: Independent Proposals") {
		t.Error("Judge prompt missing Phase 0 section")
	}
}

// --- Test 2: formatArgWithIdentity includes all provenance fields ---

func TestFormatArgWithIdentity_FullProvenance(t *testing.T) {
	session := buildTestSession()

	agentLookup := make(map[string]*domain.AgentProfile)
	for _, a := range session.Agents {
		agentLookup[a.ID] = a
	}
	eqmLookup := make(map[string]float64)
	for _, s := range session.EQMScores {
		eqmLookup[s.ArgumentID] = s.Composite
	}

	arg := session.Arguments[0] // agent_0, F01, PRO, PhaseNull, proposal
	formatted := formatArgWithIdentity(arg, agentLookup, eqmLookup)

	// Must contain: Stance, AgentID, Alias, FrameworkID, Phase, ArgType, EQM
	checks := []struct{ label, substr string }{
		{"Stance", "[PRO]"},
		{"AgentID", "agent_0"},
		{"Alias", "Agent_A"},
		{"FrameworkID", "F01"},
		{"Phase", "Null"},
		{"ArgType", "proposal"},
		{"EQM", "EQM=0.85"},
	}
	for _, c := range checks {
		if !strings.Contains(formatted, c.substr) {
			t.Errorf("formatArgWithIdentity missing %s: expected %q in %q", c.label, c.substr, formatted)
		}
	}
}

// --- Test 3: EQM-based gating — high confidence but low EQM should fail gate ---

func TestParseStructuredVerdict_EQMGating(t *testing.T) {
	session := buildTestSession()
	synth := NewSynthesizer(&mockLLMClient{}, &mockEQMScorer{}, "test-model")

	// Build LLM response JSON: recommendation claims high confidence (0.95)
	// but source agent_1 has EQM=0.60 (below 0.7 threshold)
	llmJSON := map[string]any{
		"executive_summary": "Test summary",
		"core_recommendations": []map[string]any{
			{
				"claim":           "Claim backed by weak source",
				"confidence":      0.95, // LLM says high — but EQM gate is the official gate
				"evidence":        []string{"agent_1 argues edge cases"},
				"source_phase":    "Phase 0",
				"source_agent_ids": []string{"agent_1"},
			},
			{
				"claim":           "Claim backed by strong source",
				"confidence":      0.60, // LLM says low — but EQM gate passes
				"evidence":        []string{"agent_0 proves arithmetic"},
				"source_phase":    "Phase 0",
				"source_agent_ids": []string{"agent_0"},
			},
		},
		"confidence_map":   map[string]float64{"claim_1": 0.9},
		"dissenting_views": []any{},
		"conclusion":       "Test conclusion",
		"answer":           "25",
		"confidence":       0.85,
	}
	raw, _ := json.Marshal(llmJSON)

	qualified := synth.filterQualified(session.EQMScores, session.Arguments)
	eqmAvg := computeEQMAvg(session)

	verdict := synth.parseStructuredVerdict(string(raw), session, qualified, eqmAvg)

	if len(verdict.CoreRecommendations) != 2 {
		t.Fatalf("Expected 2 recommendations, got %d", len(verdict.CoreRecommendations))
	}

	// Rec 1: source agent_1 (EQM=0.60) — gate should FAIL
	rec1 := verdict.CoreRecommendations[0]
	if rec1.EQMGatePassed {
		t.Error("Rec 1 should FAIL EQM gate: source agent_1 has EQM=0.60 < 0.7, but gate passed")
	}
	if rec1.Confidence != 0.95 {
		t.Errorf("Rec 1 confidence should be preserved as informational: got %f, want 0.95", rec1.Confidence)
	}

	// Rec 2: source agent_0 (EQM=0.85) — gate should PASS
	rec2 := verdict.CoreRecommendations[1]
	if !rec2.EQMGatePassed {
		t.Error("Rec 2 should PASS EQM gate: source agent_0 has EQM=0.85 >= 0.7, but gate failed")
	}
}

// --- Test 4: Provenance preservation — source_arg_ids, source_framework_ids, source_eqm_scores ---

func TestParseStructuredVerdict_ProvenancePreservation(t *testing.T) {
	session := buildTestSession()
	synth := NewSynthesizer(&mockLLMClient{}, &mockEQMScorer{}, "test-model")

	llmJSON := map[string]any{
		"executive_summary": "Test summary",
		"core_recommendations": []map[string]any{
			{
				"claim":           "Arithmetic proof",
				"confidence":      0.9,
				"evidence":        []string{"agent_0 shows standard arithmetic"},
				"source_phase":    "Phase 0",
				"source_agent_ids": []string{"agent_0", "agent_2"},
			},
		},
		"confidence_map":   map[string]float64{},
		"dissenting_views": []any{},
		"conclusion":       "Done",
		"answer":           "25",
		"confidence":       0.85,
	}
	raw, _ := json.Marshal(llmJSON)

	qualified := synth.filterQualified(session.EQMScores, session.Arguments)
	eqmAvg := computeEQMAvg(session)

	verdict := synth.parseStructuredVerdict(string(raw), session, qualified, eqmAvg)

	if len(verdict.CoreRecommendations) != 1 {
		t.Fatalf("Expected 1 recommendation, got %d", len(verdict.CoreRecommendations))
	}

	rec := verdict.CoreRecommendations[0]

	// Source arg IDs should be populated
	if len(rec.SourceArgIDs) == 0 {
		t.Error("SourceArgIDs should be populated from agent_0 and agent_2")
	}

	// Source framework IDs should be populated (F01, F03)
	for _, fwID := range []string{"F01", "F03"} {
		found := false
		for _, id := range rec.SourceFrameworkIDs {
			if id == fwID {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("SourceFrameworkIDs missing %q, got %v", fwID, rec.SourceFrameworkIDs)
		}
	}

	// Source EQM scores should be populated (0.85, 0.72)
	if len(rec.SourceEQMScores) != 2 {
		t.Errorf("Expected 2 source EQM scores, got %d: %v", len(rec.SourceEQMScores), rec.SourceEQMScores)
	}

	// EQM gate should pass (max of 0.85, 0.72 >= 0.7)
	if !rec.EQMGatePassed {
		t.Error("EQM gate should pass: max(0.85, 0.72) = 0.85 >= 0.7")
	}
}

// --- Test 5: resolveSources maps agent IDs to arguments correctly ---

func TestResolveSources(t *testing.T) {
	session := buildTestSession()

	agentLookup := make(map[string]*domain.AgentProfile)
	for _, a := range session.Agents {
		agentLookup[a.ID] = a
	}
	eqmLookup := make(map[string]float64)
	for _, s := range session.EQMScores {
		eqmLookup[s.ArgumentID] = s.Composite
	}

	argIDs, fwIDs, eqmScores := resolveSources(
		[]string{"agent_0", "agent_2"},
		[]string{},
		session.Arguments,
		agentLookup,
		eqmLookup,
	)

	// Should find arg_0 and arg_2
	if len(argIDs) != 2 {
		t.Errorf("Expected 2 arg IDs, got %d: %v", len(argIDs), argIDs)
	}

	// Framework IDs should be F01 and F03
	fwSet := make(map[string]bool)
	for _, fw := range fwIDs {
		fwSet[fw] = true
	}
	if !fwSet["F01"] || !fwSet["F03"] {
		t.Errorf("Expected F01 and F03, got %v", fwIDs)
	}

	// EQM scores should include 0.85 and 0.72
	eqmSet := make(map[float64]bool)
	for _, s := range eqmScores {
		eqmSet[s] = true
	}
	if !eqmSet[0.85] || !eqmSet[0.72] {
		t.Errorf("Expected EQM scores [0.85, 0.72], got %v", eqmScores)
	}
}

// --- Test 6: Fallback verdict when JSON parsing fails ---

func TestBuildFallbackVerdict(t *testing.T) {
	session := buildTestSession()
	synth := NewSynthesizer(&mockLLMClient{}, &mockEQMScorer{}, "test-model")

	qualified := session.Arguments
	eqmAvg := computeEQMAvg(session)

	verdict := synth.buildFallbackVerdict("Some raw text\nCONCLUSION: Test conclusion\nMore text", qualified, eqmAvg)

	if verdict.Conclusion != "Test conclusion" {
		t.Errorf("Fallback verdict conclusion: got %q, want %q", verdict.Conclusion, "Test conclusion")
	}
	if verdict.EQMAverage != eqmAvg {
		t.Errorf("Fallback EQM average: got %f, want %f", verdict.EQMAverage, eqmAvg)
	}
	if len(verdict.SourceArgs) != len(qualified) {
		t.Errorf("Fallback source args: got %d, want %d", len(verdict.SourceArgs), len(qualified))
	}
}

// --- Test 7: Full Synthesize flow ---

func TestSynthesize_EndToEnd(t *testing.T) {
	session := buildTestSession()

	// Build LLM response that includes source_agent_ids
	llmResponse := map[string]any{
		"executive_summary": "The debate confirms 25 as the answer",
		"core_recommendations": []map[string]any{
			{
				"claim":           "25 is correct via standard arithmetic",
				"confidence":      0.92,
				"evidence":        []string{"agent_0 demonstrated standard arithmetic", "agent_2 provided proof by induction"},
				"source_phase":    "Phase 0",
				"source_agent_ids": []string{"agent_0", "agent_2"},
			},
		},
		"confidence_map": map[string]float64{"25 is correct": 0.92},
		"dissenting_views": []map[string]any{
			{"agent_id": "agent_1", "stance": "CON", "content": "Edge cases remain", "strength": 0.6},
		},
		"conclusion": "25 is the correct answer",
		"answer":     "25",
		"confidence": 0.88,
	}
	responseJSON, _ := json.Marshal(llmResponse)
	responseStr := fmt.Sprintf("```json\n%s\n```", string(responseJSON))

	mock := &mockLLMClient{response: responseStr}
	synth := NewSynthesizer(mock, &mockEQMScorer{}, "test-model")

	verdict, err := synth.Synthesize(context.Background(), session)
	if err != nil {
		t.Fatalf("Synthesize failed: %v", err)
	}

	// Verify the prompt sent to LLM contains FrameworkIDs
	for _, fw := range []string{"F01", "F07", "F03"} {
		if !strings.Contains(mock.lastPrompt, fw) {
			t.Errorf("LLM prompt missing FrameworkID %q", fw)
		}
	}

	// Verify verdict structure
	if verdict.Answer != "25" {
		t.Errorf("Verdict answer: got %q, want %q", verdict.Answer, "25")
	}

	if len(verdict.CoreRecommendations) != 1 {
		t.Fatalf("Expected 1 core recommendation, got %d", len(verdict.CoreRecommendations))
	}

	rec := verdict.CoreRecommendations[0]
	if !rec.EQMGatePassed {
		t.Error("EQM gate should pass for sources with EQM 0.85 and 0.72")
	}
	if len(rec.SourceArgIDs) == 0 {
		t.Error("Source arg IDs should be populated")
	}
	if len(rec.SourceFrameworkIDs) == 0 {
		t.Error("Source framework IDs should be populated")
	}

	// Verify dissenting view preserved
	if len(verdict.DissentingViews) != 1 {
		t.Errorf("Expected 1 dissenting view, got %d", len(verdict.DissentingViews))
	}

	// Verify EQM average
	expectedAvg := (0.85 + 0.60 + 0.72) / 3.0
	if verdict.EQMAverage < expectedAvg-0.01 || verdict.EQMAverage > expectedAvg+0.01 {
		t.Errorf("EQM average: got %f, want ~%f", verdict.EQMAverage, expectedAvg)
	}
}

// --- Test 8: extractJSON handles various formats ---

func TestExtractJSON(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "json code block",
			input: "```json\n{\"key\": \"value\"}\n```",
			want:  `{"key": "value"}`,
		},
		{
			name:  "plain code block",
			input: "```\n{\"key\": \"value\"}\n```",
			want:  `{"key": "value"}`,
		},
		{
			name:  "raw JSON",
			input: `{"key": "value"}`,
			want:  `{"key": "value"}`,
		},
		{
			name:  "JSON with surrounding text",
			input: "Here is the result:\n{\"key\": \"value\"}\nEnd of result",
			want:  `{"key": "value"}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := extractJSON(tt.input)
			if got != tt.want {
				t.Errorf("extractJSON(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

// --- Test 9: filterQualified only returns arguments passing EQM ---

func TestFilterQualified(t *testing.T) {
	// Build a session with mixed qualified/unqualified scores
	session := &domain.DebateSession{
		Arguments: []*domain.Argument{
			{ID: "arg_0", AgentID: "a0"},
			{ID: "arg_1", AgentID: "a1"},
			{ID: "arg_2", AgentID: "a2"},
		},
		EQMScores: []*domain.EQMScore{
			{ArgumentID: "arg_0", Composite: 0.85, Qualified: true},
			{ArgumentID: "arg_1", Composite: 0.60, Qualified: false},
			{ArgumentID: "arg_2", Composite: 0.72, Qualified: true},
		},
	}
	synth := NewSynthesizer(&mockLLMClient{}, &mockEQMScorer{}, "test-model")

	qualified := synth.filterQualified(session.EQMScores, session.Arguments)

	// Only arg_0 (0.85, qualified=true) and arg_2 (0.72, qualified=true) should pass
	if len(qualified) != 2 {
		t.Errorf("Expected 2 qualified args, got %d", len(qualified))
	}

	for _, arg := range qualified {
		if arg.ID == "arg_1" {
			t.Error("arg_1 should not be qualified (EQM=0.60)")
		}
	}
}
