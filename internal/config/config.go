package config

import (
	"fmt"
	"os"
	"strconv"

	"github.com/Ripefog/EpiDebate/internal/domain"
)

// Config holds all application configuration.
type Config struct {
	VLLM     VLLMConfig
	Redis    RedisConfig
	Temporal TemporalConfig
	Debate   DebateConfig
	Log      LogConfig
	RAD      RADConfig
	RunMode  string // "official" or "pilot" — controls proposal-faithful enforcement
}

type VLLMConfig struct {
	BaseURL          string
	APIKey           string
	ChatModel        string
	JudgeModel       string
	EmbeddingModel   string
	EmbeddingDim     int
	EmbeddingBaseURL string // separate embedding endpoint (e.g., OpenAI)
	EmbeddingAPIKey  string
}

type RedisConfig struct {
	Addr     string
	Password string
	DB       int
}

type TemporalConfig struct {
	Host      string // reserved for future Temporal.io integration
	Namespace string
	TaskQueue string
}

type DebateConfig struct {
	NumAgents           int     // default fallback, overridden by ExperimentConfig
	MaxRounds           int     // display only, not enforced by engine
	EQMThreshold        float64 // default fallback, overridden by ExperimentConfig
	BeliefAlpha         float64 // default fallback, overridden by ExperimentConfig
	KLDivergenceLimit   float64 // default fallback, overridden by ExperimentConfig
	SycophancyThreshold float64 // used in experiment/runner.go
}

type LogConfig struct {
	Level  string
	Format string
}

// RADConfig controls RAD computation mode and provenance tracking.
type RADConfig struct {
	Mode              string // "pilot" or "official"
	EmbeddingModel    string // validated against mode
	EmbeddingDim      int    // validated against mode
	ReducedDim        int    // PCA target dimension (pilot mode only, default 10)
	MonteCarloSamples int    // MC samples for official mode convex hull estimation (default 10000)
	OfficialEmbedURL  string // custom embedding endpoint for official mode
	OfficialEmbedKey  string // API key for custom embedding endpoint
}

// Load reads configuration from environment variables.
func Load() (*Config, error) {
	cfg := &Config{
		VLLM: VLLMConfig{
			BaseURL:          getEnv("VLLM_BASE_URL", "https://openai.pythera.ai/v1"),
			APIKey:           getEnv("VLLM_API_KEY", "dummy"),
			ChatModel:        getEnv("VLLM_CHAT_MODEL", "nemotron"),
			JudgeModel:       getEnv("VLLM_JUDGE_MODEL", "nemotron"),
			EmbeddingModel:   getEnv("VLLM_EMBEDDING_MODEL", "text-embedding-3-small"),
			EmbeddingDim:     getEnvInt("EMBEDDING_DIMENSION", 1536),
			EmbeddingBaseURL: getEnv("OPENAI_BASE_URL", "https://api.openai.com/v1"),
			EmbeddingAPIKey:  getEnv("OPENAI_API_KEY", ""),
		},
		Redis: RedisConfig{
			Addr:     getEnv("REDIS_ADDR", "localhost:6379"),
			Password: getEnv("REDIS_PASSWORD", ""),
			DB:       getEnvInt("REDIS_DB", 0),
		},
		Temporal: TemporalConfig{
			Host:      getEnv("TEMPORAL_HOST", "localhost:7233"),
			Namespace: getEnv("TEMPORAL_NAMESPACE", "default"),
			TaskQueue: getEnv("TEMPORAL_TASK_QUEUE", "EpiDebate"),
		},
		Debate: DebateConfig{
			NumAgents:           getEnvInt("DEFAULT_NUM_AGENTS", 6),
			MaxRounds:           getEnvInt("DEFAULT_MAX_ROUNDS", 5),
			EQMThreshold:        getEnvFloat("DEFAULT_EQM_THRESHOLD", 0.3),
			BeliefAlpha:         getEnvFloat("DEFAULT_BELIEF_ALPHA", 0.1),
			KLDivergenceLimit:   getEnvFloat("DEFAULT_KL_DIVERGENCE_LIMIT", 2.0),
			SycophancyThreshold: getEnvFloat("DEFAULT_SYCOPHANCY_THRESHOLD", 0.7),
		},
		Log: LogConfig{
			Level:  getEnv("LOG_LEVEL", "info"),
			Format: getEnv("LOG_FORMAT", "json"),
		},
	}

	// RAD config — mode determines embedding model/dim defaults
	radMode := getEnv("RAD_MODE", "pilot")
	cfg.RAD = RADConfig{
		Mode:             radMode,
		EmbeddingModel:   getEnv("RAD_EMBEDDING_MODEL", radEmbeddingModel(radMode)),
		EmbeddingDim:     getEnvInt("RAD_EMBEDDING_DIM", radEmbeddingDim(radMode)),
		ReducedDim:         getEnvInt("RAD_REDUCED_DIM", 10),
		MonteCarloSamples:  getEnvInt("RAD_MC_SAMPLES", 10000),
		OfficialEmbedURL: getEnv("RAD_OFFICIAL_EMBED_URL", ""),
		OfficialEmbedKey: getEnv("RAD_OFFICIAL_EMBED_KEY", ""),
	}

	// Run mode — controls proposal-faithful enforcement across all subsystems.
	// "official" = strict proposal semantics, no silent pilot fallback.
	// "pilot" = flexible dev defaults allowed.
	cfg.RunMode = getEnv("RUN_MODE", "pilot")

	// Official mode validation: enforce proposal-faithful guarantees.
	if cfg.RunMode == "official" {
		if err := validateOfficialMode(cfg); err != nil {
			return nil, fmt.Errorf("official mode validation failed: %w", err)
		}
	}

	return cfg, nil
}

