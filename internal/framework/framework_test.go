package framework

import (
	"strings"
	"testing"

	"github.com/Ripefog/EpiDebate/internal/domain"
)

func TestAllFrameworksLoadPrompts(t *testing.T) {
	r := NewRegistry()
	RegisterAll(r)

	fws := r.All()
	if len(fws) != 17 {
		t.Fatalf("expected 17 frameworks, got %d", len(fws))
	}

	for _, fw := range fws {
		base, ok := fw.(interface{ loadPrompt() string })
		if !ok {
			t.Errorf("framework %s does not implement loadPrompt", fw.ID())
			continue
		}
		prompt := base.loadPrompt()
		if strings.HasPrefix(prompt, "Error") {
			t.Errorf("framework %s (%s): prompt loading failed: %s", fw.ID(), fw.Name(), prompt)
		}
		if len(prompt) < 50 {
			t.Errorf("framework %s (%s): prompt too short (%d chars), may be incomplete", fw.ID(), fw.Name(), len(prompt))
		}
		t.Logf("  %s (%s): %d chars ✓", fw.ID(), fw.Name(), len(prompt))
	}
}

func TestFrameworkRegistration(t *testing.T) {
	r := NewRegistry()
	RegisterAll(r)

	expectedIDs := []string{
		"F01", "F02", "F03", "F04", "F05", "F06", "F07", "F08",
		"F09", "F10", "F11", "F12",
		"F13", "F14", "F15", "F16", "F17",
	}

	for _, id := range expectedIDs {
		fw, ok := r.Get(id)
		if !ok {
			t.Errorf("framework %s not registered", id)
			continue
		}
		if fw.ID() != id {
			t.Errorf("expected ID %s, got %s", id, fw.ID())
		}
		if fw.Name() == "" {
			t.Errorf("framework %s has empty name", id)
		}
		if fw.EpistemicConstraint() == "" {
			t.Errorf("framework %s has empty epistemic constraint", id)
		}
	}
}

func TestFrameworkCategories(t *testing.T) {
	r := NewRegistry()
	RegisterAll(r)

	analytical := r.ByCategory("analytical")
	if len(analytical) != 8 {
		t.Errorf("expected 8 analytical frameworks, got %d", len(analytical))
	}

	subversive := r.ByCategory("subversive")
	if len(subversive) != 4 {
		t.Errorf("expected 4 subversive frameworks, got %d", len(subversive))
	}

	generative := r.ByCategory("generative")
	if len(generative) != 5 {
		t.Errorf("expected 5 generative frameworks, got %d", len(generative))
	}
}

func TestFrameworkGeneratePrompt(t *testing.T) {
	r := NewRegistry()
	RegisterAll(r)

	fws := r.All()
	topic := domain.DebateTopic{
		ID:       "test_1",
		Question: "Is artificial general intelligence achievable by 2030?",
		Domain:   "AI",
	}

	for _, fw := range fws {
		ctx := domain.FrameworkContext{
			Topic: topic,
			Agent: &domain.AgentProfile{
				ID:          "test_agent",
				FrameworkID: fw.ID(),
				Stance:      domain.StancePro,
			},
			Phase: domain.PhaseNull,
			Round: 1,
		}

		prompt, err := fw.GeneratePrompt(ctx)
		if err != nil {
			t.Errorf("framework %s GeneratePrompt error: %v", fw.ID(), err)
			continue
		}
		if len(prompt) < 100 {
			t.Errorf("framework %s prompt too short: %d chars", fw.ID(), len(prompt))
		}
		if !strings.Contains(prompt, topic.Question) {
			t.Errorf("framework %s prompt doesn't contain topic question", fw.ID())
		}
	}
}

func TestParseJSONResponse(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantErr  bool
		content  string
		stance   domain.Stance
	}{
		{
			name:    "valid JSON",
			input:   `{"content": "Test argument", "stance": "PRO", "evidence": ["e1"], "confidence": 0.9}`,
			wantErr: false,
			content: "Test argument",
			stance:  domain.StancePro,
		},
		{
			name:    "JSON in markdown code block",
			input:   "```json\n{\"content\": \"Test\", \"stance\": \"CON\", \"evidence\": [], \"confidence\": 0.5}\n```",
			wantErr: false,
			content: "Test",
			stance:  domain.StanceCon,
		},
		{
			name:    "JSON with extra text",
			input:   "Here is my response:\n{\"content\": \"Analysis\", \"stance\": \"NEUTRAL\", \"evidence\": [], \"confidence\": 0.7}\nHope this helps!",
			wantErr: false,
			content: "Analysis",
			stance:  domain.StanceNeut,
		},
		{
			name:    "invalid JSON falls back to content",
			input:   "This is not JSON at all",
			wantErr: false, // parseJSONResponse returns fallback, not error
			content: "This is not JSON at all",
			stance:  domain.StanceNeut,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, err := parseJSONResponse(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Error("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if resp.Content != tt.content {
				t.Errorf("content: got %q, want %q", resp.Content, tt.content)
			}
			if resp.Stance != tt.stance {
				t.Errorf("stance: got %q, want %q", resp.Stance, tt.stance)
			}
		})
	}
}

func TestUniqueEpistemicConstraints(t *testing.T) {
	r := NewRegistry()
	RegisterAll(r)

	fws := r.All()
	constraints := make(map[string]string) // constraint → framework ID
	for _, fw := range fws {
		ec := fw.EpistemicConstraint()
		if prev, exists := constraints[ec]; exists {
			t.Errorf("duplicate epistemic constraint between %s and %s", prev, fw.ID())
		}
		constraints[ec] = fw.ID()
	}
}
