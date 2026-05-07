package experiment

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/Ripefog/EpiDebate/internal/config"
	"github.com/Ripefog/EpiDebate/internal/domain"
	"github.com/Ripefog/EpiDebate/internal/framework"
	"github.com/Ripefog/EpiDebate/internal/infra"
	"github.com/Ripefog/EpiDebate/internal/judge"
	"github.com/Ripefog/EpiDebate/internal/metrics"
	"github.com/Ripefog/EpiDebate/internal/orchestrator"
	"github.com/Ripefog/EpiDebate/internal/topology"
)

// Runner executes experiment configurations.
type Runner struct {
	cfg    *config.Config
	logger *slog.Logger
}

func NewRunner(cfg *config.Config, logger *slog.Logger) *Runner {
	return &Runner{cfg: cfg, logger: logger}
}

// newLLMClient creates the LLM client with optional separate embedding endpoint.
func (r *Runner) newLLMClient() *infra.VLLMClient {
	if r.cfg.VLLM.EmbeddingAPIKey != "" {
		return infra.NewVLLMClientWithEmbedding(
			r.cfg.VLLM.BaseURL, r.cfg.VLLM.APIKey, r.cfg.VLLM.ChatModel,
			r.cfg.VLLM.EmbeddingBaseURL, r.cfg.VLLM.EmbeddingAPIKey, r.cfg.VLLM.EmbeddingModel,
		)
	}
	return infra.NewVLLMClient(r.cfg.VLLM.BaseURL, r.cfg.VLLM.APIKey, r.cfg.VLLM.ChatModel, r.cfg.VLLM.EmbeddingModel)
}

// newEmbedder returns the appropriate embedding client based on RAD mode.
// For official mode: returns CustomHTTPEmbeddingClient using RAD_EMBEDDING_MODEL and RAD_EMBEDDING_DIM from .env.
// Requires explicit RAD_OFFICIAL_EMBED_URL — fails if not set in official mode.
// For pilot mode: returns the VLLMClient (OpenAI-compatible).
func (r *Runner) newEmbedder(llm *infra.VLLMClient) (domain.EmbeddingClient, error) {
	if r.cfg.RAD.Mode == "official" {
		if r.cfg.RAD.OfficialEmbedURL == "" {
			return nil, fmt.Errorf("RAD official mode requires RAD_OFFICIAL_EMBED_URL to be set explicitly (no default)")
		}
		if r.cfg.RAD.OfficialEmbedKey == "" {
			r.logger.Warn("RAD official mode: RAD_OFFICIAL_EMBED_KEY is empty — endpoint may reject requests")
		}
		r.logger.Info("Using official embedding provider",
			"url", r.cfg.RAD.OfficialEmbedURL,
			"model", r.cfg.RAD.EmbeddingModel,
			"dim", r.cfg.RAD.EmbeddingDim,
		)
		client := infra.NewCustomHTTPEmbeddingClient(infra.CustomHTTPEmbedConfig{
			BaseURL: r.cfg.RAD.OfficialEmbedURL,
			APIKey:  r.cfg.RAD.OfficialEmbedKey,
			Dim:     r.cfg.RAD.EmbeddingDim,
			Logger:  r.logger,
		})
		return client, nil
	}
	return llm, nil // pilot mode: use OpenAI-compatible embeddings
}

// RunAll executes all 12 experiment configurations (T1-T12).
// In official mode, non-evaluable configs (e.g., T10 placeholder) are skipped.
func (r *Runner) RunAll(ctx context.Context) ([]*domain.ExperimentResult, error) {
	configs := config.GetExperimentConfigs()
	results := make([]*domain.ExperimentResult, 0, len(configs))

	for _, expCfg := range configs {
		// Skip non-evaluable configs in official mode
		if r.cfg.IsOfficial() && !expCfg.OfficialEvaluable {
			r.logger.Warn("Skipping non-evaluable config in official mode",
				"id", expCfg.ID, "name", expCfg.Name, "reason", expCfg.Description)
			continue
		}
		r.logger.Info("Running experiment", "id", expCfg.ID, "name", expCfg.Name)

		result, err := r.Run(ctx, expCfg)
		if err != nil {
			r.logger.Error("Experiment failed", "id", expCfg.ID, "error", err)
			continue
		}
		results = append(results, result)
	}

	return results, nil
}