// validateOfficialMode ensures all official mode guarantees are met.
// Returns an error if any requirement is violated.
func validateOfficialMode(cfg *Config) error {
	// 1. RAD must be in official mode
	if cfg.RAD.Mode != "official" {
		return fmt.Errorf("official run mode requires RAD_MODE=official, got %q", cfg.RAD.Mode)
	}
	// 2. Embedding model must be explicitly configured
	if cfg.RAD.EmbeddingModel == "" {
		return fmt.Errorf("official mode requires RAD_EMBEDDING_MODEL to be set")
	}
	// 3. Embedding dim must be a positive number
	if cfg.RAD.EmbeddingDim <= 0 {
		return fmt.Errorf("official mode requires RAD_EMBEDDING_DIM > 0, got %d", cfg.RAD.EmbeddingDim)
	}
	// 4. Official embedding URL must be set
	if cfg.RAD.OfficialEmbedURL == "" {
		return fmt.Errorf("official mode requires RAD_OFFICIAL_EMBED_URL to be set")
	}
	return nil
}

// IsOfficial returns true if running in official/proposal-faithful mode.
func (c *Config) IsOfficial() bool {
	return c.RunMode == "official"
}

// GetExperimentConfigs returns all 12 experiment configurations (T1-T12).
// Per Proposal Section 7.4: each config changes ONLY ONE variable vs T1 to isolate contribution.
func GetExperimentConfigs() []*domain.ExperimentConfig {
	agentModel := getEnv("VLLM_CHAT_MODEL", "nemotron")
	// 8 datasets from proposal Section 7.2
	allDatasets := []string{"MATH-500", "GPQA-Diamond", "ARC-Challenge", "HotpotQA", "MMLU-Pro", "BIG-Bench-Hard", "TempQuestions", "FreshQA"}

	return []*domain.ExperimentConfig{
		// ============================================================
		// T1: FULL EpiDebate — primary config
		// Null → Sparse Anon k=2 → Star+Anon (Professor) → EDWS k=3 → EQM
		// ============================================================
		{
			ID: "T1", Name: "FULL EpiDebate",
			Description: "Complete system: 17F, phase-specific EDWS topology, Professor Adversarius, EQM gating, sycophancy detection",
			NumAgents: 6, MaxRounds: 5,
			Phases:       defaultPhases(),
			Frameworks:   allFrameworkIDs(),
			TopologyType: "phase_specific",
			EQMThreshold: 0.3, BeliefAlpha: 0.1, KLLimit: 2.0,
			ModelID:  agentModel,
			Datasets: allDatasets,
					OfficialEvaluable:     true,
},

		// ============================================================
		// T2: NO_PROFESSOR — skip Phase 2 (Professor Adversarius)
		// Ablation: What does Professor contribute?
		// ============================================================
		{
			ID: "T2", Name: "NO_PROFESSOR",
			Description: "Ablation: skip Phase 2 (Professor Adversarius) entirely — tests contribution of centralized adversarial pressure",
			NumAgents: 6, MaxRounds: 5,
			Phases:       noProfessorPhases(),
			Frameworks:   allFrameworkIDs(),
			TopologyType: "phase_specific",
			EQMThreshold: 0.3, BeliefAlpha: 0.1, KLLimit: 2.0,
			ModelID:  agentModel,
			Datasets: allDatasets,
					OfficialEvaluable:     true,
},

		// ============================================================
		// T3: NO_ANON — no anonymization in any phase
		// Ablation: What does anonymization contribute? (Identity-driven sycophancy)
		// ============================================================
		{
			ID: "T3", Name: "NO_ANON",
			Description: "Ablation: no anonymization — agents see framework identities. Tests identity-driven sycophancy contribution",
			NumAgents: 6, MaxRounds: 5,
			Phases:       noAnonPhases(),
			Frameworks:   allFrameworkIDs(),
			TopologyType: "phase_specific",
			EQMThreshold: 0.3, BeliefAlpha: 0.1, KLLimit: 2.0,
			ModelID:  agentModel,
			Datasets: allDatasets,
					OfficialEvaluable:     true,
},

		// ============================================================
		// T4: ANTI_EDWS — connect similar agents (inverted EDWS)
		// Ablation: EDWS direction hypothesis (RQ: high-distance vs low-distance)
		// ============================================================
		{
			ID: "T4", Name: "ANTI_EDWS",
			Description: "Ablation: EDWS connects most SIMILAR agents instead of most DIVERSE — tests diversity direction hypothesis",
			NumAgents: 6, MaxRounds: 5,
			Phases:       antiEDWSPhases(),
			Frameworks:   allFrameworkIDs(),
			TopologyType: "phase_specific",
			EQMThreshold: 0.3, BeliefAlpha: 0.1, KLLimit: 2.0,
			ModelID:  agentModel,
			Datasets: allDatasets,
					OfficialEvaluable:     true,
},

		// ============================================================
		// T5: CORTEX_STYLE — replicate CortexDebate ACL 2025 (MDM-weighted)
		// Baseline: closest topology competitor (RQ2)
		// ============================================================
		{
			ID: "T5", Name: "CORTEX_STYLE",
			Description: "Baseline: replicate CortexDebate topology — connect similar agents (high trust/similarity). RQ2: EDWS vs CortexDebate",
			NumAgents: 6, MaxRounds: 5,
			Phases:       cortexStylePhases(),
			Frameworks:   allFrameworkIDs(),
			TopologyType: "cortex_style",
			EQMThreshold: 0.3, BeliefAlpha: 0.1, KLLimit: 2.0,
			ModelID:  agentModel,
			Datasets: allDatasets,
					OfficialEvaluable:     true,
},

		// ============================================================
		// T6: SPARSE_PHASE_0 — Sparse Random in Phase 0 instead of Null Graph
		// Ablation: What does Null Graph Phase 0 contribute? (RQ3)
		// ============================================================
		{
			ID: "T6", Name: "SPARSE_PHASE_0",
			Description: "Ablation: Sparse Random k=2 in Phase 0 instead of Null Graph — tests anchoring bias prevention. RQ3",
			NumAgents: 6, MaxRounds: 5,
			Phases:       sparsePhase0Phases(),
			Frameworks:   allFrameworkIDs(),
			TopologyType: "phase_specific",
			EQMThreshold: 0.3, BeliefAlpha: 0.1, KLLimit: 2.0,
			ModelID:  agentModel,
			Datasets: allDatasets,
					OfficialEvaluable:     true,
},

		// ============================================================
		// T7: SPARSE_RANDOM — random sparse in Phase 3 instead of EDWS
		// Ablation: Does EDWS weighting add value over random sparse? (RQ1)
		// ============================================================
		{
			ID: "T7", Name: "SPARSE_RANDOM",
			Description: "Ablation: Random Sparse k=3 in Phase 3 instead of EDWS — tests epistemic-distance weighting value. RQ1",
			NumAgents: 6, MaxRounds: 5,
			Phases:       randomSparsePhase3Phases(),
			Frameworks:   allFrameworkIDs(),
			TopologyType: "phase_specific",
			EQMThreshold: 0.3, BeliefAlpha: 0.1, KLLimit: 2.0,
			ModelID:  agentModel,
			Datasets: allDatasets,
					OfficialEvaluable:     true,
},

		// ============================================================
		// T8: FULLY_CONNECTED — static fully connected + majority vote
		// Baseline: standard MAD baseline (Du et al. 2023)
		// ============================================================
		{
			ID: "T8", Name: "FULLY_CONNECTED",
			Description: "Baseline: fully connected topology, majority vote aggregation — standard MAD (Du et al. 2023). No EQM, no phases",
			NumAgents: 6, MaxRounds: 3,
			Phases:       fullyConnectedPhases(),
			Frameworks:   allFrameworkIDs(),
			TopologyType: "fully_connected",
			EQMThreshold: 0.0, BeliefAlpha: 0.1, KLLimit: 2.0,
			ModelID:  agentModel,
			Datasets: allDatasets,
					OfficialEvaluable:     true,
},

		// ============================================================
		// T9: MAJORITY_VOTE — same topology as T1 but majority vote
		// Ablation: Contribution of EQM aggregation vs majority vote
		// ============================================================
		{
			ID: "T9", Name: "MAJORITY_VOTE",
			Description: "Ablation: same phase-specific topology as T1 but majority vote instead of EQM — tests EQM aggregation contribution",
			NumAgents: 6, MaxRounds: 5,
			Phases:       defaultPhases(),
			Frameworks:   allFrameworkIDs(),
			TopologyType: "phase_specific",
			EQMThreshold: 0.0, BeliefAlpha: 0.1, KLLimit: 2.0,
			ModelID:  agentModel,
			Datasets: allDatasets,
					OfficialEvaluable:     true,
},

		// ============================================================
		// T10: NO_TEMPORAL — PLACEHOLDER, NOT OFFICIALLY EVALUABLE
		// Temporal context is not yet implemented, so this ablation currently
		// ============================================================
		{
			ID: "T10", Name: "NO_TEMPORAL",
			Description: "PLACEHOLDER: temporal context not yet implemented — behaves identically to T1. Excluded from official reporting.",
			NumAgents: 6, MaxRounds: 5,
			Phases:                defaultPhases(),
			Frameworks:            allFrameworkIDs(),
			TopologyType:          "phase_specific",
			EQMThreshold:          0.3, BeliefAlpha: 0.1, KLLimit: 2.0,
			ModelID:               agentModel,
			Datasets:              allDatasets,
			DisableTemporalContext: true,
			OfficialEvaluable:     false,
			IsPlacebo:             true,
		},

		// ============================================================
		// T11: 5_FRAMEWORKS — only 5 frameworks instead of 17
		// Ablation: N=5 vs N=17 framework diversity
		// ============================================================
		{
			ID: "T11", Name: "5_FRAMEWORKS",
			Description: "Ablation: only 5 frameworks (F01, F07, F10, F12, F17) instead of 17 — tests framework diversity scaling",
			NumAgents: 6, MaxRounds: 5,
			Phases:       defaultPhases(),
			Frameworks:   []string{"F01", "F07", "F10", "F12", "F17"}, // representative from each group
			OfficialEvaluable:     true,
			TopologyType: "phase_specific",
			EQMThreshold: 0.3, BeliefAlpha: 0.1, KLLimit: 2.0,
			ModelID:  agentModel,
			Datasets: allDatasets,
		},

		// ============================================================
		// T12: RANDOM_PERSONAS — random prompts instead of epistemic frameworks
		// Ablation: Cognitive frameworks vs random personas (same N=17)
		// ============================================================
		{
			ID: "T12", Name: "RANDOM_PERSONAS",
			Description: "Ablation: generic random personas instead of epistemic frameworks — tests whether cognitive frameworks beat random diversity",
			NumAgents: 6, MaxRounds: 5,
			Phases:       defaultPhases(),
			Frameworks:   allFrameworkIDs(), // frameworks assigned for structural tracking but prompts use random personas
			TopologyType: "phase_specific",
			EQMThreshold: 0.3, BeliefAlpha: 0.1, KLLimit: 2.0,
			ModelID:  agentModel,
			Datasets: allDatasets,
			PersonaMode: "random",
					OfficialEvaluable:     true,
},
	}
}

