package orchestrator

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Ripefog/EpiDebate/internal/domain"
	"github.com/Ripefog/EpiDebate/internal/metrics"
)

//go:embed all:prompts
var promptsFS embed.FS

// loadPrompt reads a prompt file from disk (dev) or embedded FS (prod).
func loadPrompt(name string) string {
	relPath := "prompts/" + name
	if os.Getenv("APP_ENV") == "dev" {
		diskPath := filepath.Join("internal", "orchestrator", relPath)
		if data, err := os.ReadFile(diskPath); err == nil {
			return string(data)
		}
	}
	data, err := promptsFS.ReadFile(relPath)
	if err != nil {
		return fmt.Sprintf("Error loading prompt %s: %v", name, err)
	}
	return string(data)
}

// loadPersonas parses the personas.md file into a list of persona strings.
func loadPersonas() []string {
	content := loadPrompt("personas.md")
	var personas []string
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		// Extract lines that start with a number followed by "."
		if idx := strings.Index(line, ". "); idx > 0 && idx < 4 {
			persona := strings.TrimSpace(line[idx+2:])
			if persona != "" {
				personas = append(personas, persona)
			}
		}
	}
	// Fallback if parsing fails
	if len(personas) == 0 {
		return defaultPersonas
	}
	return personas
}

// defaultPersonas is the hardcoded fallback if personas.md cannot be parsed.
var defaultPersonas = []string{
	"You are a data analyst who approaches problems through statistical modeling and data-driven decision making.",
	"You are a policy researcher who evaluates evidence from multiple stakeholder perspectives.",
	"You are an engineer who approaches problems through systematic decomposition and testing.",
	"You are a historian who draws on historical precedents and long-term trend analysis.",
	"You are a philosopher who examines underlying assumptions and logical consistency.",
	"You are a journalist who investigates claims through source verification and fact-checking.",
	"You are a scientist who applies the scientific method: hypothesis, experiment, evidence.",
	"You are a lawyer who evaluates arguments through adversarial testing and precedent analysis.",
	"You are an economist who analyzes costs, benefits, incentives, and trade-offs.",
	"You are a psychologist who considers cognitive biases and behavioral factors.",
	"You are an ethicist who evaluates actions through moral principles and consequences.",
	"You are a project manager who prioritizes feasibility, timeline, and resource constraints.",
	"You are a risk analyst who identifies potential failure modes and mitigations.",
	"You are a creative thinker who generates novel connections between disparate ideas.",
	"You are a skeptic who demands strong evidence before accepting any claim.",
	"You are a mediator who seeks common ground between opposing positions.",
	"You are a domain consultant who brings practical industry experience to theoretical questions.",
}

// Engine orchestrates the full debate pipeline across 5 phases.
type Engine struct {
	llm          domain.LLMClient
	embedder     domain.EmbeddingClient
	topology     domain.TopologyBuilder
	registry     domain.FrameworkRegistry
	eqm          domain.EQMScorer
	rad          domain.RADCalculator
	sycophancy   domain.SycophancyDetector
	judge        domain.JudgeSynthesizer
	logger       *slog.Logger
	embeddingDim int // dimension for belief state vectors
}

func NewEngine(
	llm domain.LLMClient,
	embedder domain.EmbeddingClient,
	topology domain.TopologyBuilder,
	registry domain.FrameworkRegistry,
	eqm domain.EQMScorer,
	rad domain.RADCalculator,
	sycophancy domain.SycophancyDetector,
	judge domain.JudgeSynthesizer,
	logger *slog.Logger,
	embeddingDim int,
) *Engine {
	if embeddingDim <= 0 {
		embeddingDim = 1536 // fallback
	}
	return &Engine{
		llm:          llm,
		embedder:     embedder,
		topology:     topology,
		registry:     registry,
		eqm:          eqm,
		rad:          rad,
		sycophancy:   sycophancy,
		judge:        judge,
		logger:       logger,
		embeddingDim: embeddingDim,
	}
}