// Run executes a single experiment configuration.
func (r *Runner) Run(ctx context.Context, expCfg *domain.ExperimentConfig) (*domain.ExperimentResult, error) {
	// Official mode: refuse to run non-evaluable configs
	if r.cfg.IsOfficial() && !expCfg.OfficialEvaluable {
		return nil, fmt.Errorf("official mode: experiment %s (%s) is not officially evaluable — %s", expCfg.ID, expCfg.Name, expCfg.Description)
	}

	start := time.Now()

	llm := r.newLLMClient()
	topoBuilder := topology.NewBuilder()
	registry := framework.NewRegistry()
	framework.RegisterAll(registry)
	eqmScorer := metrics.NewEQMScorer(expCfg.EQMThreshold, llm, expCfg.ModelID)
	radCalc, err := metrics.NewRADCalculator(r.cfg.RAD, r.logger)
	if err != nil {
		return nil, fmt.Errorf("RAD config: %w", err)
	}
	sycoDet := metrics.NewSycophancyDetector(r.cfg.Debate.SycophancyThreshold)
	judgeModelID := r.cfg.VLLM.JudgeModel
	if judgeModelID == "" {
		judgeModelID = expCfg.ModelID
	}
	judgeSynth := judge.NewSynthesizer(llm, eqmScorer, judgeModelID)

	embedder, embedErr := r.newEmbedder(llm)
	if embedErr != nil {
		return nil, fmt.Errorf("embedding config: %w", embedErr)
	}
	engine := orchestrator.NewEngine(llm, embedder, topoBuilder, registry, eqmScorer, radCalc, sycoDet, judgeSynth, r.logger, r.cfg.VLLM.EmbeddingDim)

	topic := domain.DebateTopic{
		ID:       "topic_1",
		Question: "Should AI systems be required to explain their reasoning in safety-critical applications?",
		Domain:   "AI Ethics",
		Tags:     []string{"AI", "ethics", "safety", "regulation"},
	}

	session, err := engine.RunDebate(ctx, expCfg, topic)
	if err != nil {
		return nil, fmt.Errorf("debate failed for %s: %w", expCfg.ID, err)
	}

	latency := time.Since(start).Milliseconds()

	result := &domain.ExperimentResult{
		ExperimentID:   expCfg.ID,
		SessionID:      session.ID,
		RunMode:        r.cfg.RunMode,
		EQMAverage:     computeEQMAverage(session),
		RADScore:       0.0,
		ECSScore:       0.0,
		SycophancyRate: computeSycophancyRate(session),
		LatencyMs:      latency,
		Timestamp:      time.Now(),
	}
	if session.JudgeVerdict != nil {
		result.RADScore = session.JudgeVerdict.RADScore
		result.RADMetricName = session.JudgeVerdict.RADMetricName
		result.PaperEligible = session.JudgeVerdict.PaperEligible
		result.ECSScore = session.JudgeVerdict.ECSScore
		result.ECSDefinition = session.JudgeVerdict.ECSDefinition
		result.STIScore = session.JudgeVerdict.STIScore
		result.STIMetricName = session.JudgeVerdict.STIMetricName
		result.RADPhase0Score = session.JudgeVerdict.RADPhase0Score
		result.RADPhase3Score = session.JudgeVerdict.RADPhase3Score
		result.RADPreservation = session.JudgeVerdict.RADPreservation
	}

	// Provenance metadata — always present, distinguishes official from pilot
	result.Metadata = map[string]any{
		"run_mode":               r.cfg.RunMode,
		"embedding_provider":     r.cfg.RAD.Mode,
		"embedding_model":        r.cfg.RAD.EmbeddingModel,
		"embedding_dim":          r.cfg.RAD.EmbeddingDim,
		"official_evaluable":     expCfg.OfficialEvaluable,
		"is_placebo":             expCfg.IsPlacebo,
		"agent_count_policy":     "complexity_based", // will be overridden if pilot default used
		"persona_mode":           expCfg.PersonaMode,
		"topology_type":          expCfg.TopologyType,
		"config_description":     expCfg.Description,
	}
	if r.cfg.RunMode == "official" {
		result.Metadata["agent_count_policy"] = "official_complexity_5_10_17"
	} else {
		result.Metadata["agent_count_policy"] = "pilot_default_or_config"
	}

	// CortexStyle (T5) honest documentation
	if expCfg.TopologyType == "cortex_style" {
		result.Metadata["cortex_style_note"] = "Cortex-style topology connects similar agents via content-embedding similarity. This is a genuine approximation of CortexDebate (ACL 2025), not a full reproduction. Topology uses deterministic MDM-weighted sparse graph."
		result.Metadata["topology_source"] = "content_embedding_similarity"
	}

	// T12 persona mode documentation
	if expCfg.PersonaMode == "random" {
		result.Metadata["persona_mode_note"] = "Random professional personas replace epistemic frameworks. Personas are generic role descriptions without structured epistemic constraints. This ablation tests whether cognitive frameworks beat random diversity."
		result.Metadata["diversity_source"] = "persona_based_random"
	} else {
		result.Metadata["diversity_source"] = "epistemic_framework_structured"
	}

	if err := r.saveResult(expCfg.ID, result); err != nil {
		r.logger.Warn("Failed to save result", "error", err)
	}

	return result, nil
}