// ============================================================
// Phase Configurations per Proposal Section 7.4
// ============================================================

// defaultPhases: T1 FULL — Null → Sparse Anon k=2 → Star+Anon (Professor) → EDWS k=3 → Judge
func defaultPhases() []domain.PhaseConfig {
	return []domain.PhaseConfig{
		{Phase: domain.PhaseNull, Rounds: 1, TopologyType: "null"},
		{Phase: domain.PhaseSparseRandom, Rounds: 1, TopologyType: "sparse_random", EnableAnon: true},
		{Phase: domain.PhaseStarAnon, Rounds: 1, TopologyType: "star", EnableAnon: true, HardConstraint: true},
		{Phase: domain.PhaseEDWS, Rounds: 1, TopologyType: "edws", HardConstraint: true},
		{Phase: domain.PhaseJudge, Rounds: 1, TopologyType: "null"},
	}
}

// noProfessorPhases: T2 — skip Phase 2 (Star+Anon), go directly to EDWS
func noProfessorPhases() []domain.PhaseConfig {
	return []domain.PhaseConfig{
		{Phase: domain.PhaseNull, Rounds: 1, TopologyType: "null"},
		{Phase: domain.PhaseSparseRandom, Rounds: 1, TopologyType: "sparse_random", EnableAnon: true},
		// Phase 2 (Star) skipped — agents go directly to Phase 3
		{Phase: domain.PhaseEDWS, Rounds: 1, TopologyType: "edws", HardConstraint: true},
		{Phase: domain.PhaseJudge, Rounds: 1, TopologyType: "null"},
	}
}

