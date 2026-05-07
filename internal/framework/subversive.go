package framework

import "github.com/Ripefog/EpiDebate/internal/domain"

// ============================================================
// Subversive Frameworks (F09-F12)
// Per Proposal Section 4.3: Nhóm Subversive
// ============================================================

// F09 — Inversion
type Inversion struct{ baseFramework }

func NewInversion() *Inversion {
	return &Inversion{baseFramework{
		id:                  "F09",
		name:                "Inversion",
		category:            "subversive",
		epistemicConstraint: "Must begin by listing all failure modes, then invert into success condition.",
	}}
}

func (f *Inversion) GeneratePrompt(ctx domain.FrameworkContext) (string, error) {
	return buildPrompt(f, ctx), nil
}

func (f *Inversion) ParseResponse(raw string) (*domain.FrameworkResponse, error) {
	return parseJSONResponse(raw)
}

// F10 — Bayesian
type Bayesian struct{ baseFramework }

func NewBayesian() *Bayesian {
	return &Bayesian{baseFramework{
		id:                  "F10",
		name:                "Bayesian",
		category:            "subversive",
		epistemicConstraint: "Must assign specific numerical probabilities (e.g., P(X) = 0.35).",
	}}
}

func (f *Bayesian) GeneratePrompt(ctx domain.FrameworkContext) (string, error) {
	return buildPrompt(f, ctx), nil
}

func (f *Bayesian) ParseResponse(raw string) (*domain.FrameworkResponse, error) {
	return parseJSONResponse(raw)
}

// F11 — Pre-Mortem
type PreMortem struct{ baseFramework }

func NewPreMortem() *PreMortem {
	return &PreMortem{baseFramework{
		id:                  "F11",
		name:                "Pre-Mortem",
		category:            "subversive",
		epistemicConstraint: "Must assume failure has ALREADY occurred and trace backward.",
	}}
}

func (f *PreMortem) GeneratePrompt(ctx domain.FrameworkContext) (string, error) {
	return buildPrompt(f, ctx), nil
}

func (f *PreMortem) ParseResponse(raw string) (*domain.FrameworkResponse, error) {
	return parseJSONResponse(raw)
}

// F12 — Devil's Advocate
type DevilsAdvocate struct{ baseFramework }

func NewDevilsAdvocate() *DevilsAdvocate {
	return &DevilsAdvocate{baseFramework{
		id:                  "F12",
		name:                "Devil's Advocate",
		category:            "subversive",
		epistemicConstraint: "Must argue the strongest case AGAINST any proposal, steel-man opposition.",
	}}
}

func (f *DevilsAdvocate) GeneratePrompt(ctx domain.FrameworkContext) (string, error) {
	return buildPrompt(f, ctx), nil
}

func (f *DevilsAdvocate) ParseResponse(raw string) (*domain.FrameworkResponse, error) {
	return parseJSONResponse(raw)
}
