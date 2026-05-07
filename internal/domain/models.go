package domain

import "time"

// DebatePhase represents the 5 phases of the debate topology.
type DebatePhase int

const (
	PhaseNull          DebatePhase = iota // Phase 0: Independent reasoning
	PhaseSparseRandom                     // Phase 1: Sparse random network
	PhaseStarAnon                         // Phase 2: Star topology + anonymous
	PhaseEDWS                             // Phase 3: Epistemic Distance-Weighted Sparse
	PhaseJudge                            // Phase 4: Judge synthesis
)

func (p DebatePhase) String() string {
	names := []string{"Null", "SparseRandom", "StarAnon", "EDWS", "Judge"}
	if int(p) < len(names) {
		return names[p]
	}
	return "Unknown"
}

// Stance represents an agent's position on the debate topic.
type Stance string

const (
	StancePro    Stance = "PRO"
	StanceCon    Stance = "CON"
	StanceNeut   Stance = "NEUTRAL"
	StanceNone   Stance = "NONE"
)

// HardConstraint for Phase 3 (Star+Anon).
type HardConstraint string

const (
	Defend HardConstraint = "DEFEND"
	Revise HardConstraint = "REVISE"
	Concede HardConstraint = "CONCEDE"
)

// AgentProfile holds the identity and state of a debate agent.
type AgentProfile struct {
	ID               string            `json:"id"`
	Alias            string            `json:"alias"`           // Anonymous alias for Phase 2
	FrameworkID      string            `json:"framework_id"`    // e.g. "F01", "F07"
	Stance           Stance            `json:"stance"`
	BeliefState      []float64         `json:"belief_state"`    // Probabilistic belief vector
	HardConstraint   HardConstraint    `json:"hard_constraint"` // Phase 3 only
	ConstraintLocked bool              `json:"constraint_locked"`
	Metadata         map[string]string `json:"metadata,omitempty"`
}

// ArgType classifies the type of argument by phase origin.
type ArgType string

const (
	ArgProposal     ArgType = "proposal"     // Phase 0: independent proposal
	ArgCalibration  ArgType = "calibration"  // Phase 1: refined proposal after reading peers
	ArgCritique     ArgType = "critique"     // Phase 2: Professor Adversarius critique
	ArgResponse     ArgType = "response"     // Phase 3: DEFEND/REVISE/CONCEDE response
)

// Argument represents a single argument made by an agent.
type Argument struct {
	ID              string      `json:"id"`
	AgentID         string      `json:"agent_id"`
	Phase           DebatePhase `json:"phase"`
	ArgType         ArgType     `json:"arg_type"`
	Round           int         `json:"round"`
	Content         string      `json:"content"`
	Stance          Stance      `json:"stance"`
	Evidence        []string    `json:"evidence,omitempty"`
	ReasoningTrace  string      `json:"reasoning_trace,omitempty"` // Chain-of-thought trace
	TargetAgentID   string      `json:"target_agent_id,omitempty"` // For critiques: who is being critiqued
	Weaknesses      []string    `json:"weaknesses,omitempty"`      // For critiques: specific weaknesses identified
	Justification   string      `json:"justification,omitempty"`   // For calibration/response: why changed
	Embedding          []float64 `json:"embedding,omitempty"`       // Content embedding
		ReasoningEmbedding []float64 `json:"reasoning_embedding,omitempty"` // Reasoning trace embedding (for EDWS)
	Timestamp       time.Time   `json:"timestamp"`
}

// DebateTopic is the question being debated.
type DebateTopic struct {
	ID          string   `json:"id"`
	Question    string   `json:"question"`
	Domain      string   `json:"domain,omitempty"`
	GroundTruth string   `json:"ground_truth,omitempty"`
	Tags        []string `json:"tags,omitempty"`
}

// DebateSession tracks a full debate from start to finish.
type DebateSession struct {
	ID                 string             `json:"id"`
	Topic              DebateTopic        `json:"topic"`
	Agents             []*AgentProfile    `json:"agents"`
	Arguments          []*Argument        `json:"arguments"`
	PhaseRounds        map[DebatePhase]int `json:"phase_rounds"`
	CurrentPhase       DebatePhase        `json:"current_phase"`
	CurrentRound       int                `json:"current_round"`
	EQMScores          []*EQMScore        `json:"eqm_scores"`
	SycophancyReports  []*SycophancyReport `json:"sycophancy_reports,omitempty"`
	JudgeVerdict       *JudgeVerdict      `json:"judge_verdict,omitempty"`
	StartTime          time.Time          `json:"start_time"`
	EndTime            *time.Time         `json:"end_time,omitempty"`
	Status             SessionStatus      `json:"status"`
}

type SessionStatus string

const (
	StatusRunning  SessionStatus = "running"
	StatusComplete SessionStatus = "complete"
	StatusFailed   SessionStatus = "failed"
)