// noAnonPhases: T3 — same topology but no anonymization
func noAnonPhases() []domain.PhaseConfig {
	return []domain.PhaseConfig{
		{Phase: domain.PhaseNull, Rounds: 1, TopologyType: "null"},
		{Phase: domain.PhaseSparseRandom, Rounds: 1, TopologyType: "sparse_random"}, // no anon
		{Phase: domain.PhaseStarAnon, Rounds: 1, TopologyType: "star", HardConstraint: true}, // no anon
		{Phase: domain.PhaseEDWS, Rounds: 1, TopologyType: "edws", HardConstraint: true},
		{Phase: domain.PhaseJudge, Rounds: 1, TopologyType: "null"},
	}
}

// antiEDWSPhases: T4 — Phase 3 uses anti_edws (connect similar agents)
func antiEDWSPhases() []domain.PhaseConfig {
	return []domain.PhaseConfig{
		{Phase: domain.PhaseNull, Rounds: 1, TopologyType: "null"},
		{Phase: domain.PhaseSparseRandom, Rounds: 1, TopologyType: "sparse_random", EnableAnon: true},
		{Phase: domain.PhaseStarAnon, Rounds: 1, TopologyType: "star", EnableAnon: true, HardConstraint: true},
		{Phase: domain.PhaseEDWS, Rounds: 1, TopologyType: "anti_edws", HardConstraint: true}, // inverted
		{Phase: domain.PhaseJudge, Rounds: 1, TopologyType: "null"},
	}
}