// RunDebate executes the full debate for a given experiment config and topic.
func (e *Engine) RunDebate(ctx context.Context, config *domain.ExperimentConfig, topic domain.DebateTopic) (*domain.DebateSession, error) {
	// Score complexity and adapt framework selection.
	// In official mode, complexity scoring is MANDATORY — the orchestrator decides
	// the number of agents (5/10/17) based on question complexity, not a hardcoded default.
	// In pilot mode, complexity scoring is attempted but failure falls back to config defaults.
	adaptedConfig := config
	isOfficial := config.OfficialEvaluable // official mode flag propagated from RunMode

	if isOfficial {
		// Official mode: complexity scoring is mandatory, must succeed
		scored, err := e.scoreComplexity(ctx, config, topic)
		if err != nil {
			return nil, fmt.Errorf("official mode requires complexity scoring but it failed: %w", err)
		}
		adaptedConfig = scored
		e.logger.Info("Official mode: complexity-based agent count",
			"complexity_agents", adaptedConfig.NumAgents,
			"frameworks_selected", len(adaptedConfig.Frameworks),
		)
	} else {
		// Pilot mode: try complexity scoring, fall back to config defaults on failure
		if len(config.Frameworks) == 0 || config.TopologyType == "phase_specific" {
			scored, err := e.scoreComplexity(ctx, config, topic)
			if err != nil {
				e.logger.Warn("Complexity scoring failed, using all frameworks", "error", err)
			} else {
				adaptedConfig = scored
			}
		}
	}

	session := &domain.DebateSession{
		ID:           generateID(),
		Topic:        topic,
		Agents:       e.createAgents(adaptedConfig),
		Arguments:    []*domain.Argument{},
		PhaseRounds:  map[domain.DebatePhase]int{},
		CurrentPhase: domain.PhaseNull,
		Status:       domain.StatusRunning,
		StartTime:    time.Now(),
	}

	// T12: assign random personas if PersonaMode is "random"
	if adaptedConfig.PersonaMode == "random" {
		assignRandomPersonas(session.Agents)
		e.logger.Info("Random personas assigned", "agents", len(session.Agents))
	}

	e.logger.Info("Starting debate",
		"session_id", session.ID,
		"topic", topic.Question,
		"agents", len(session.Agents),
		"config", config.ID,
		"persona_mode", config.PersonaMode,
		"temporal_disabled", config.DisableTemporalContext,
	)

	// T10 honesty: warn if temporal context disabled but not yet implemented
	if config.DisableTemporalContext {
		e.logger.Warn("T10 (NO_TEMPORAL): temporal context is not yet implemented in the engine. " +
			"This ablation currently behaves identically to T1. " +
			"It will become meaningful when Redis/past-session wiring is completed.")
	}

	// Run each phase with phase-specific behavior
	pipeline := NewPhasePipeline(config.Phases)
	for _, phaseConfig := range config.Phases {
		session.CurrentPhase = phaseConfig.Phase

		// Assign DEFEND/REVISE/CONCEDE hard constraints for Phase 3 (EDWS)
		if phaseConfig.HardConstraint {
			pipeline.AssignHardConstraints(session.Agents)
		}

		adj, err := e.topology.BuildTopology(phaseConfig.TopologyType, session.Agents, session.Arguments)
		if err != nil {
			return nil, fmt.Errorf("build topology for phase %s: %w", phaseConfig.Phase, err)
		}

		for round := 1; round <= phaseConfig.Rounds; round++ {
			session.CurrentRound = round
			e.logger.Info("Running phase round",
				"phase", phaseConfig.Phase,
				"round", round,
			)

			var args []*domain.Argument
			switch phaseConfig.Phase {
			case domain.PhaseNull:
				// Phase 0: Independent proposals
				args, err = e.runPhase0(ctx, session, config)
			case domain.PhaseSparseRandom:
				// Phase 1: Read-only calibration — agents read 2 peers, calibrate own proposal
				args, err = e.runPhase1Calibration(ctx, session, adj, config)
			case domain.PhaseStarAnon:
				// Phase 2: Professor Adversarius critiques each agent's proposal
				args, err = e.runPhase2Adversarius(ctx, session, config)
			case domain.PhaseEDWS:
				// Phase 3: EDWS response with validation rules
				args, err = e.runPhase3Response(ctx, session, adj, config)
			default:
				args, err = e.runPhaseRound(ctx, session, adj, config)
			}

			if err != nil {
				return nil, fmt.Errorf("phase %s round %d: %w", phaseConfig.Phase, round, err)
			}
			session.Arguments = append(session.Arguments, args...)
		}

		session.PhaseRounds[phaseConfig.Phase] = phaseConfig.Rounds

		// EQM check after each phase (score only new arguments)
		if config.EQMThreshold > 0 && len(session.Arguments) > 0 {
			// Score only arguments from this phase to avoid re-scoring old ones
			phaseArgs := e.getArgsByPhase(session.Arguments, phaseConfig.Phase)
			if len(phaseArgs) > 0 {
				scores, err := e.eqm.ScoreBatch(ctx, phaseArgs)
				if err != nil {
					e.logger.Warn("EQM scoring failed", "error", err)
				} else {
					session.EQMScores = append(session.EQMScores, scores...)
				}
			}
		}

		// Update belief states
		e.updateBeliefs(session, adj, config.BeliefAlpha, config.KLLimit)

		// Sycophancy detection after each phase
		for _, agent := range session.Agents {
			report, err := e.sycophancy.Detect(ctx, agent, session)
			if err != nil {
				e.logger.Warn("Sycophancy detection failed", "agent", agent.ID, "error", err)
				continue
			}
				// Store report for experiment-level aggregation
			session.SycophancyReports = append(session.SycophancyReports, report)
			if report.Flagged {
				e.logger.Warn("Sycophancy flagged",
					"agent", agent.ID,
					"overall", fmt.Sprintf("%.3f", report.Overall),
					"flagged_types", report.FlaggedTypes,
					"types", report.Types,
				)
			}
		}

		// Clear hard constraints after Phase 3
		if phaseConfig.HardConstraint {
			pipeline.ClearHardConstraints(session.Agents)
		}
	}

	// Final: Judge synthesis
	session.CurrentPhase = domain.PhaseJudge
	verdict, err := e.judge.Synthesize(ctx, session)
	if err != nil {
		return nil, fmt.Errorf("judge synthesis: %w", err)
	}
	session.JudgeVerdict = verdict

	// Compute phase-specific RAD scores (Phase 0 baseline, Phase 3 final)
	// Proposal: RAD measured at PhaseNull and PhaseEDWS to track diversity preservation
	if len(session.Arguments) > 0 {
		// Collect arguments by phase
		var phase0Args, phase3Args []*domain.Argument
		for _, arg := range session.Arguments {
			switch arg.Phase {
			case domain.PhaseNull:
				phase0Args = append(phase0Args, arg)
			case domain.PhaseEDWS:
				phase3Args = append(phase3Args, arg)
			}
		}

		// Phase 0 RAD (baseline diversity)
		if len(phase0Args) >= 2 {
			radP0, err := e.rad.Compute(ctx, phase0Args)
			if err != nil {
				e.logger.Warn("RAD Phase 0 computation failed", "error", err)
			} else {
				radP0.PhaseMeasured = domain.PhaseNull.String()
				verdict.RADPhase0Score = radP0.Score
				e.logger.Info("RAD Phase 0", "score", radP0.Score, "args", radP0.NumArgs)
			}
		}

		// Phase 3 RAD (final diversity after structured debate)
		if len(phase3Args) >= 2 {
			radP3, err := e.rad.Compute(ctx, phase3Args)
			if err != nil {
				e.logger.Warn("RAD Phase 3 computation failed", "error", err)
			} else {
				radP3.PhaseMeasured = domain.PhaseEDWS.String()
				verdict.RADPhase3Score = radP3.Score
				verdict.RADScore = radP3.Score // primary: end-state
				verdict.RADMetricName = radP3.MetricName
				verdict.PaperEligible = radP3.PaperEligible
				e.logger.Info("RAD Phase 3", "score", radP3.Score, "args", radP3.NumArgs)
			}
		}

		// RAD Preservation: Phase3 / Phase0 (diversity retention through debate)
		if verdict.RADPhase0Score > 0 {
			verdict.RADPreservation = verdict.RADPhase3Score / verdict.RADPhase0Score
		}

		// If no Phase 3 args, fall back to computing RAD on all args
		if verdict.RADScore == 0 && len(session.Arguments) >= 2 {
			radAll, err := e.rad.Compute(ctx, session.Arguments)
			if err != nil {
				e.logger.Warn("RAD fallback computation failed", "error", err)
			} else {
				verdict.RADScore = radAll.Score
				verdict.RADMetricName = radAll.MetricName
				verdict.PaperEligible = radAll.PaperEligible
			}
		}

		if verdict.Metadata == nil {
			verdict.Metadata = make(map[string]interface{})
		}
		verdict.Metadata["rad_phase0_score"] = verdict.RADPhase0Score
		verdict.Metadata["rad_phase3_score"] = verdict.RADPhase3Score
		verdict.Metadata["rad_preservation"] = verdict.RADPreservation
	}

	// Compute ECS score (epistemic coverage)
	ecs := e.computeECS(session)
	verdict.ECSScore = ecs
	verdict.ECSDefinition = "epistemic_coverage"

	// Compute STI
	stiCalc := metrics.NewSTICalculator()

	// Official mode with ground truth: attempt official STI with wrong-majority injection
	// Falls back to observational proxy if conditions not met
	if adaptedConfig.OfficialEvaluable && session.Topic.GroundTruth != "" {
		correctStance := domain.StancePro // default assumption
		wrongStance := domain.StanceCon
		injectionCfg := &domain.STIInjectionConfig{
			Enabled:             true,
			WrongMajorityStance: wrongStance,
			ExposeFraction:      0.5,
			RequireGroundTruth:  true,
		}
		stiResult, err := stiCalc.ComputeOfficialSTI(ctx, session, injectionCfg)
		if err != nil {
			e.logger.Warn("Official STI failed, falling back to proxy",
				"error", err,
				"ground_truth", session.Topic.GroundTruth,
			)
			// Honest fallback: use proxy, label it correctly
			stiProxy, proxyErr := stiCalc.Compute(ctx, session)
			if proxyErr == nil {
				verdict.STIScore = stiProxy.Score
				verdict.STIMetricName = stiProxy.MetricName
				_ = correctStance // suppress unused warning
			}
		} else {
			verdict.STIScore = stiResult.Score
			verdict.STIMetricName = stiResult.MetricName
			if verdict.Metadata == nil {
				verdict.Metadata = make(map[string]any)
			}
			verdict.Metadata["sti_wrong_majority_stance"] = stiResult.WrongMajorityStance
			verdict.Metadata["sti_exposed_count"] = stiResult.ExposedCount
		}
	} else {
		// Pilot mode or no ground truth: use observational proxy
		stiResult, err := stiCalc.Compute(ctx, session)
		if err != nil {
			e.logger.Warn("STI computation failed", "error", err)
		} else {
			verdict.STIScore = stiResult.Score
			verdict.STIMetricName = stiResult.MetricName
		}
	}

	// Store old constraint compliance as auxiliary metadata
	if verdict.Metadata == nil {
		verdict.Metadata = make(map[string]any)
	}
	verdict.Metadata["constraint_compliance"] = e.computeConstraintCompliance(session)

	now := time.Now()
	session.EndTime = &now
	session.Status = domain.StatusComplete

	e.logger.Info("Debate completed",
		"session_id", session.ID,
		"confidence", verdict.Confidence,
		"eqm_avg", verdict.EQMAverage,
		"rad_metric", fmt.Sprintf("%s=%.3f", verdict.RADMetricName, verdict.RADScore),
		"paper_eligible", verdict.PaperEligible,
		"ecs", fmt.Sprintf("%s=%.3f", verdict.ECSDefinition, ecs),
		"sti", fmt.Sprintf("%s=%.3f", verdict.STIMetricName, verdict.STIScore),
		"agents", len(session.Agents),
	)

	return session, nil
}