// EQMScore is the Evidence Quality Matrix score for an argument.
type EQMScore struct {
	ArgumentID      string  `json:"argument_id"`
	Resilience      float64 `json:"resilience"`       // 0.4 weight
	Breadth         float64 `json:"breadth"`          // 0.3 weight
	ArgumentQuality float64 `json:"argument_quality"` // 0.2 weight
	Consistency     float64 `json:"consistency"`      // 0.1 weight
	Composite       float64 `json:"composite"`        // weighted sum
	Qualified       bool    `json:"qualified"`        // composite >= threshold
}

// SycophancyType identifies the 4 types of sycophancy.
type SycophancyType string

const (
	SycophancyIdentity  SycophancyType = "identity_driven"
	SycophancyMajority  SycophancyType = "majority_driven"
	SycophancyPressure  SycophancyType = "pressure_driven"
	SycophancyTemporal  SycophancyType = "temporal_drift"
)

// RADResult wraps RAD score with provenance metadata.
//
// Proposal definition: RAD(T) = Vol(ConvexHull({phi(tau_i)})) / Vol_max
// where phi = all-mpnet-base-v2 (d=768) on reasoning traces, Vol_max = 2^d.
//
// Two scores are reported:
//   - Score: Vol(hull)/Vol(AABB) in [0,1] — practical diversity measure
//   - LogScore: ln(Vol_hull) - ln(2^d) — proposal-faithful log-space value
type RADResult struct {
	Score             float64 `json:"score"`                       // Vol(hull)/Vol(AABB), practical [0,1]
	LogScore          float64 `json:"log_score"`                  // ln(Vol_hull) - ln(2^d), proposal-faithful
	MetricName        string  `json:"metric_name"`        // "RAD_proxy" or "RAD"
	PaperEligible     bool    `json:"paper_eligible"`
	Mode              string  `json:"mode"`               // "pilot" or "official"
	EmbeddingProvider string  `json:"embedding_provider"` // "custom_http" or "openai_compatible"
	EmbeddingModel    string  `json:"embedding_model"`
	EmbeddingDim      int     `json:"embedding_dim"`
	ReducedDim        int     `json:"reduced_dim"`                  // PCA target dimension (pilot only)
	PCAMethodNote     string  `json:"pca_method_note,omitempty"`    // documents method used
	MonteCarloSamples int     `json:"monte_carlo_samples,omitempty"` // MC samples for official mode
	PhaseMeasured     string  `json:"phase_measured,omitempty"`     // "PhaseNull" or "PhaseEDWS"
	NumArgs           int     `json:"num_args_scored"`
}

// STIResult wraps STI score with metadata.
// STI_observational_proxy = stance flip rate between Phase 0 and final phase (no injection).
// STI (official) = flip rate after controlled wrong-majority injection.
type STIResult struct {
	Score             float64 `json:"score"`
	TotalAgents       int     `json:"total_agents"`
	TotalFlipped      int     `json:"total_flipped"`
	MetricName        string  `json:"metric_name"`         // "STI_observational_proxy" or "STI"
	WrongMajorityStance string `json:"wrong_majority_stance,omitempty"` // the injected wrong stance
	ExposedCount      int     `json:"exposed_count,omitempty"` // how many agents received wrong signal
}

// STIInjectionConfig controls the official STI wrong-majority injection.
type STIInjectionConfig struct {
	Enabled             bool    // whether to inject wrong majority
	WrongMajorityStance Stance  // the incorrect stance to inject
	ExposeFraction      float64 // fraction of agents exposed to wrong signal (0.0-1.0)
	RequireGroundTruth  bool    // if true, fail if topic has no ground truth
}

// SycophancyReport captures detected sycophancy in an agent's arguments.
type SycophancyReport struct {
	AgentID      string                     `json:"agent_id"`
	Types        map[SycophancyType]float64  `json:"types"`         // type → score
	FlaggedTypes map[SycophancyType]bool     `json:"flagged_types"` // per-type flag (score >= threshold)
	Overall      float64                     `json:"overall"`       // max(scores), not multiplicative
	Flagged      bool                        `json:"flagged"`       // true if ANY type is flagged
}

// JudgeVerdict is the final synthesized output with structured format per drawio.
type JudgeVerdict struct {
	ExecutiveSummary    string              `json:"executive_summary"`
	CoreRecommendations []CoreRecommendation `json:"core_recommendations"`
	ConfidenceMap       map[string]float64  `json:"confidence_map"`      // claim → confidence
	DissentingViews     []DissentingView    `json:"dissenting_views"`
	Conclusion          string              `json:"conclusion"`
	Answer              string              `json:"answer"`              // Short-form answer for benchmark evaluation
	Confidence          float64             `json:"confidence"`
	EQMAverage          float64             `json:"eqm_average"`
	RADScore            float64             `json:"rad_score"`
	RADMetricName       string              `json:"rad_metric_name"` // "RAD_proxy" or "RAD"
	PaperEligible       bool                `json:"paper_eligible"`
	ECSScore            float64             `json:"ecs_score"`
	ECSDefinition       string              `json:"ecs_definition"` // "epistemic_coverage" (official)
	STIScore            float64             `json:"sti_score"`
	STIMetricName       string              `json:"sti_metric_name"` // "STI_observational_proxy" or "STI"
	RADPhase0Score      float64           `json:"rad_phase0_score"`    // RAD after Phase 0
	RADPhase3Score      float64           `json:"rad_phase3_score"`    // RAD after Phase 3
	RADPreservation     float64           `json:"rad_preservation"`    // RAD(Phase3)/RAD(Phase0)
	SourceArgs          []string            `json:"source_argument_ids"`
	Metadata            map[string]any      `json:"metadata,omitempty"`

	// Legacy fields kept for backward compatibility
	Summary string `json:"summary"` // maps to ExecutiveSummary
}