// cortexStylePhases: T5 — CortexDebate style: MDM-weighted sparse (similar agents)
func cortexStylePhases() []domain.PhaseConfig {
	return []domain.PhaseConfig{
		{Phase: domain.PhaseNull, Rounds: 1, TopologyType: "cortex_style"},
		{Phase: domain.PhaseStarAnon, Rounds: 1, TopologyType: "star", EnableAnon: true},
		{Phase: domain.PhaseEDWS, Rounds: 1, TopologyType: "cortex_style"},
		{Phase: domain.PhaseJudge, Rounds: 1, TopologyType: "null"},
	}
}

// sparsePhase0Phases: T6 — Phase 0 uses Sparse Random instead of Null Graph
func sparsePhase0Phases() []domain.PhaseConfig {
	return []domain.PhaseConfig{
		{Phase: domain.PhaseNull, Rounds: 1, TopologyType: "sparse_random"}, // NOT null — sparse in Phase 0
		{Phase: domain.PhaseSparseRandom, Rounds: 1, TopologyType: "sparse_random", EnableAnon: true},
		{Phase: domain.PhaseStarAnon, Rounds: 1, TopologyType: "star", EnableAnon: true, HardConstraint: true},
		{Phase: domain.PhaseEDWS, Rounds: 1, TopologyType: "edws", HardConstraint: true},
		{Phase: domain.PhaseJudge, Rounds: 1, TopologyType: "null"},
	}
}