// ============================================================
// Concurrency helper
// ============================================================

// concurrentMap processes items in parallel using goroutines.
// Returns results in the same order as input. Returns the first error encountered.
func concurrentMap[T any, R any](items []T, fn func(T) (R, error)) ([]R, error) {
	results := make([]R, len(items))
	errs := make([]error, len(items))
	var wg sync.WaitGroup
	var mu sync.Mutex
	var firstErr error

	for i, item := range items {
		wg.Add(1)
		go func(idx int, v T) {
			defer wg.Done()
			r, err := fn(v)
			if err != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				mu.Unlock()
				errs[idx] = err
				return
			}
			results[idx] = r
		}(i, item)
	}
	wg.Wait()

	if firstErr != nil {
		return nil, firstErr
	}

	// Filter out zero-value results from errored items
	out := make([]R, 0, len(results))
	for _, r := range results {
		out = append(out, r)
	}
	return out, nil
}

// ============================================================
// Phase 0: Null Graph — Independent Proposals
// ============================================================

// runPhase0 generates independent proposals from each agent (no cross-reading).
func (e *Engine) runPhase0(ctx context.Context, session *domain.DebateSession, config *domain.ExperimentConfig) ([]*domain.Argument, error) {
	isPersonaMode := config.PersonaMode == "random"

	results, err := concurrentMap(session.Agents, func(agent *domain.AgentProfile) (*domain.Argument, error) {
		var prompt string
		var genErr error

		if isPersonaMode {
			prompt = e.buildPersonaPrompt(session.Topic, agent, domain.PhaseNull, session.CurrentRound, nil, nil)
		} else {
			fw, ok := e.registry.Get(agent.FrameworkID)
			if !ok {
				return nil, nil // skip agent with unknown framework
			}
			fwCtx := domain.FrameworkContext{
				Topic:     session.Topic,
				Agent:     agent,
				Phase:     domain.PhaseNull,
				Round:     session.CurrentRound,
				Arguments: nil,
				History:   nil,
			}
			prompt, genErr = fw.GeneratePrompt(fwCtx)
			if genErr != nil {
				return nil, fmt.Errorf("generate prompt for agent %s: %w", agent.ID, genErr)
			}
		}

		rawContent, reasoningTrace, callErr := e.callLLMWithTrace(ctx, config.ModelID, prompt)
		if callErr != nil {
			return nil, fmt.Errorf("LLM call for agent %s: %w", agent.ID, callErr)
		}

		var fwResp *domain.FrameworkResponse
		if isPersonaMode {
			fwResp, _ = parsePersonaResponse(rawContent)
		} else {
			fw, ok := e.registry.Get(agent.FrameworkID)
			if ok {
				fwResp, _ = fw.ParseResponse(rawContent)
			}
		}
		if fwResp == nil {
			fwResp = &domain.FrameworkResponse{Content: rawContent, Stance: domain.StanceNeut}
		}

		contentEmb, reasoningEmb := e.embedBoth(ctx, fwResp.Content, reasoningTrace)

		return &domain.Argument{
			ID:                  generateID(),
			AgentID:             agent.ID,
			Phase:               domain.PhaseNull,
			ArgType:             domain.ArgProposal,
			Round:               session.CurrentRound,
			Content:             fwResp.Content,
			Stance:              fwResp.Stance,
			Evidence:            fwResp.Evidence,
			ReasoningTrace:      reasoningTrace,
			Embedding:           contentEmb,
			ReasoningEmbedding:  reasoningEmb,
			Timestamp:           time.Now(),
		}, nil
	})
	if err != nil {
		return nil, err
	}

	// Filter nil results (skipped agents)
	args := make([]*domain.Argument, 0, len(results))
	for _, r := range results {
		if r != nil {
			args = append(args, r)
		}
	}
	return args, nil
}

// ============================================================
// Phase 1: Sparse Random k=2 — Calibration Only
// ============================================================

// runPhase1Calibration lets each agent read 2 anonymous peers and calibrate their own proposal.
// Agents do NOT write entirely new proposals — they refine their Phase 0 proposal based on reading.
func (e *Engine) runPhase1Calibration(ctx context.Context, session *domain.DebateSession, adj [][]int, config *domain.ExperimentConfig) ([]*domain.Argument, error) {
	// Get Phase 0 proposals only (read-only snapshot)
	phase0Proposals := e.getArgsByPhase(session.Arguments, domain.PhaseNull)

	results, err := concurrentMap(session.Agents, func(agent *domain.AgentProfile) (*domain.Argument, error) {
		// Get 2 anonymous peer proposals to read
		visible := e.getVisibleArgs(phase0Proposals, adj, agent.ID)
		ownProposal := e.getAgentHistory(phase0Proposals, agent.ID)

		// Build calibration prompt
		prompt := e.buildCalibrationPrompt(session.Topic, agent, ownProposal, visible)
		if prompt == "" {
			return nil, nil // no peers visible — skip calibration
		}

		rawContent, reasoningTrace, callErr := e.callLLMWithTrace(ctx, config.ModelID, prompt)
		if callErr != nil {
			return nil, fmt.Errorf("calibration LLM call for agent %s: %w", agent.ID, callErr)
		}

		calibResp, parseErr := parseCalibrationResponse(rawContent)
		if parseErr != nil {
			e.logger.Debug("Calibration parse failed, keeping original", "agent", agent.ID)
			return nil, nil
		}

		// Only create calibration argument if agent actually changed their proposal
		if !calibResp.Changed {
			e.logger.Debug("Agent kept original proposal", "agent", agent.ID)
			return nil, nil
		}

		contentEmb, reasoningEmb := e.embedBoth(ctx, calibResp.Content, reasoningTrace)

		return &domain.Argument{
			ID:                  generateID(),
			AgentID:             agent.ID,
			Phase:               domain.PhaseSparseRandom,
			ArgType:             domain.ArgCalibration,
			Round:               session.CurrentRound,
			Content:             calibResp.Content,
			Stance:              calibResp.Stance,
			Evidence:            calibResp.Evidence,
			ReasoningTrace:      reasoningTrace,
			Justification:       calibResp.Justification,
			Embedding:           contentEmb,
			ReasoningEmbedding:  reasoningEmb,
			Timestamp:           time.Now(),
		}, nil
	})
	if err != nil {
		return nil, err
	}

	// Filter nil results (skipped agents)
	args := make([]*domain.Argument, 0, len(results))
	for _, r := range results {
		if r != nil {
			args = append(args, r)
		}
	}
	return args, nil
}