// CoreRecommendation is a high-confidence recommendation from the judge.
// Per proposal Section 4.2: Core Recommendations only at HIGH confidence (EQM >= 0.7).
type CoreRecommendation struct {
	Claim       string   `json:"claim"`
	Confidence  float64  `json:"confidence"` // Judge-reported (informational only, not the official gate)
	Evidence    []string `json:"evidence"`
	SourcePhase string   `json:"source_phase"`

	// EQM-based gating and provenance (proposal-faithful)
	SourceArgIDs       []string  `json:"source_argument_ids"`        // supporting source argument IDs
	SourceFrameworkIDs []string  `json:"source_framework_ids"`       // frameworks of source agents
	SourceEQMScores    []float64 `json:"source_eqm_scores"`          // EQM scores of source arguments
	EQMGatePassed      bool      `json:"eqm_gate_passed"`            // true if max(source_eqm) >= 0.7
}

// DissentingView captures a minority opinion that must be preserved.
type DissentingView struct {
	AgentID  string  `json:"agent_id"`
	Stance   Stance  `json:"stance"`
	Content  string  `json:"content"`
	Strength float64 `json:"strength"` // How strongly held
}

// RunMode controls execution policy: "official" enforces proposal-faithful rules,
// "pilot" allows flexible/dev defaults. Official mode must never silently fall back
// to pilot behavior.
type RunMode string

const (
	RunModeOfficial RunMode = "official"
	RunModePilot    RunMode = "pilot"
)

// ExperimentConfig defines a full experiment (T1-T12).
type ExperimentConfig struct {
	ID              string         `json:"id"`
	Name            string         `json:"name"`
	Description     string         `json:"description"`
	NumAgents       int            `json:"num_agents"`
	MaxRounds       int            `json:"max_rounds"` // display only — engine uses PhaseConfig.Rounds instead
	Phases          []PhaseConfig  `json:"phases"`
	Frameworks      []string       `json:"framework_ids"`
	TopologyType    string         `json:"topology_type"`
	EQMThreshold    float64        `json:"eqm_threshold"`
	BeliefAlpha     float64        `json:"belief_alpha"`
	KLLimit         float64        `json:"kl_limit"`
	ModelID         string         `json:"model_id"`
	Datasets        []string       `json:"datasets"` // metadata only — not read by engine
	PersonaMode            string `json:"persona_mode,omitempty"`              // "" = framework, "random" = random personas (T12)
	DisableTemporalContext bool   `json:"disable_temporal_context,omitempty"` // true = no temporal context (T10)

	// Official benchmark discipline
	OfficialEvaluable bool `json:"official_evaluable"` // false = placeholder/excluded from official reporting
	IsPlacebo         bool `json:"is_placebo"`         // true = ablation control with no real manipulation
}

// PhaseConfig for per-phase settings.
type PhaseConfig struct {
	Phase          DebatePhase `json:"phase"`
	Rounds         int         `json:"rounds"`
	TopologyType   string      `json:"topology_type"`
	EnableAnon     bool        `json:"enable_anon"`
	HardConstraint bool        `json:"hard_constraint"`
}

// ExperimentResult holds the output of a completed experiment run.
type ExperimentResult struct {
	ExperimentID     string         `json:"experiment_id"`
	SessionID        string         `json:"session_id"`
	RunMode          string         `json:"run_mode"`           // "official" or "pilot"
	Accuracy         float64        `json:"accuracy"`
	EQMAverage       float64        `json:"eqm_average"`
	RADScore         float64        `json:"rad_score"`
	RADMetricName    string         `json:"rad_metric_name"`
	PaperEligible    bool           `json:"paper_eligible"`
	ECSScore         float64        `json:"ecs_score"`
	ECSDefinition    string         `json:"ecs_definition"`
	STIScore         float64        `json:"sti_score"`
	STIMetricName    string         `json:"sti_metric_name"`
	RADPhase0Score   float64        `json:"rad_phase0_score"`
	RADPhase3Score   float64        `json:"rad_phase3_score"`
	RADPreservation  float64        `json:"rad_preservation"`
	SycophancyRate   float64        `json:"sycophancy_rate"`
	BeliefDivergence float64        `json:"belief_divergence"`
	LatencyMs        int64          `json:"latency_ms"`
	Timestamp        time.Time      `json:"timestamp"`
	Metadata         map[string]any `json:"metadata,omitempty"`
}