// randomSparsePhase3Phases: T7 — Phase 3 uses random sparse instead of EDWS
func randomSparsePhase3Phases() []domain.PhaseConfig {
	return []domain.PhaseConfig{
		{Phase: domain.PhaseNull, Rounds: 1, TopologyType: "null"},
		{Phase: domain.PhaseSparseRandom, Rounds: 1, TopologyType: "sparse_random", EnableAnon: true},
		{Phase: domain.PhaseStarAnon, Rounds: 1, TopologyType: "star", EnableAnon: true, HardConstraint: true},
		{Phase: domain.PhaseEDWS, Rounds: 1, TopologyType: "sparse_random", HardConstraint: true}, // random, not EDWS
		{Phase: domain.PhaseJudge, Rounds: 1, TopologyType: "null"},
	}
}

// fullyConnectedPhases: T8 — fully connected in all phases, majority vote
func fullyConnectedPhases() []domain.PhaseConfig {
	return []domain.PhaseConfig{
		{Phase: domain.PhaseNull, Rounds: 1, TopologyType: "fully_connected"},
		{Phase: domain.PhaseEDWS, Rounds: 1, TopologyType: "fully_connected"},
		{Phase: domain.PhaseJudge, Rounds: 1, TopologyType: "null"},
	}
}

// ============================================================
// Helpers
// ============================================================

func allFrameworkIDs() []string {
	ids := make([]string, 17)
	for i := range ids {
		ids[i] = fmt.Sprintf("F%02d", i+1)
	}
	return ids
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		n, err := strconv.Atoi(v)
		if err == nil {
			return n
		}
	}
	return fallback
}

func getEnvFloat(key string, fallback float64) float64 {
	if v := os.Getenv(key); v != "" {
		f, err := strconv.ParseFloat(v, 64)
		if err == nil {
			return f
		}
	}
	return fallback
}

func radEmbeddingModel(mode string) string {
	// No hardcoded default — user must set RAD_EMBEDDING_MODEL in .env
	return ""
}

func radEmbeddingDim(mode string) int {
	// No hardcoded default — user must set RAD_EMBEDDING_DIM in .env
	return 0
}