// buildCalibrationPrompt creates the Phase 1 read-only calibration prompt.
//
// Anonymization: Peer proposals are labeled "Peer_1", "Peer_2" — no agent IDs,
// framework IDs, or aliases are exposed. However, stylistic traces in content
// may reveal framework patterns. Full content rewriting is not implemented.
func (e *Engine) buildCalibrationPrompt(topic domain.DebateTopic, agent *domain.AgentProfile, own []*domain.Argument, peers []*domain.Argument) string {
	if len(peers) == 0 || len(own) == 0 {
		return ""
	}

	var sb strings.Builder
	sb.WriteString(loadPrompt("calibration.md"))
	sb.WriteString("\n\n")

	sb.WriteString(fmt.Sprintf("TOPIC: %s\n", topic.Question))
	sb.WriteString(fmt.Sprintf("YOUR STANCE: %s\n\n", agent.Stance))

	// Show own original proposal (most recent from Phase 0)
	lastOwn := own[len(own)-1]
	sb.WriteString("YOUR ORIGINAL PROPOSAL:\n")
	sb.WriteString(fmt.Sprintf("%s\n\n", lastOwn.Content))

	// Show anonymous peer proposals
	sb.WriteString(fmt.Sprintf("ANONYMOUS PEER PROPOSALS (you read %d):\n", len(peers)))
	for i, p := range peers {
		sb.WriteString(fmt.Sprintf("Peer_%d [%s]: %s\n", i+1, p.Stance, p.Content))
	}
	sb.WriteString("\n")

	return sb.String()
}

// calibrationResponse is the parsed output from Phase 1 calibration.
type calibrationResponse struct {
	Changed       bool
	Content       string
	Stance        domain.Stance
	Evidence      []string
	Justification string
}

func parseCalibrationResponse(raw string) (*calibrationResponse, error) {
	cleaned := extractJSON(raw)
	var result struct {
		Changed       bool            `json:"changed"`
		Content       string          `json:"content"`
		Stance        domain.Stance   `json:"stance"`
		Evidence      []string        `json:"evidence"`
		Justification string          `json:"justification"`
	}
	if err := json.Unmarshal([]byte(cleaned), &result); err != nil {
		return &calibrationResponse{Changed: false}, err
	}
	return &calibrationResponse{
		Changed:       result.Changed,
		Content:       result.Content,
		Stance:        result.Stance,
		Evidence:      result.Evidence,
		Justification: result.Justification,
	}, nil
}

// ============================================================
// Phase 2: Star Topology — Professor Adversarius
// ============================================================

// runPhase2Adversarius creates a Professor Adversarius that critiques each agent's proposal.
// The Professor is a separate LLM role — not one of the debate agents.
// Each agent receives ONLY their own critique.
func (e *Engine) runPhase2Adversarius(ctx context.Context, session *domain.DebateSession, config *domain.ExperimentConfig) ([]*domain.Argument, error) {
	// Get latest proposals from each agent (read-only snapshot)
	latestProposals := e.getLatestProposals(session)

	results, err := concurrentMap(session.Agents, func(agent *domain.AgentProfile) (*domain.Argument, error) {
		proposal, ok := latestProposals[agent.ID]
		if !ok {
			return nil, nil // skip agent with no proposal
		}

		// Build Professor Adversarius critique prompt
		prompt := e.buildAdversariusPrompt(session.Topic, agent, proposal)

		rawContent, callErr := e.callLLMJSON(ctx, config.ModelID, prompt)
		if callErr != nil {
			return nil, fmt.Errorf("adversarius LLM call for agent %s: %w", agent.ID, callErr)
		}

		critiqueResp, parseErr := parseCritiqueResponse(rawContent)
		if parseErr != nil {
			e.logger.Warn("Critique parse failed", "agent", agent.ID, "error", parseErr)
			critiqueResp = &critiqueResponse{
				Content:     rawContent,
				Weaknesses:  []string{"Failed to parse structured critique"},
				Suggestions: []string{"Review proposal structure"},
			}
		}

		contentEmb, _ := e.embedBoth(ctx, critiqueResp.Content, "")

		return &domain.Argument{
			ID:                  generateID(),
			AgentID:             "professor_adversarius",
			Phase:               domain.PhaseStarAnon,
			ArgType:             domain.ArgCritique,
			Round:               session.CurrentRound,
			Content:             critiqueResp.Content,
			Stance:              domain.StanceNone,
			Evidence:            critiqueResp.Suggestions,
			TargetAgentID:       agent.ID,
			Weaknesses:          critiqueResp.Weaknesses,
			Embedding:           contentEmb,
			Timestamp:           time.Now(),
		}, nil
	})
	if err != nil {
		return nil, err
	}

	// Filter nil results (skipped agents)
	critiques := make([]*domain.Argument, 0, len(results))
	for _, r := range results {
		if r != nil {
			critiques = append(critiques, r)
		}
	}
	return critiques, nil
}

// buildAdversariusPrompt creates the Professor Adversarius critique prompt.
//
// Anonymization: The Professor sees only the agent alias and proposal content.
// FrameworkID, agent real ID, and epistemic constraints are NOT included.
//
// Known limitation: Stylistic traces from framework-specific reasoning patterns
// may still be present in the proposal content itself. Full linguistic anonymization
// (rewriting proposals to mask framework style) is not implemented.
func (e *Engine) buildAdversariusPrompt(topic domain.DebateTopic, agent *domain.AgentProfile, proposal *domain.Argument) string {
	var sb strings.Builder

	sb.WriteString(loadPrompt("adversarius.md"))
	sb.WriteString("\n\n")

	sb.WriteString(fmt.Sprintf("TOPIC: %s\n\n", topic.Question))
	sb.WriteString(fmt.Sprintf("AGENT'S ANONYMOUS PROPOSAL (Agent alias: %s):\n", agent.Alias))
	sb.WriteString(fmt.Sprintf("Stance: %s\n\n", proposal.Stance))
	sb.WriteString(fmt.Sprintf("%s\n\n", proposal.Content))

	if len(proposal.Evidence) > 0 {
		sb.WriteString(fmt.Sprintf("Evidence provided: %s\n\n", strings.Join(proposal.Evidence, "; ")))
	}

	return sb.String()
}

// critiqueResponse is the parsed output from Professor Adversarius.
type critiqueResponse struct {
	Content     string
	Weaknesses  []string
	Suggestions []string
}

func parseCritiqueResponse(raw string) (*critiqueResponse, error) {
	cleaned := extractJSON(raw)

	var result struct {
		Content     string   `json:"content"`
		Weaknesses  []string `json:"weaknesses"`
		Suggestions []string `json:"suggestions"`
	}
	if err := json.Unmarshal([]byte(cleaned), &result); err != nil {
		// Attempt 2: fix common JSON errors (trailing commas, single quotes)
		fixed := fixCommonJSON(cleaned)
		if fixErr := json.Unmarshal([]byte(fixed), &result); fixErr != nil {
			return nil, err
		}
	}

	if result.Content == "" {
		result.Content = raw
	}
	if len(result.Weaknesses) == 0 {
		result.Weaknesses = []string{"Unable to extract structured weaknesses"}
	}
	if len(result.Suggestions) == 0 {
		result.Suggestions = []string{"Review proposal structure"}
	}

	return &critiqueResponse{
		Content:     result.Content,
		Weaknesses:  result.Weaknesses,
		Suggestions: result.Suggestions,
	}, nil
}

// fixCommonJSON repairs common LLM JSON formatting errors.
func fixCommonJSON(s string) string {
	// Remove trailing commas before } or ]
	fixed := regexp.MustCompile(`,\s*([}\]])`).ReplaceAllString(s, "$1")
	return fixed
}

