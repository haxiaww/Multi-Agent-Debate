package framework

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/Ripefog/EpiDebate/internal/domain"
)

//go:embed all:analytical all:subversive all:generative
var staticFS embed.FS

// Registry manages all cognitive frameworks.
type Registry struct {
	mu         sync.RWMutex
	frameworks map[string]domain.Framework
}

func NewRegistry() *Registry {
	return &Registry{
		frameworks: make(map[string]domain.Framework),
	}
}

func (r *Registry) Register(f domain.Framework) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.frameworks[f.ID()] = f
}

func (r *Registry) Get(id string) (domain.Framework, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	f, ok := r.frameworks[id]
	return f, ok
}

func (r *Registry) All() []domain.Framework {
	r.mu.RLock()
	defer r.mu.RUnlock()
	result := make([]domain.Framework, 0, len(r.frameworks))
	for _, f := range r.frameworks {
		result = append(result, f)
	}
	return result
}

func (r *Registry) ByCategory(category string) []domain.Framework {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var result []domain.Framework
	for _, f := range r.frameworks {
		if f.Category() == category {
			result = append(result, f)
		}
	}
	return result
}

// RegisterAll registers all 17 built-in frameworks per Proposal Section 4.3.
func RegisterAll(r *Registry) {
	// Analytical (F01-F08)
	mustRegister(r, NewCriticalThinking())   // F01
	mustRegister(r, NewDesignThinking())     // F02
	mustRegister(r, NewSixThinkingHats())    // F03
	mustRegister(r, NewSCAMPER())            // F04
	mustRegister(r, NewSystemsThinking())    // F05
	mustRegister(r, NewLateralThinking())    // F06
	mustRegister(r, NewFirstPrinciples())    // F07
	mustRegister(r, NewSWOTCross())          // F08

	// Subversive (F09-F12)
	mustRegister(r, NewInversion())          // F09
	mustRegister(r, NewBayesian())           // F10
	mustRegister(r, NewPreMortem())          // F11
	mustRegister(r, NewDevilsAdvocate())     // F12

	// Generative (F13-F17)
	mustRegister(r, NewSocratic())           // F13
	mustRegister(r, NewAnalogical())         // F14
	mustRegister(r, NewScenarioPlanning())   // F15
	mustRegister(r, NewRootCauseAnalysis())  // F16
	mustRegister(r, NewTheoryOfConstraints()) // F17
}

func mustRegister(r *Registry, f domain.Framework) {
	r.Register(f)
}

// baseFramework provides common fields for all frameworks.
type baseFramework struct {
	id                  string
	name                string
	category            string
	epistemicConstraint string
}

func (b *baseFramework) ID() string                  { return b.id }
func (b *baseFramework) Name() string                { return b.name }
func (b *baseFramework) Category() string            { return b.category }
func (b *baseFramework) EpistemicConstraint() string { return b.epistemicConstraint }

// folderNameMap maps framework IDs to their directory names.
// This avoids fragile path construction from framework names.
var folderNameMap = map[string]string{
	"F01": "F01_CriticalThinking",
	"F02": "F02_DesignThinking",
	"F03": "F03_SixThinkingHats",
	"F04": "F04_SCAMPER",
	"F05": "F05_SystemsThinking",
	"F06": "F06_LateralThinking",
	"F07": "F07_FirstPrinciples",
	"F08": "F08_SWOTC_ross",
	"F09": "F09_Inversion",
	"F10": "F10_Bayesian",
	"F11": "F11_PreMortem",
	"F12": "F12_DevilsAdvocate",
	"F13": "F13_Socratic",
	"F14": "F14_Analogical",
	"F15": "F15_ScenarioPlanning",
	"F16": "F16_RootCauseAnalysis",
	"F17": "F17_TheoryOfConstraints",
}

// loadPrompt retrieves the prompt content from disk (dev) or embedded FS (prod).
func (b *baseFramework) loadPrompt() string {
	folderName, ok := folderNameMap[b.id]
	if !ok {
		return fmt.Sprintf("Error: unknown framework ID %s", b.id)
	}

	relPath := fmt.Sprintf("%s/%s/prompt.md", b.category, folderName)

	// 1. Try reading from disk if APP_ENV=dev
	if os.Getenv("APP_ENV") == "dev" {
		diskPath := filepath.Join("internal", "framework", relPath)
		if data, err := os.ReadFile(diskPath); err == nil {
			return string(data)
		}
	}

	// 2. Fallback to embedded FS
	data, err := staticFS.ReadFile(relPath)
	if err != nil {
		return fmt.Sprintf("Error loading prompt for %s: %v", b.id, err)
	}
	return string(data)
}

// buildPrompt constructs the full prompt for the LLM.
func buildPrompt(f domain.Framework, ctx domain.FrameworkContext) string {
	base, ok := f.(interface{ loadPrompt() string })
	systemPrompt := ""
	if ok {
		systemPrompt = base.loadPrompt()
	}

	anonymize := ctx.Phase == domain.PhaseStarAnon
	visibleArgs := formatVisibleArgs(ctx.Arguments, ctx.Agent.ID, anonymize)

	prompt := fmt.Sprintf(`%s

DEBATE TOPIC: %s
YOUR STANCE: %s
PHASE: %s | ROUND: %d

VISIBLE ARGUMENTS FROM OTHER AGENTS:
%s

YOUR PREVIOUS ARGUMENTS:
%s

Respond with your argument in JSON format:
{"content": "...", "stance": "PRO|CON|NEUTRAL", "evidence": ["..."], "confidence": 0.0-1.0}`,
		systemPrompt,
		ctx.Topic.Question,
		ctx.Agent.Stance,
		ctx.Phase.String(),
		ctx.Round,
		visibleArgs,
		formatOwnArgs(ctx.History),
	)

	return prompt
}

func formatVisibleArgs(args []*domain.Argument, agentID string, anonymize bool) string {
	if len(args) == 0 {
		return "(No visible arguments yet)"
	}
	result := ""
	for i, arg := range args {
		speaker := arg.AgentID
		if anonymize {
			speaker = fmt.Sprintf("Agent_%c", 'A'+i)
		}
		result += fmt.Sprintf("- [%s] %s: %s\n", arg.Stance, speaker, arg.Content)
	}
	return result
}

func formatOwnArgs(history []*domain.Argument) string {
	if len(history) == 0 {
		return "(No previous arguments)"
	}
	result := ""
	for _, arg := range history {
		result += fmt.Sprintf("- [%s] %s\n", arg.Stance, arg.Content)
	}
	return result
}