// RunByID runs a specific experiment by ID (e.g., "T1", "T5").
func (r *Runner) RunByID(ctx context.Context, id string) (*domain.ExperimentResult, error) {
	configs := config.GetExperimentConfigs()
	for _, cfg := range configs {
		if cfg.ID == id {
			return r.Run(ctx, cfg)
		}
	}
	return nil, fmt.Errorf("experiment %s not found", id)
}

func (r *Runner) saveResult(experimentID string, result *domain.ExperimentResult) error {
	dir := "data/results"
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	path := filepath.Join(dir, fmt.Sprintf("%s_%s.json", experimentID, result.SessionID))
	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

// SaveDetailedSession writes the full debate session with all arguments per phase to a readable JSON file.
func (r *Runner) SaveDetailedSession(session *domain.DebateSession, configID string) error {
	dir := "data/results/detail"
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	type AgentInfo struct {
		ID             string `json:"id"`
		Alias          string `json:"alias"`
		FrameworkID    string `json:"framework_id"`
		Stance         string `json:"stance"`
		HardConstraint string `json:"hard_constraint,omitempty"`
	}

	type ArgDetail struct {
		ID            string   `json:"id"`
		AgentID       string   `json:"agent_id"`
		Phase         string   `json:"phase"`
		ArgType       string   `json:"arg_type"`
		Round         int      `json:"round"`
		Stance        string   `json:"stance"`
		Content       string   `json:"content"`
		Evidence      []string `json:"evidence,omitempty"`
		Weaknesses    []string `json:"weaknesses,omitempty"`
		Justification string   `json:"justification,omitempty"`
		TargetAgentID string   `json:"target_agent_id,omitempty"`
	}

	type PhaseSummary struct {
		Phase     string      `json:"phase"`
		Rounds    int         `json:"rounds"`
		Arguments []ArgDetail `json:"arguments"`
	}

	type DetailOutput struct {
		SessionID   string               `json:"session_id"`
		Config      string               `json:"config"`
		RunMode     string               `json:"run_mode"`
		Topic       string               `json:"topic"`
		Domain      string               `json:"domain"`
		GroundTruth string               `json:"ground_truth,omitempty"`
		Agents      []AgentInfo          `json:"agents"`
		Phases      []PhaseSummary       `json:"phases"`
		Verdict        *domain.JudgeVerdict        `json:"verdict"`
		SycoReports    []*domain.SycophancyReport  `json:"sycophancy_reports,omitempty"`
		EQMAverage     float64              `json:"eqm_average"`
		DurationMs     int64                `json:"duration_ms"`
		OfficialEval   bool                 `json:"official_evaluable"`
	}

	// Build agents
	agents := make([]AgentInfo, len(session.Agents))
	for i, a := range session.Agents {
		agents[i] = AgentInfo{
			ID:             a.ID,
			Alias:          a.Alias,
			FrameworkID:    a.FrameworkID,
			Stance:         string(a.Stance),
			HardConstraint: string(a.HardConstraint),
		}
	}

	// Group arguments by phase in order
	phaseOrder := []domain.DebatePhase{domain.PhaseNull, domain.PhaseSparseRandom, domain.PhaseStarAnon, domain.PhaseEDWS, domain.PhaseJudge}
	var phases []PhaseSummary
	for _, p := range phaseOrder {
		var args []ArgDetail
		for _, arg := range session.Arguments {
			if arg.Phase == p {
				args = append(args, ArgDetail{
					ID:            arg.ID,
					AgentID:       arg.AgentID,
					Phase:         arg.Phase.String(),
					ArgType:       string(arg.ArgType),
					Round:         arg.Round,
					Stance:        string(arg.Stance),
					Content:       arg.Content,
					Evidence:      arg.Evidence,
					Weaknesses:    arg.Weaknesses,
					Justification: arg.Justification,
					TargetAgentID: arg.TargetAgentID,
				})
			}
		}
		if len(args) > 0 {
			phases = append(phases, PhaseSummary{
				Phase:     p.String(),
				Rounds:    session.PhaseRounds[p],
				Arguments: args,
			})
		}
	}

	var durationMs int64
	if session.EndTime != nil {
		durationMs = session.EndTime.Sub(session.StartTime).Milliseconds()
	}

	output := DetailOutput{
		SessionID:   session.ID,
		Config:      configID,
		RunMode:     r.cfg.RunMode,
		Topic:       session.Topic.Question,
		Domain:      session.Topic.Domain,
		GroundTruth: session.Topic.GroundTruth,
		Agents:      agents,
		Phases:      phases,
		Verdict:     session.JudgeVerdict,
		SycoReports: session.SycophancyReports,
		EQMAverage:  computeEQMAverage(session),
		DurationMs:  durationMs,
		OfficialEval: true,
	}

	path := filepath.Join(dir, fmt.Sprintf("detail_%s.json", session.ID))
	data, err := json.MarshalIndent(output, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

func computeEQMAverage(session *domain.DebateSession) float64 {
	if len(session.EQMScores) == 0 {
		return 0.0
	}
	var sum float64
	for _, s := range session.EQMScores {
		sum += s.Composite
	}
	return sum / float64(len(session.EQMScores))
}

func computeSycophancyRate(session *domain.DebateSession) float64 {
	if len(session.Agents) == 0 {
		return 0.0
	}

	// Aggregate from session-level sycophancy reports.
	// Each agent may have multiple reports (one per phase). We take the latest report
	// per agent (most informed assessment) and count how many agents are flagged.
	if len(session.SycophancyReports) == 0 {
		return 0.0 // no detection data available
	}

	// Get latest report per agent
	latestByAgent := make(map[string]*domain.SycophancyReport)
	for _, report := range session.SycophancyReports {
		latestByAgent[report.AgentID] = report
	}

	flagged := 0
	total := len(latestByAgent)
	for _, report := range latestByAgent {
		if report.Flagged {
			flagged++
		}
	}

	if total == 0 {
		return 0.0
	}

	return float64(flagged) / float64(total)
}

// SingleResult holds the result of a single debate run for benchmarking.
type SingleResult struct {
	SessionID  string
	Conclusion string
	Answer     string
	Confidence float64
	EQMAverage float64
	RADScore   float64
	LatencyMs  int64
	Session    *domain.DebateSession
}

// RunSingle executes a single debate for a given topic and returns a structured result.
func (r *Runner) RunSingle(ctx context.Context, expCfg *domain.ExperimentConfig, topic domain.DebateTopic) (*SingleResult, error) {
	start := time.Now()

	llm := r.newLLMClient()
	topoBuilder := topology.NewBuilder()
	registry := framework.NewRegistry()
	framework.RegisterAll(registry)
	eqmScorer := metrics.NewEQMScorer(expCfg.EQMThreshold, llm, expCfg.ModelID)
	radCalc, err := metrics.NewRADCalculator(r.cfg.RAD, r.logger)
	if err != nil {
		return nil, fmt.Errorf("RAD config: %w", err)
	}
	sycoDet := metrics.NewSycophancyDetector(r.cfg.Debate.SycophancyThreshold)
	judgeModelID := r.cfg.VLLM.JudgeModel
	if judgeModelID == "" {
		judgeModelID = expCfg.ModelID
	}
	judgeSynth := judge.NewSynthesizer(llm, eqmScorer, judgeModelID)

	embedder, embedErr := r.newEmbedder(llm)
	if embedErr != nil {
		return nil, fmt.Errorf("embedding config: %w", embedErr)
	}
	engine := orchestrator.NewEngine(llm, embedder, topoBuilder, registry, eqmScorer, radCalc, sycoDet, judgeSynth, r.logger, r.cfg.VLLM.EmbeddingDim)

	session, err := engine.RunDebate(ctx, expCfg, topic)
	if err != nil {
		return nil, fmt.Errorf("debate failed: %w", err)
	}

	// Save detailed session to file
	if saveErr := r.SaveDetailedSession(session, expCfg.ID); saveErr != nil {
		r.logger.Warn("Failed to save detailed session", "error", saveErr)
	}

	conclusion := ""
	answer := ""
	confidence := 0.0
	eqmAvg := computeEQMAverage(session)
	radScore := 0.0
	if session.JudgeVerdict != nil {
		conclusion = session.JudgeVerdict.Conclusion
		answer = session.JudgeVerdict.Answer
		confidence = session.JudgeVerdict.Confidence
		radScore = session.JudgeVerdict.RADScore
	}

	return &SingleResult{
		SessionID:  session.ID,
		Conclusion: conclusion,
		Answer:     answer,
		Confidence: confidence,
		EQMAverage: eqmAvg,
		RADScore:   radScore,
		LatencyMs:  time.Since(start).Milliseconds(),
		Session:    session,
	}, nil
}