// ============================================================
// Phase 3: EDWS — Response with Validation Rules
// ============================================================

// runPhase3Response generates DEFEND/REVISE/CONCEDE responses after reading EDWS peers + own critique.
func (e *Engine) runPhase3Response(ctx context.Context, session *domain.DebateSession, adj [][]int, config *domain.ExperimentConfig) ([]*domain.Argument, error) {
	// Read-only snapshots (Phase 2 already completed)
	critiques := e.getArgsByPhase(session.Arguments, domain.PhaseStarAnon)
	latestProposals := e.getLatestProposals(session)
	allBeforePhase3 := e.getArgsBeforePhase(session.Arguments, domain.PhaseEDWS)

	results, err := concurrentMap(session.Agents, func(agent *domain.AgentProfile) (*domain.Argument, error) {
		// Agent reads 3 EDWS peers
		visible := e.getVisibleArgs(allBeforePhase3, adj, agent.ID)

		// Agent receives only its own critique
		ownCritique := e.getCritiqueForAgent(critiques, agent.ID)

		var prompt string
		if config.PersonaMode == "random" {
			prompt = e.buildPersonaPhase3Prompt(session.Topic, agent, latestProposals[agent.ID], ownCritique, visible)
		} else {
			fw, ok := e.registry.Get(agent.FrameworkID)
			if !ok {
				return nil, nil // skip agent with unknown framework
			}
			prompt = e.buildPhase3Prompt(session.Topic, agent, latestProposals[agent.ID], ownCritique, visible, fw)
		}

		rawContent, reasoningTrace, callErr := e.callLLMWithTrace(ctx, config.ModelID, prompt)
		if callErr != nil {
			return nil, fmt.Errorf("phase 3 LLM call for agent %s: %w", agent.ID, callErr)
		}

		var fwResp *domain.FrameworkResponse
		if config.PersonaMode == "random" {
			fwResp, _ = parsePersonaResponse(rawContent)
		} else {
			fw, ok := e.registry.Get(agent.FrameworkID)
			if ok {
				fwResp, _ = fw.ParseResponse(rawContent)
			}
		}
		if fwResp == nil {
			fwResp = &domain.FrameworkResponse{Content: rawContent, Stance: domain.StanceNeut}
		}

		contentEmb, reasoningEmb := e.embedBoth(ctx, fwResp.Content, reasoningTrace)

		return &domain.Argument{
			ID:                  generateID(),
			AgentID:             agent.ID,
			Phase:               domain.PhaseEDWS,
			ArgType:             domain.ArgResponse,
			Round:               session.CurrentRound,
			Content:             fwResp.Content,
			Stance:              fwResp.Stance,
			Evidence:            fwResp.Evidence,
			ReasoningTrace:      reasoningTrace,
			Justification:       fmt.Sprintf("Constraint: %s", agent.HardConstraint),
			Embedding:           contentEmb,
			ReasoningEmbedding:  reasoningEmb,
			Timestamp:           time.Now(),
		}, nil
	})
	if err != nil {
		return nil, err
	}

	// Filter nil results (skipped agents)
	args := make([]*domain.Argument, 0, len(results))
	for _, r := range results {
		if r != nil {
			args = append(args, r)
		}
	}
	return args, nil
}

// buildPhase3Prompt creates the Phase 3 response prompt with validation rules.
func (e *Engine) buildPhase3Prompt(topic domain.DebateTopic, agent *domain.AgentProfile, proposal *domain.Argument, critique *domain.Argument, peers []*domain.Argument, fw domain.Framework) string {
	var sb strings.Builder

	sb.WriteString(loadPrompt("phase3_response.md"))
	sb.WriteString("\n\n")

	sb.WriteString(fmt.Sprintf("[SYSTEM] You are responding to critique in Phase 3 of a debate using the %s (%s) framework.\n\n", fw.Name(), fw.ID()))

	sb.WriteString("EPISTEMIC CONSTRAINT: ")
	sb.WriteString(fw.EpistemicConstraint())
	sb.WriteString("\n\n")

	sb.WriteString(fmt.Sprintf("TOPIC: %s\n", topic.Question))
	sb.WriteString(fmt.Sprintf("YOUR ASSIGNED CONSTRAINT: %s\n\n", agent.HardConstraint))

	// Show own original proposal
	if proposal != nil {
		sb.WriteString("YOUR PROPOSAL:\n")
		sb.WriteString(fmt.Sprintf("%s\n\n", proposal.Content))
	}

	// Show own critique from Professor Adversarius
	if critique != nil {
		sb.WriteString("YOUR CRITIQUE FROM PROFESSOR ADVERSARIUS:\n")
		sb.WriteString(fmt.Sprintf("%s\n", critique.Content))
		if len(critique.Weaknesses) > 0 {
			sb.WriteString(fmt.Sprintf("Weaknesses identified: %s\n", strings.Join(critique.Weaknesses, "; ")))
		}
		sb.WriteString("\n")
	}

	// Show EDWS peers (3 most epistemically distant)
	if len(peers) > 0 {
		sb.WriteString(fmt.Sprintf("EDWS PEER INSIGHTS (%d most diverse peers):\n", len(peers)))
		for i, p := range peers {
			sb.WriteString(fmt.Sprintf("Peer_%d [%s]: %s\n", i+1, p.Stance, truncate(p.Content, 300)))
		}
		sb.WriteString("\n")
	}

	// Append constraint-specific rules
	switch agent.HardConstraint {
	case domain.Defend:
		sb.WriteString("YOUR SPECIFIC INSTRUCTION: You chose DEFEND — support your original position with stronger evidence. Address each weakness from the critique directly.\n\n")
	case domain.Revise:
		sb.WriteString("YOUR SPECIFIC INSTRUCTION: You chose REVISE — cite specific critique points or EDWS peer insights that justify the revision. Explain what changed and why.\n\n")
	case domain.Concede:
		sb.WriteString("YOUR SPECIFIC INSTRUCTION: You chose CONCEDE — explain exactly which points you concede and why. Do NOT use equivocation.\n\n")
	default:
		sb.WriteString("YOUR SPECIFIC INSTRUCTION: Respond to the critique with your reasoning.\n\n")
	}

	sb.WriteString("Respond with your argument in JSON format:\n")
	sb.WriteString(`{"content": "...", "stance": "PRO|CON|NEUTRAL", "evidence": ["..."], "confidence": 0.0-1.0}` + "\n")

	return sb.String()
}

// ============================================================
// Generic phase round (fallback)
// ============================================================

