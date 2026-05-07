package framework

import "github.com/Ripefog/EpiDebate/internal/domain"

// ============================================================
// Generative Frameworks (F13-F17)
// Per Proposal Section 4.3: Nhóm Generative
// ============================================================

// F13 — Socratic
type Socratic struct{ baseFramework }

func NewSocratic() *Socratic {
	return &Socratic{baseFramework{
		id:                  "F13",
		name:                "Socratic",
		category:            "generative",
		epistemicConstraint: "Must expose hidden assumptions melalui chuỗi câu hỏi.",
	}}
}

func (f *Socratic) GeneratePrompt(ctx domain.FrameworkContext) (string, error) {
	return buildPrompt(f, ctx), nil
}

func (f *Socratic) ParseResponse(raw string) (*domain.FrameworkResponse, error) {
	return parseJSONResponse(raw)
}

// F14 — Analogical
type Analogical struct{ baseFramework }

func NewAnalogical() *Analogical {
	return &Analogical{baseFramework{
		id:                  "F14",
		name:                "Analogical",
		category:            "generative",
		epistemicConstraint: "Must find a structural analog từ domain khác.",
	}}
}

func (f *Analogical) GeneratePrompt(ctx domain.FrameworkContext) (string, error) {
	return buildPrompt(f, ctx), nil
}

func (f *Analogical) ParseResponse(raw string) (*domain.FrameworkResponse, error) {
	return parseJSONResponse(raw)
}

// F15 — Scenario Planning
type ScenarioPlanning struct{ baseFramework }

func NewScenarioPlanning() *ScenarioPlanning {
	return &ScenarioPlanning{baseFramework{
		id:                  "F15",
		name:                "Scenario Planning",
		category:            "generative",
		epistemicConstraint: "Must create a 2×2 scenario matrix (uncertainty × impact).",
	}}
}

func (f *ScenarioPlanning) GeneratePrompt(ctx domain.FrameworkContext) (string, error) {
	return buildPrompt(f, ctx), nil
}

func (f *ScenarioPlanning) ParseResponse(raw string) (*domain.FrameworkResponse, error) {
	return parseJSONResponse(raw)
}

// F16 — Root Cause Analysis
type RootCauseAnalysis struct{ baseFramework }

func NewRootCauseAnalysis() *RootCauseAnalysis {
	return &RootCauseAnalysis{baseFramework{
		id:                  "F16",
		name:                "Root Cause Analysis",
		category:            "generative",
		epistemicConstraint: "Must trace every issue to ROOT cause using Five Whys + Fishbone.",
	}}
}

func (f *RootCauseAnalysis) GeneratePrompt(ctx domain.FrameworkContext) (string, error) {
	return buildPrompt(f, ctx), nil
}

func (f *RootCauseAnalysis) ParseResponse(raw string) (*domain.FrameworkResponse, error) {
	return parseJSONResponse(raw)
}

// F17 — Theory of Constraints
type TheoryOfConstraints struct{ baseFramework }

func NewTheoryOfConstraints() *TheoryOfConstraints {
	return &TheoryOfConstraints{baseFramework{
		id:                  "F17",
		name:                "Theory of Constraints",
		category:            "generative",
		epistemicConstraint: "Must identify the single most limiting constraint (bottleneck) with precision.",
	}}
}

func (f *TheoryOfConstraints) GeneratePrompt(ctx domain.FrameworkContext) (string, error) {
	return buildPrompt(f, ctx), nil
}

func (f *TheoryOfConstraints) ParseResponse(raw string) (*domain.FrameworkResponse, error) {
	return parseJSONResponse(raw)
}
