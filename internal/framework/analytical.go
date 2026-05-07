package framework

import "github.com/Ripefog/EpiDebate/internal/domain"

// ============================================================
// Analytical Frameworks (F01-F08)
// Per Proposal Section 4.3: Nhóm Analytical
// ============================================================

// F01 — Critical Thinking
type CriticalThinking struct{ baseFramework }

func NewCriticalThinking() *CriticalThinking {
	return &CriticalThinking{baseFramework{
		id:                  "F01",
		name:                "Critical Thinking",
		category:            "analytical",
		epistemicConstraint: "Must identify and test every hidden assumption before accepting any claim.",
	}}
}

func (f *CriticalThinking) GeneratePrompt(ctx domain.FrameworkContext) (string, error) {
	return buildPrompt(f, ctx), nil
}

func (f *CriticalThinking) ParseResponse(raw string) (*domain.FrameworkResponse, error) {
	return parseJSONResponse(raw)
}

// F02 — Design Thinking
type DesignThinking struct{ baseFramework }

func NewDesignThinking() *DesignThinking {
	return &DesignThinking{baseFramework{
		id:                  "F02",
		name:                "Design Thinking",
		category:            "analytical",
		epistemicConstraint: "Must begin from user empathy and stakeholder needs, not from a proposed solution.",
	}}
}

func (f *DesignThinking) GeneratePrompt(ctx domain.FrameworkContext) (string, error) {
	return buildPrompt(f, ctx), nil
}

func (f *DesignThinking) ParseResponse(raw string) (*domain.FrameworkResponse, error) {
	return parseJSONResponse(raw)
}

// F03 — Six Thinking Hats
type SixThinkingHats struct{ baseFramework }

func NewSixThinkingHats() *SixThinkingHats {
	return &SixThinkingHats{baseFramework{
		id:                  "F03",
		name:                "Six Thinking Hats",
		category:            "analytical",
		epistemicConstraint: "Must completely separate six types of thinking (White, Red, Black, Yellow, Green, Blue).",
	}}
}

func (f *SixThinkingHats) GeneratePrompt(ctx domain.FrameworkContext) (string, error) {
	return buildPrompt(f, ctx), nil
}

func (f *SixThinkingHats) ParseResponse(raw string) (*domain.FrameworkResponse, error) {
	return parseJSONResponse(raw)
}

// F04 — SCAMPER
type SCAMPER struct{ baseFramework }

func NewSCAMPER() *SCAMPER {
	return &SCAMPER{baseFramework{
		id:                  "F04",
		name:                "SCAMPER",
		category:            "analytical",
		epistemicConstraint: "Must systematically apply all 7 transformations before proposing a solution.",
	}}
}

func (f *SCAMPER) GeneratePrompt(ctx domain.FrameworkContext) (string, error) {
	return buildPrompt(f, ctx), nil
}

func (f *SCAMPER) ParseResponse(raw string) (*domain.FrameworkResponse, error) {
	return parseJSONResponse(raw)
}

// F05 — Systems Thinking
type SystemsThinking struct{ baseFramework }

func NewSystemsThinking() *SystemsThinking {
	return &SystemsThinking{baseFramework{
		id:                  "F05",
		name:                "Systems Thinking",
		category:            "analytical",
		epistemicConstraint: "Must map stocks, flows, and feedback loops. No component in isolation.",
	}}
}

func (f *SystemsThinking) GeneratePrompt(ctx domain.FrameworkContext) (string, error) {
	return buildPrompt(f, ctx), nil
}

func (f *SystemsThinking) ParseResponse(raw string) (*domain.FrameworkResponse, error) {
	return parseJSONResponse(raw)
}

// F06 — Lateral Thinking
type LateralThinking struct{ baseFramework }

func NewLateralThinking() *LateralThinking {
	return &LateralThinking{baseFramework{
		id:                  "F06",
		name:                "Lateral Thinking",
		category:            "analytical",
		epistemicConstraint: "Must use random entry or provocation technique to escape conventional thinking.",
	}}
}

func (f *LateralThinking) GeneratePrompt(ctx domain.FrameworkContext) (string, error) {
	return buildPrompt(f, ctx), nil
}

func (f *LateralThinking) ParseResponse(raw string) (*domain.FrameworkResponse, error) {
	return parseJSONResponse(raw)
}

// F07 — First Principles
type FirstPrinciples struct{ baseFramework }

func NewFirstPrinciples() *FirstPrinciples {
	return &FirstPrinciples{baseFramework{
		id:                  "F07",
		name:                "First Principles",
		category:            "analytical",
		epistemicConstraint: "Must break down ALL assumptions and rebuild from fundamental axioms.",
	}}
}

func (f *FirstPrinciples) GeneratePrompt(ctx domain.FrameworkContext) (string, error) {
	return buildPrompt(f, ctx), nil
}

func (f *FirstPrinciples) ParseResponse(raw string) (*domain.FrameworkResponse, error) {
	return parseJSONResponse(raw)
}

// F08 — SWOT + Cross
type SWOTCross struct{ baseFramework }

func NewSWOTCross() *SWOTCross {
	return &SWOTCross{baseFramework{
		id:                  "F08",
		name:                "SWOT + Cross",
		category:            "analytical",
		epistemicConstraint: "Must complete the full cross-analysis matrix (SO, WO, ST, WT).",
	}}
}

func (f *SWOTCross) GeneratePrompt(ctx domain.FrameworkContext) (string, error) {
	return buildPrompt(f, ctx), nil
}

func (f *SWOTCross) ParseResponse(raw string) (*domain.FrameworkResponse, error) {
	return parseJSONResponse(raw)
}