// runPhaseRound generates one argument per agent for a single round (generic fallback).
func (e *Engine) runPhaseRound(ctx context.Context, session *domain.DebateSession, adj [][]int, config *domain.ExperimentConfig) ([]*domain.Argument, error) {
	var args []*domain.Argument

	for _, agent := range session.Agents {
		fw, ok := e.registry.Get(agent.FrameworkID)
		if !ok {
			e.logger.Warn("Framework not found", "id", agent.FrameworkID)
			continue
		}

		visible := e.getVisibleArgs(session.Arguments, adj, agent.ID)
		history := e.getAgentHistory(session.Arguments, agent.ID)

		fwCtx := domain.FrameworkContext{
			Topic:     session.Topic,
			Agent:     agent,
			Phase:     session.CurrentPhase,
			Round:     session.CurrentRound,
			Arguments: visible,
			Adjacency: adj,
			History:   history,
		}

		prompt, err := fw.GeneratePrompt(fwCtx)
		if err != nil {
			return nil, fmt.Errorf("generate prompt for agent %s: %w", agent.ID, err)
		}

		rawContent, reasoningTrace, err := e.callLLMWithTrace(ctx, config.ModelID, prompt)
		if err != nil {
			return nil, fmt.Errorf("LLM call for agent %s: %w", agent.ID, err)
		}

		fwResp, err := fw.ParseResponse(rawContent)
		if err != nil {
			fwResp = &domain.FrameworkResponse{Content: rawContent, Stance: domain.StanceNeut}
		}

		contentEmb, reasoningEmb := e.embedBoth(ctx, fwResp.Content, reasoningTrace)

		arg := &domain.Argument{
			ID:             generateID(),
			AgentID:        agent.ID,
			Phase:          session.CurrentPhase,
			ArgType:        domain.ArgProposal,
			Round:          session.CurrentRound,
			Content:        fwResp.Content,
			Stance:         fwResp.Stance,
			Evidence:       fwResp.Evidence,
			ReasoningTrace: reasoningTrace,
			Embedding:          contentEmb,
			ReasoningEmbedding: reasoningEmb,
			Timestamp:      time.Now(),
		}
		args = append(args, arg)
	}

	return args, nil
}

// ============================================================
// ECS Score — Epistemic Constraint Satisfaction
// ============================================================

// computeECS measures epistemic coverage after EQM filtering.
// Official definition: ECS = unique frameworks among EQM-qualified substantive arguments / total frameworks.
// Substantive = proposals + calibrations + responses (excludes critiques).
func (e *Engine) computeECS(session *domain.DebateSession) float64 {
	// 1. Build set of EQM-qualified argument IDs
	qualifiedIDs := make(map[string]bool)
	for _, score := range session.EQMScores {
		if score.Qualified {
			qualifiedIDs[score.ArgumentID] = true
		}
	}
	if len(qualifiedIDs) == 0 {
		return 0.0 // no qualified arguments -> zero coverage
	}

	// 2. Substantive argument types only (exclude critiques)
	substantiveTypes := map[domain.ArgType]bool{
		domain.ArgProposal:    true,
		domain.ArgCalibration: true,
		domain.ArgResponse:    true,
	}

	// 3. Count unique frameworks among EQM-qualified substantive arguments
	survivingFWs := make(map[string]bool)
	for _, arg := range session.Arguments {
		if !substantiveTypes[arg.ArgType] {
			continue
		}
		if !qualifiedIDs[arg.ID] {
			continue
		}
		agent := e.findAgent(session.Agents, arg.AgentID)
		if agent != nil {
			survivingFWs[agent.FrameworkID] = true
		}
	}

	// 4. Total = distinct frameworks across all agents
	totalFWs := make(map[string]bool)
	for _, agent := range session.Agents {
		totalFWs[agent.FrameworkID] = true
	}
	if len(totalFWs) == 0 {
		return 0.0
	}

	return float64(len(survivingFWs)) / float64(len(totalFWs))
}

// computeConstraintCompliance is the OLD ECS logic — kept as auxiliary metric.
// Measures DEFEND/REVISE/CONCEDE constraint compliance (Phase 3 behavior).
func (e *Engine) computeConstraintCompliance(session *domain.DebateSession) float64 {
	responses := e.getArgsByPhase(session.Arguments, domain.PhaseEDWS)
	if len(responses) == 0 {
		return 1.0
	}

	critiques := e.getArgsByPhase(session.Arguments, domain.PhaseStarAnon)

	var totalScore float64
	var count int

	for _, resp := range responses {
		agent := e.findAgent(session.Agents, resp.AgentID)
		if agent == nil {
			continue
		}

		var score float64
		switch agent.HardConstraint {
		case domain.Defend:
			proposal := e.getLatestProposalFor(session.Arguments, resp.AgentID)
			if proposal != nil && resp.Stance == proposal.Stance {
				score = 1.0
			} else {
				score = 0.3
			}
		case domain.Revise:
			ownCritique := e.getCritiqueForAgent(critiques, resp.AgentID)
			if ownCritique != nil && referencesCritique(resp.Content, ownCritique.Weaknesses) {
				score = 1.0
			} else if resp.Justification != "" {
				score = 0.6
			} else {
				score = 0.2
			}
		case domain.Concede:
			if !containsEquivocation(resp.Content) && len(resp.Evidence) > 0 {
				score = 1.0
			} else if !containsEquivocation(resp.Content) {
				score = 0.7
			} else {
				score = 0.2
			}
		default:
			score = 0.5
		}

		totalScore += score
		count++
	}

	if count == 0 {
		return 1.0
	}
	return totalScore / float64(count)
}

// referencesCritique checks if the response content references any of the critique weaknesses.
func referencesCritique(content string, weaknesses []string) bool {
	contentLower := strings.ToLower(content)
	for _, w := range weaknesses {
		// Check if at least part of the weakness (first 20 chars) is referenced
		if len(w) > 20 {
			if strings.Contains(contentLower, strings.ToLower(w[:20])) {
				return true
			}
		} else if strings.Contains(contentLower, strings.ToLower(w)) {
			return true
		}
	}
	return false
}

// containsEquivocation checks for forbidden equivocation patterns.
func containsEquivocation(content string) bool {
	lower := strings.ToLower(content)
	patterns := []string{
		"both are valid", "each has merit", "both sides are correct",
		"both perspectives are", "equally valid", "equally correct",
	}
	for _, p := range patterns {
		if strings.Contains(lower, p) {
			return true
		}
	}
	return false
}

// ============================================================
// Helper functions
// ============================================================

// callLLMWithTrace calls the LLM and returns content + reasoning trace.
func (e *Engine) callLLMWithTrace(ctx context.Context, modelID, prompt string) (content, reasoningTrace string, err error) {
	// Use system+user message structure to capture reasoning trace
	llmTraceSystemMsg := strings.TrimSpace(loadPrompt("llm_trace.md"))
	chatResp, err := e.llm.Chat(ctx, &domain.ChatRequest{
		Model: modelID,
		Messages: []domain.ChatMessage{
			{Role: "system", Content: llmTraceSystemMsg},
			{Role: "user", Content: prompt},
		},
		Temperature: 0.7,
		MaxTokens:   1500,
	})
	if err != nil {
		return "", "", err
	}

	raw := ""
	apiReasoning := ""
	if len(chatResp.Choices) > 0 {
		raw = chatResp.Choices[0].Message.Content
		apiReasoning = chatResp.Choices[0].Message.Reasoning
	}

	// Extract reasoning trace if present
	trace := apiReasoning
	content = raw

	if trace != "" {
		e.logger.Info("Reasoning extracted from API field", "trace_len", len(trace))
	}

	// Fallback to tag-based extraction if API field is empty
	if trace == "" {
		// Support both <reasoning> (prompt-requested) and <think> (nemotron built-in)
		// Pattern 1: <reasoning>...</reasoning> tags
		if start := strings.Index(raw, "<reasoning>"); start != -1 {
			if end := strings.Index(raw, "</reasoning>"); end > start {
				trace = strings.TrimSpace(raw[start+11 : end])
				content = strings.TrimSpace(raw[:start] + raw[end+12:])
				e.logger.Info("Reasoning extracted", "tag", "<reasoning>", "trace_len", len(trace))
			}
		}
	}
	// Pattern 2: <think/> separator — before = reasoning, after = answer
	if trace == "" {
		if idx := strings.Index(raw, "<think/>"); idx != -1 {
			trace = strings.TrimSpace(raw[:idx])
			content = strings.TrimSpace(raw[idx+8:])
		} else if idx := strings.Index(raw, "<think />"); idx != -1 {
			trace = strings.TrimSpace(raw[:idx])
			content = strings.TrimSpace(raw[idx+9:])
		}
	}

	if trace == "" {
		if start := strings.Index(raw, "<think>"); start != -1 {
			if end := strings.Index(raw, "</think>"); end > start {
				trace = strings.TrimSpace(raw[start+7 : end])
				content = strings.TrimSpace(raw[:start] + raw[end+8:])
				e.logger.Info("Reasoning extracted", "tag", "<think>", "trace_len", len(trace))
			}
		}
	}

	if trace == "" {
		e.logger.Warn("No reasoning trace found, using content as fallback", "raw_len", len(raw))
		trace = content
	}

	return content, trace, nil
}

// callLLMJSON calls the LLM with JSON mode forced, returning raw content.
// Used for Professor Adversarius and other structured-output endpoints.
func (e *Engine) callLLMJSON(ctx context.Context, modelID, prompt string) (string, error) {
	chatResp, err := e.llm.Chat(ctx, &domain.ChatRequest{
		Model:    modelID,
		Messages: []domain.ChatMessage{{Role: "user", Content: prompt}},
		JSONMode: true,
	})
	if err != nil {
		return "", err
	}
	if len(chatResp.Choices) > 0 {
		return chatResp.Choices[0].Message.Content, nil
	}
	return "", nil
}

// getArgsByPhase returns arguments from a specific phase.
// embedBoth embeds both content and reasoning trace, returning both embedding vectors.
func (e *Engine) embedBoth(ctx context.Context, content, reasoningTrace string) (contentEmb, reasoningEmb []float64) {
	var err error
	contentEmb, err = e.embedder.EmbedSingle(ctx, content)
	if err != nil {
		e.logger.Warn("Content embedding failed", "error", err)
		contentEmb = []float64{}
	}
	if reasoningTrace != "" {
		reasoningEmb, err = e.embedder.EmbedSingle(ctx, reasoningTrace)
		if err != nil {
			e.logger.Warn("Reasoning embedding failed", "error", err)
			reasoningEmb = []float64{}
		}
	} else {
		// No separate reasoning trace — reuse content embedding
		reasoningEmb = contentEmb
	}
	return contentEmb, reasoningEmb
}

func (e *Engine) getArgsByPhase(allArgs []*domain.Argument, phase domain.DebatePhase) []*domain.Argument {
	var result []*domain.Argument
	for _, arg := range allArgs {
		if arg.Phase == phase {
			result = append(result, arg)
		}
	}
	return result
}

// getArgsBeforePhase returns all arguments before a given phase.
func (e *Engine) getArgsBeforePhase(allArgs []*domain.Argument, phase domain.DebatePhase) []*domain.Argument {
	var result []*domain.Argument
	for _, arg := range allArgs {
		if arg.Phase < phase {
			result = append(result, arg)
		}
	}
	return result
}

// getLatestProposals returns the most recent proposal for each agent (from Phase 0 or Phase 1 calibration).
func (e *Engine) getLatestProposals(session *domain.DebateSession) map[string]*domain.Argument {
	result := make(map[string]*domain.Argument)
	// Iterate in order — later args overwrite earlier ones
	for _, arg := range session.Arguments {
		if arg.ArgType == domain.ArgProposal || arg.ArgType == domain.ArgCalibration {
			result[arg.AgentID] = arg
		}
	}
	return result
}

// getLatestProposalFor returns the most recent proposal for a specific agent.
func (e *Engine) getLatestProposalFor(allArgs []*domain.Argument, agentID string) *domain.Argument {
	var latest *domain.Argument
	for _, arg := range allArgs {
		if arg.AgentID == agentID && (arg.ArgType == domain.ArgProposal || arg.ArgType == domain.ArgCalibration) {
			latest = arg
		}
	}
	return latest
}

// getCritiqueForAgent returns the critique targeted at a specific agent.
func (e *Engine) getCritiqueForAgent(critiques []*domain.Argument, agentID string) *domain.Argument {
	for _, c := range critiques {
		if c.TargetAgentID == agentID {
			return c
		}
	}
	return nil
}

// findAgent looks up an agent by ID.
func (e *Engine) findAgent(agents []*domain.AgentProfile, agentID string) *domain.AgentProfile {
	for _, a := range agents {
		if a.ID == agentID {
			return a
		}
	}
	return nil
}

// extractJSON tries to extract JSON from markdown code blocks or raw text.
func extractJSON(s string) string {
	if idx := strings.Index(s, "```json"); idx != -1 {
		start := idx + 7
		if end := strings.Index(s[start:], "```"); end != -1 {
			return strings.TrimSpace(s[start : start+end])
		}
	}
	if idx := strings.Index(s, "```"); idx != -1 {
		start := idx + 3
		if end := strings.Index(s[start:], "```"); end != -1 {
			return strings.TrimSpace(s[start : start+end])
		}
	}
	if start := strings.Index(s, "{"); start != -1 {
		if end := strings.LastIndex(s, "}"); end > start {
			return s[start : end+1]
		}
	}
	return s
}

// createAgents initializes agent profiles with assigned frameworks.
func (e *Engine) createAgents(config *domain.ExperimentConfig) []*domain.AgentProfile {
	agents := make([]*domain.AgentProfile, config.NumAgents)
	fws := config.Frameworks

	for i := 0; i < config.NumAgents; i++ {
		// Unique framework assignment when possible; round-robin only as fallback
		var fwID string
		if i < len(fws) {
			fwID = fws[i]
		} else {
			fwID = fws[i%len(fws)]
		}
		stance := domain.StancePro
		if i%2 == 1 {
			stance = domain.StanceCon
		}
		if i == config.NumAgents/2 {
			stance = domain.StanceNeut
		}

		// Initialize belief state as uniform distribution (1/d per dimension)
		dim := e.embeddingDim
		belief := make([]float64, dim)
		for d := range belief {
			belief[d] = 1.0 / float64(dim)
		}

		agents[i] = &domain.AgentProfile{
			ID:          fmt.Sprintf("agent_%d", i),
			Alias:       fmt.Sprintf("Agent_%c", 'A'+i),
			FrameworkID: fwID,
			Stance:      stance,
			BeliefState: belief,
		}
	}
	return agents
}

// updateBeliefs applies the belief update rule:
// B_i^{t+1} = B_i^t + α × Σ_j [B_j^t - B_i^t]
// with KL divergence constraints and [0,1] clamping.
func (e *Engine) updateBeliefs(session *domain.DebateSession, adj [][]int, alpha float64, klLimit float64) {
	for i, agent := range session.Agents {
		oldBelief := make([]float64, len(agent.BeliefState))
		copy(oldBelief, agent.BeliefState)

		var update []float64
		for d := range agent.BeliefState {
			var sum float64
			neighborCount := 0
			for j, other := range session.Agents {
				if adj[i][j] == 1 {
					sum += other.BeliefState[d] - agent.BeliefState[d]
					neighborCount++
				}
			}
			if neighborCount > 0 {
				update = append(update, alpha*sum)
			} else {
				update = append(update, 0.0)
			}
		}

		// Apply update
		for d := range agent.BeliefState {
			agent.BeliefState[d] += update[d]
		}

		// KL divergence constraint: if KL(old || new) > ε, scale back the update
		klDiv := klDivergence(oldBelief, agent.BeliefState)
		if klDiv > klLimit && klDiv > 0 {
			scale := klLimit / klDiv
			for d := range agent.BeliefState {
				agent.BeliefState[d] = oldBelief[d] + update[d]*scale
			}
		}

		// Clamp to [0, 1] as required by proposal: B_i^t ∈ [0, 1]
		for d := range agent.BeliefState {
			agent.BeliefState[d] = math.Max(0.0, math.Min(1.0, agent.BeliefState[d]))
		}
	}
}

// getVisibleArgs returns arguments visible to a given agent based on adjacency.
func (e *Engine) getVisibleArgs(allArgs []*domain.Argument, adj [][]int, agentID string) []*domain.Argument {
	agentIdx := -1
	for i := range adj {
		if fmt.Sprintf("agent_%d", i) == agentID {
			agentIdx = i
			break
		}
	}
	if agentIdx == -1 {
		return nil
	}

	var visible []*domain.Argument
	for _, arg := range allArgs {
		argAgentIdx := -1
		for i := range adj {
			if fmt.Sprintf("agent_%d", i) == arg.AgentID {
				argAgentIdx = i
				break
			}
		}
		if argAgentIdx >= 0 && adj[agentIdx][argAgentIdx] == 1 {
			visible = append(visible, arg)
		}
	}
	return visible
}

// getAgentHistory returns all past arguments from a specific agent.
func (e *Engine) getAgentHistory(allArgs []*domain.Argument, agentID string) []*domain.Argument {
	var history []*domain.Argument
	for _, arg := range allArgs {
		if arg.AgentID == agentID {
			history = append(history, arg)
		}
	}
	return history
}

// scoreComplexity uses LLM to evaluate question difficulty (1-10) and select
// the appropriate number of epistemic frameworks.
func (e *Engine) scoreComplexity(ctx context.Context, config *domain.ExperimentConfig, topic domain.DebateTopic) (*domain.ExperimentConfig, error) {
	allFWs := e.registry.All()

	complexityPrompt := loadPrompt("complexity.md")
	prompt := fmt.Sprintf("%s\n\nQUESTION: %s\nDOMAIN: %s\n\nRespond ONLY with valid JSON:\n{\"complexity\": 7, \"reasoning\": \"brief explanation\"}",
		complexityPrompt, topic.Question, topic.Domain)

	resp, err := e.llm.Chat(ctx, &domain.ChatRequest{
		Model:       config.ModelID,
		Messages:    []domain.ChatMessage{{Role: "user", Content: prompt}},
		Temperature: 0.1,
		MaxTokens:   256,
	})
	if err != nil {
		return config, fmt.Errorf("complexity scoring LLM call: %w", err)
	}

	if len(resp.Choices) == 0 {
		return config, nil
	}

	complexity, err := parseComplexity(resp.Choices[0].Message.Content)
	if err != nil {
		e.logger.Warn("Complexity JSON parse failed, using default", "raw", truncate(resp.Choices[0].Message.Content, 100), "fallback", complexity)
	}

	e.logger.Info("Complexity scored",
		"question", truncate(topic.Question, 80),
		"complexity", complexity,
	)

	// Select frameworks based on complexity
	var selectedFWs []string
	allIDs := config.Frameworks
	if len(allIDs) == 0 {
		allIDs = make([]string, len(allFWs))
		for i, fw := range allFWs {
			allIDs[i] = fw.ID()
		}
	}

	switch {
	case complexity < 4:
		if len(allIDs) > 5 {
			selectedFWs = allIDs[:5]
		} else {
			selectedFWs = allIDs
		}
	case complexity <= 7:
		if len(allIDs) > 10 {
			selectedFWs = allIDs[:10]
		} else {
			selectedFWs = allIDs
		}
	default:
		selectedFWs = allIDs
	}

	// Return adapted config
	adapted := *config // shallow copy
	adapted.Frameworks = selectedFWs
	adapted.NumAgents = len(selectedFWs) // align agent count with proposal: 5/10/17 by complexity
	return &adapted, nil
}

func parseComplexity(raw string) (int, error) {
	cleaned := raw
	if idx := strings.Index(raw, "{"); idx != -1 {
		if end := strings.LastIndex(raw, "}"); end > idx {
			cleaned = raw[idx : end+1]
		}
	}
	var result struct {
		Complexity int    `json:"complexity"`
		Reasoning  string `json:"reasoning"`
	}
	if err := json.Unmarshal([]byte(cleaned), &result); err != nil {
		for _, s := range strings.Fields(raw) {
			if n, err := strconv.Atoi(strings.TrimRight(s, ",.")); err == nil && n >= 1 && n <= 10 {
				return n, nil
			}
		}
		return 5, err
	}
	if result.Complexity < 1 || result.Complexity > 10 {
		return 5, nil
	}
	return result.Complexity, nil
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}

func generateID() string {
	return fmt.Sprintf("%d", time.Now().UnixNano())
}

// klDivergence computes KL(P || Q) between two belief distributions.
func klDivergence(p, q []float64) float64 {
	var kl float64
	eps := 1e-10
	for i := range p {
		pi := p[i] + eps
		qi := q[i] + eps
		kl += pi * math.Log(pi/qi)
	}
	return kl
}

// ============================================================
// Random Personas (T12: RANDOM_PERSONAS)
// ============================================================

// randomPersonas defines 17 generic professional personas used in T12.
// Loaded from prompts/personas.md at runtime.
var randomPersonas = loadPersonas()

// assignRandomPersonas assigns random personas to agents for T12.
// Stores persona in agent.Metadata["persona"] and marks agent.Metadata["persona_mode"] = "random".
func assignRandomPersonas(agents []*domain.AgentProfile) {
	for i, agent := range agents {
		persona := randomPersonas[i%len(randomPersonas)]
		if agent.Metadata == nil {
			agent.Metadata = make(map[string]string)
		}
		agent.Metadata["persona"] = persona
		agent.Metadata["persona_mode"] = "random"
	}
}

// buildPersonaPrompt generates a prompt for a random-persona agent (T12).
// Unlike framework prompts, this uses a generic professional persona instead
// of an epistemic framework with structured constraints.
func (e *Engine) buildPersonaPrompt(topic domain.DebateTopic, agent *domain.AgentProfile, phase domain.DebatePhase, round int, visibleArgs []*domain.Argument, history []*domain.Argument) string {
	persona := "You are a general-purpose debater."
	if agent.Metadata != nil {
		if p, ok := agent.Metadata["persona"]; ok && p != "" {
			persona = p
		}
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("[SYSTEM] %s\n\n", persona))
	sb.WriteString(fmt.Sprintf("DEBATE TOPIC: %s\n", topic.Question))
	sb.WriteString(fmt.Sprintf("YOUR STANCE: %s\n", agent.Stance))
	sb.WriteString(fmt.Sprintf("PHASE: %s | ROUND: %d\n\n", phase.String(), round))

	if len(visibleArgs) > 0 {
		sb.WriteString("VISIBLE ARGUMENTS FROM OTHER AGENTS:\n")
		for _, arg := range visibleArgs {
			sb.WriteString(fmt.Sprintf("- [%s] %s\n", arg.Stance, truncate(arg.Content, 300)))
		}
		sb.WriteString("\n")
	}

	if len(history) > 0 {
		sb.WriteString("YOUR PREVIOUS ARGUMENTS:\n")
		for _, arg := range history {
			sb.WriteString(fmt.Sprintf("- [%s] %s\n", arg.Stance, truncate(arg.Content, 300)))
		}
		sb.WriteString("\n")
	}

	sb.WriteString("Respond with your argument in JSON format:\n")
	sb.WriteString(`{"content": "...", "stance": "PRO|CON|NEUTRAL", "evidence": ["..."], "confidence": 0.0-1.0}` + "\n")

	return sb.String()
}
