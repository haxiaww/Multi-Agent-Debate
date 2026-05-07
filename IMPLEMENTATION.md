# EpiDebate — Implementation Documentation

Complete documentation of all implemented modules, structures, and algorithms in the EpiDebate codebase.

---

## Project Overview

**Module**: `github.com/Ripefog/EpiDebate`
**Language**: Go 1.24.0
**Architecture**: 5-layer multi-agent debate pipeline with phase-specific topology, epistemic measurement, and structured opposition.

### Dependencies

| Package | Version | Purpose |
|---------|---------|---------|
| `openai/openai-go` | v1.12.0 | vLLM client (OpenAI-compatible API) |
| `redis/go-redis` | v9.7.0 | Session & belief state persistence |
| `spf13/cobra` | v1.8.1 | CLI framework |
| `go.temporal.io/sdk` | v1.42.0 | Durable workflow orchestration |

---

## Directory Structure

```
EpiDebate/
├── cmd/epidebate/main.go              # CLI: serve, run, benchmark, list
├── internal/
│   ├── domain/
│   │   ├── models.go                  # Core data models, enums, structs
│   │   ├── interfaces.go              # All abstract interfaces
│   │   └── errors.go                  # Custom error types
│   ├── config/
│   │   └── config.go                  # Config + T1-T12 experiment configs
│   ├── topology/
│   │   ├── topology.go                # Factory / builder
│   │   ├── null.go                    # Phase 0: Fully disconnected
│   │   ├── sparse.go                  # Phase 1: Sparse random k=2
│   │   ├── star.go                    # Phase 2: Star (Professor hub)
│   │   ├── edws.go                    # Phase 3: Epistemic distance-weighted k=3
│   │   ├── anti_edws.go               # Ablation: inverted EDWS (similar agents)
│   │   └── fully_connected.go         # Baseline: fully connected graph
│   ├── infra/
│   │   ├── vllm.go                    # vLLM client (chat + embeddings)
│   │   ├── redis.go                   # Redis session store
│   │   └── temporal.go                # Temporal.io workflow + activities
│   ├── framework/
│   │   ├── framework.go               # Registry + prompt builder + anonymization
│   │   ├── parser.go                  # JSON response parser
│   │   ├── analytical.go              # F01-F08 (Critical Thinking → SWOT+Cross)
│   │   ├── subversive.go              # F09-F12 (Inversion → Devil's Advocate)
│   │   └── generative.go              # F13-F17 (Socratic → Theory of Constraints)
│   ├── orchestrator/
│   │   ├── engine.go                  # Phase-specific debate loop + Professor Adversarius
│   │   └── phase.go                   # Phase pipeline + hard constraint assignment
│   ├── metrics/
│   │   ├── eqm.go                     # Evidence Quality Matrix (LLM-as-judge)
│   │   ├── rad.go                     # Reasoning Approach Diversity (PCA + convex hull)
│   │   ├── sycophancy.go              # 4-type sycophancy detection
│   │   ├── edr.go                     # Effective Debate Rounds
│   │   └── sti.go                     # Sycophancy Topology Index
│   ├── judge/
│   │   └── synthesizer.go             # Structured verdict with phase-separated context
│   ├── experiment/
│   │   └── runner.go                  # T1-T12 execution
│   ├── dataset/
│   │   └── loader.go                  # 8 dataset loaders + evaluation
│   └── benchmark/
│       └── runner.go                  # Benchmark CLI: dataset × config × samples
├── .env.example
├── go.mod
├── Makefile
├── Dockerfile
├── README.md
├── IMPLEMENTATION.md                  # This file
└── EpiDebate_Architecture.drawio      # Architecture diagram
```

---

## Layer 1: Domain Models (`internal/domain/`)

### `models.go` — Core Data Structures

#### Enums

| Type | Values | Usage |
|------|--------|-------|
| `DebatePhase` (int) | `PhaseNull=0`, `PhaseSparseRandom=1`, `PhaseStarAnon=2`, `PhaseEDWS=3`, `PhaseJudge=4` | Phase identification |
| `Stance` (string) | `StancePro`, `StanceCon`, `StanceNeut`, `StanceNone` | Agent position on topic |
| `HardConstraint` (string) | `Defend`, `Revise`, `Concede` | Phase 3 response type |
| `ArgType` (string) | `ArgProposal`, `ArgCalibration`, `ArgCritique`, `ArgResponse` | Phase-specific argument classification |
| `SessionStatus` (string) | `StatusRunning`, `StatusComplete`, `StatusFailed` | Session lifecycle |
| `SycophancyType` (string) | `SycophancyIdentity`, `SycophancyMajority`, `SycophancyPressure`, `SycophancyTemporal` | 4-type sycophancy taxonomy |

#### Core Structs

**`AgentProfile`** — Represents a debate agent:
- `ID`, `Alias` — Agent identification
- `FrameworkID` — Which of the 17 epistemic frameworks this agent uses
- `Stance` — Current position (PRO/CON/NEUTRAL)
- `BeliefState []float64` — 768-dimensional probabilistic belief vector
- `HardConstraint` — Phase 3 constraint (DEFEND/REVISE/CONCEDE)
- `ConstraintLocked bool` — Whether constraint is locked for current phase
- `Metadata map[string]any` — Extensible metadata

**`Argument`** — A single argument produced by an agent:
- `ID`, `AgentID`, `Phase`, `Round` — Identification
- `ArgType` — Phase-specific type (Proposal/Calibration/Critique/Response)
- `Content` — Main argument text
- `Stance` — PRO/CON/NEUTRAL
- `Evidence []string` — Supporting evidence list
- `ReasoningTrace` — Chain-of-thought extracted from `<reasoning>` tags
- `TargetAgentID` — For critiques (Phase 2): which agent is being critiqued
- `Weaknesses []string` — For critiques: specific weaknesses identified
- `Justification` — For calibrations/responses: why stance changed
- `Embedding []float64` — Sentence transformer embedding for EDWS/EQM/RAD

**`DebateSession`** — Complete debate state:
- `ID`, `Topic`, `Agents`, `Arguments` — Core data
- `PhaseRounds`, `CurrentPhase`, `CurrentRound` — Progress tracking
- `EQMScores []*EQMScore` — Quality scores per argument
- `JudgeVerdict *JudgeVerdict` — Final synthesis result
- `StartTime`, `EndTime`, `Status` — Lifecycle

**`EQMScore`** — Evidence Quality Matrix score:
- `Resilience` (weight 0.4) — Embedding distance to opposing arguments
- `Breadth` (weight 0.3) — LLM-as-judge: perspective coverage
- `ArgumentQuality` (weight 0.2) — LLM-as-judge: logical coherence
- `Consistency` (weight 0.1) — Embedding similarity to own past arguments
- `Composite` — Weighted sum of all four dimensions
- `Qualified bool` — Whether composite ≥ threshold (default 0.3)

**`JudgeVerdict`** — Structured synthesis output:
- `ExecutiveSummary` — 2-3 paragraph synthesis
- `CoreRecommendations []CoreRecommendation` — Only HIGH confidence (≥ 0.7)
- `ConfidenceMap map[string]float64` — Per-claim confidence scores
- `DissentingViews []DissentingView` — Minority reasoning preserved
- `Conclusion`, `Confidence` — Final assessment
- `EQMAverage`, `RADScore`, `ECSScore` — Debate quality metrics
- `SourceArgs []string` — IDs of arguments used in synthesis

**`ExperimentConfig`** — Configuration for T1-T12 ablation:
- `ID`, `Name`, `Description` — Identification
- `NumAgents` — How many agents (varies by config)
- `MaxRounds` — Maximum debate rounds
- `Phases []PhaseConfig` — Per-phase topology and settings
- `Frameworks []string` — Which frameworks to use
- `EQMThreshold`, `BeliefAlpha`, `KLLimit` — Tuning parameters
- `ModelID`, `Datasets []string` — Model and dataset constraints

### `interfaces.go` — Abstract Interfaces

| Interface | Methods | Purpose |
|-----------|---------|---------|
| `Topology` | `Build(profiles, args) ([][]int, error)`, `Name() string` | Graph topology builder |
| `TopologyBuilder` | `BuildTopology(name, profiles, args) ([][]int, error)` | Factory for topologies |
| `Framework` | `ID()`, `Name()`, `Category()`, `EpistemicConstraint()`, `GeneratePrompt(ctx) (string, error)`, `ParseResponse(raw) (*FrameworkResponse, error)` | Epistemic framework |
| `FrameworkRegistry` | `Register()`, `Get()`, `All()`, `ByCategory()` | Framework management |
| `EQMScorer` | `Score(ctx, arg, allArgs) (*EQMScore, error)`, `ScoreBatch(ctx, args) ([]*EQMScore, error)` | Quality scoring |
| `RADCalculator` | `Compute(ctx, args) (float64, error)` | Diversity measurement |
| `SycophancyDetector` | `Detect(ctx, agent, args, allArgs) (*SycophancyReport, error)` | Sycophancy detection |
| `ECSCalculator` | `Compute(ctx, session) (float64, error)` | Constraint satisfaction |
| `JudgeSynthesizer` | `Synthesize(ctx, session) (*JudgeVerdict, error)` | Final verdict |
| `LLMClient` | `Chat(ctx, *ChatRequest) (*ChatResponse, error)` | LLM chat completions |
| `EmbeddingClient` | `Embed(ctx, texts) ([][]float64, error)`, `EmbedSingle(ctx, text) ([]float64, error)` | Text embeddings |
| `Orchestrator` | `RunDebate(ctx, config, topic) (*DebateSession, error)` | Debate execution |

### `errors.go` — Custom Error Types

| Error | Fields | When Used |
|-------|--------|-----------|
| `ErrTopologyBuild` | Topology, Reason | Topology construction failure |
| `ErrFrameworkNotFound` | ID | Unknown framework requested |
| `ErrEQMThreshold` | Score, Threshold | Argument below quality threshold |
| `ErrSycophancyDetected` | AgentID, Type, Score | Sycophancy detected in agent |
| `ErrDebateFailed` | SessionID, Reason | Debate execution failure |
| `ErrVLLMRequest` | Endpoint, Status, Body | LLM API call failure |

---

## Layer 2: Configuration (`internal/config/`)

### `config.go`

**Environment-based configuration** with sensible defaults:

| Config Group | Fields | Defaults |
|-------------|--------|----------|
| `VLLMConfig` | `BaseURL`, `APIKey`, `ChatModel`, `EmbeddingModel` | `localhost:8000`, Nemotron models |
| `RedisConfig` | `Addr`, `Password`, `DB` | `localhost:6379`, no password, DB 0 |
| `TemporalConfig` | `Host`, `Namespace`, `TaskQueue` | `localhost:7233`, `default`, `EpiDebate` |
| `DebateConfig` | `DefaultAgents`, `EQMThreshold` | 6 agents, threshold 0.3 |

### 12 Experiment Configs (Proposal Section 7.4)

Each changes **only one variable** vs T1 (FULL) to isolate contribution:

| ID | Name | What Changes | Phase Topology |
|----|------|-------------|----------------|
| T1 | **FULL** | Baseline | Null → Sparse Anon k=2 → Star+Anon → EDWS k=3 |
| T2 | NO_PROFESSOR | Skip Phase 2 entirely | Null → Sparse Anon → *skip* → EDWS k=3 |
| T3 | NO_ANON | No anonymization in P1/P2 | Null → Sparse (no anon) → Star (no anon) → EDWS |
| T4 | ANTI_EDWS | Connect similar agents (inverted) | Null → Sparse → Star+Anon → Anti-EDWS k=3 |
| T5 | CORTEX_STYLE | Replicate CortexDebate MDM topology | Cortex-style MDM all phases |
| T6 | SPARSE_PHASE_0 | Sparse in Phase 0 (not null) | Sparse k=2 → Sparse k=2 → Star+Anon → EDWS |
| T7 | SPARSE_RANDOM | Random sparse in Phase 3 (not EDWS) | Null → Sparse → Star+Anon → Sparse Random k=3 |
| T8 | FULLY_CONNECTED | Standard MAD baseline (Du 2023) | Fully connected all phases |
| T9 | MAJORITY_VOTE | Same topology as T1, majority vote | Same as T1 (aggregation differs) |
| T10 | NO_TEMPORAL | No temporal context in prompts | Same as T1 (prompt differs) |
| T11 | 5_FRAMEWORKS | Only 5 frameworks (F01,F07,F10,F12,F17) | Same as T1 (framework count differs) |
| T12 | RANDOM_PERSONAS | Random prompts instead of frameworks | Same as T1 (framework type differs) |

**Hard constraint distribution** (Phase 3): 60% DEFEND, 25% REVISE, 15% CONCEDE.

---

## Layer 3: Topology (`internal/topology/`)

### `topology.go` — Factory

`BuildTopology(name, profiles, args)` dispatches to named topology implementations:
- `"null"` → `Null`
- `"sparse_random"` → `SparseRandom` (default k=2)
- `"star"` → `Star`
- `"edws"` → `EDWS` (default k=3)
- `"anti_edws"` → `AntiEDWS`
- `"fully_connected"` → `FullyConnected`
- `"cortex_style"` → `FullyConnected` (MDM-weighted, currently same as FC)

### `null.go` — Phase 0: Null Graph

Fully disconnected graph. All-zero NxN adjacency matrix. No agent sees any other agent's arguments. **Purpose**: maximize initial RAD by eliminating anchoring bias.

### `sparse.go` — Phase 1: Sparse Random k=2

**Erdos-Renyi G(n,k) model** with exact k connections per agent:
- Uses **Fisher-Yates shuffle** for unbiased random peer selection
- Each agent connects to exactly K random peers (default K=2)
- Configurable via `NewSparseRandomWithK(k)`
- Symmetric connections (if i→j then j→i)

### `star.go` — Phase 2: Star Topology

**Hub-spoke model** for Professor Adversarius:
- Random hub agent (Professor) sees all spokes
- All spokes see the hub
- Spokes do NOT see each other
- Assigns anonymous aliases ("Agent_A", "Agent_B", ...) for identity removal

### `edws.go` — Phase 3: Epistemic Distance-Weighted Sparse

**Core innovation**: connects each agent to the K most epistemically distant agents.

```
W(i → j) = 1 − CosSim(φ(τ_i), φ(τ_j))
```

Where φ(τ) is the sentence transformer embedding of the reasoning trace.

**Algorithm**:
1. Compute pairwise epistemic distances using argument embeddings
2. For each agent, find latest argument with non-empty embedding
3. Sort distances in **descending** order (most diverse first)
4. Connect to top-K (default K=3) above distance threshold (default 0.3)
5. Ensures agents see the most diverse perspectives

### `anti_edws.go` — Ablation: Inverted EDWS

Same as EDWS but sorts distances in **ascending** order — connects most SIMILAR agents instead of most diverse. Used in T4 ablation to test whether diverse connections matter.

### `fully_connected.go` — Baseline

Complete graph. Every agent sees every other agent. Used in T8 (standard MAD baseline, Du et al. 2023).

---

## Layer 4: Frameworks (`internal/framework/`)

### `framework.go` — Registry & Prompt Builder

**Thread-safe registry** (`sync.RWMutex`) managing all 17 frameworks.

**`buildPrompt(f, ctx)`** constructs the LLM prompt with:
1. Framework name and epistemic constraint
2. Topic and domain
3. Assigned stance (PRO/CON/NEUTRAL)
4. Current phase and round
5. Visible arguments (anonymized if enabled)
6. Agent's own history
7. JSON output format specification

**`formatVisibleArgs()`** — Anonymizes agent identities when `EnableAnon=true`:
- Replaces agent IDs with "Agent_1", "Agent_2", etc.
- Removes framework identity markers
- Strips style markers

### `parser.go` — Response Parser

`parseJSONResponse(raw)` extracts structured data from LLM output:
- Tries ` ```json ` blocks first
- Falls back to bare `{ }` extraction
- Final fallback: raw text with NEUTRAL stance

### 17 Epistemic Frameworks (Proposal Section 4.3)

#### Analytical — F01-F08 (`analytical.go`)

| ID | Framework | Epistemic Constraint |
|----|-----------|---------------------|
| F01 | Critical Thinking | Must identify and test every hidden assumption before accepting any claim |
| F02 | Design Thinking | Must begin from user empathy and stakeholder needs, not from a proposed solution |
| F03 | Six Thinking Hats | Must completely separate six types of thinking (White/Red/Black/Yellow/Green/Blue) |
| F04 | SCAMPER | Must systematically apply all 7 transformations: Substitute, Combine, Adapt, Modify, Put to other use, Eliminate, Reverse |
| F05 | Systems Thinking | Must map stocks, flows, and feedback loops; no component analyzed in isolation |
| F06 | Lateral Thinking | Must use random entry or provocation technique; do NOT start from existing framing |
| F07 | First Principles | Must break down ALL assumptions and rebuild from fundamental axioms |
| F08 | SWOT + Cross | Must complete full SO/WO/ST/WT cross-analysis matrix |

#### Subversive — F09-F12 (`subversive.go`)

| ID | Framework | Epistemic Constraint |
|----|-----------|---------------------|
| F09 | Inversion | Must list all failure modes first, then invert each into success conditions |
| F10 | Bayesian | Must assign specific numerical probabilities; forbidden: vague "possibly", "likely" |
| F11 | Pre-Mortem | Must assume failure has ALREADY occurred and trace backward to root causes |
| F12 | Devil's Advocate | Must argue the strongest case AGAINST any proposal, including own previous proposals |

#### Generative — F13-F17 (`generative.go`)

| ID | Framework | Epistemic Constraint |
|----|-----------|---------------------|
| F13 | Socratic | Must expose assumptions through chains of questions; no direct claims allowed |
| F14 | Analogical | Must find structural analogy from a DIFFERENT domain; same-field analogies forbidden |
| F15 | Scenario Planning | Must create 2×2 scenario matrix with two key uncertainty axes; all four scenarios required |
| F16 | Root Cause Analysis | Must use Five Whys (5 levels deep) and Fishbone (People/Process/Technology/Environment) |
| F17 | Theory of Constraints | Must identify the single most limiting constraint before proposing any solutions |

**Martingale breaking**: KL(F_i ‖ F_j) > ε > 0 is guaranteed by the unique epistemic constraints, violating Martingale Condition 2 (identical priors).

---

## Layer 5: Orchestrator (`internal/orchestrator/`)

### `engine.go` — Central Debate Engine

**`Engine` struct** holds all dependencies: LLM client, embedder, topology builder, framework registry, EQM scorer, RAD calculator, sycophancy detector, judge synthesizer, logger.

#### `RunDebate(ctx, config, topic)` — Main Pipeline

```
1. scoreComplexity(question) → (complexity 1-10, []frameworkID)
   - score < 4: select 5 most relevant frameworks
   - score 5-7: select 10 frameworks
   - score > 8: use all 17 frameworks

2. createAgents(config) → []AgentProfile
   - Round-robin framework assignment
   - Alternating PRO/CON/NEUTRAL stances
   - 768-dim uniform belief state initialization

3. For each phase in config.Phases:
   a. Build phase-specific topology
   b. Assign hard constraints (Phase 3 only)
   c. Run phase-specific logic
   d. Score arguments with EQM
   e. Update beliefs (Bayesian)
   f. Detect sycophancy
   g. Check EQM threshold (PhasePipeline.ValidatePhaseTransition)

4. Judge synthesis → JudgeVerdict
5. Compute RAD (convex hull volume)
6. Compute ECS (constraint satisfaction)
```

#### Phase-Specific Methods

**`runPhase0()`** — Independent Proposals:
- 17 goroutines running in parallel (no cross-reading)
- Each agent uses its framework + epistemic constraint
- Extracts `<reasoning>` trace from LLM response
- Generates embeddings for each proposal

**`runPhase1Calibration()`** — Read-Only Calibration:
- Agents read 2 anonymous peers from Phase 0
- Prompt asks: "Did reading these change your view?"
- If `changed: false` → no update, Phase 0 RAD preserved
- If `changed: true` → must provide justification
- Output: `ArgType = ArgCalibration`

**`runPhase2Adversarius()`** — Professor Adversarius:
- Separate LLM role (not a framework agent)
- Receives ALL proposals (fully anonymized)
- **Hard constraints**:
  1. Must identify ≥ 2 specific weaknesses
  2. No "agree completely" language
  3. No generic "needs more research"
  4. Must reference specific parts of the argument
- Sends critique SEPARATELY to each agent
- Output: `ArgType = ArgCritique`

**`runPhase3Response()`** — DEFEND/REVISE/CONCEDE:
- Agent reads: 3 EDWS peers + own critique from Professor
- Constraint-specific rules:
  - **DEFEND**: Keep stance, provide stronger evidence
  - **REVISE**: MUST cite critique or EDWS insight
  - **CONCEDE**: MUST explain why, FORBIDDEN: "both are valid"
- Output: `ArgType = ArgResponse`

#### `computeECS()` — Epistemic Constraint Satisfaction

| Constraint | Check | Score |
|-----------|-------|-------|
| DEFEND | Agent kept original stance | 1.0 if yes, 0.3 if flipped |
| REVISE | Agent cited critique or peer insight | 1.0 if cited, 0.6 if partial, 0.2 if none |
| CONCEDE | Agent explained without equivocation | 1.0 if explained, 0.7 if weak, 0.2 if "both valid" |

Returns average across all agents.

#### `updateBeliefs()` — Bayesian Belief Update

```
B_i^{t+1} = B_i^t + α · Σ_{j ∈ N(i)} [B_j^t - B_i^t]
```

Subject to:
- KL(B_i^t ‖ B_i^{t+1}) ≤ ε (divergence constraint)
- B_i^t ∈ [0, 1] (probability clamping)
- ε-smoothing to prevent log(0)

### `phase.go` — Phase Pipeline

**`PhasePipeline`** manages phase transitions:
- `AssignHardConstraints(agents)` — Distributes 60% DEFEND, 25% REVISE, 15% CONCEDE
- `ClearHardConstraints(agents)` — Resets after Phase 3
- `ValidatePhaseTransition(scores, threshold)` — Requires ≥ 50% of arguments to meet EQM threshold before advancing

---

## Layer 6: Metrics (`internal/metrics/`)

### `eqm.go` — Evidence Quality Matrix

**EQM(p) = 0.4·Resilience + 0.3·Breadth + 0.2·ArgQuality + 0.1·Consistency**

| Dimension | Method | What It Measures |
|-----------|--------|-----------------|
| Resilience (×0.4) | Embedding cosine distance | How far the argument is from opposing arguments (further = more resilient) |
| Breadth (×0.3) | **LLM-as-judge** | How many distinct evidence dimensions the argument covers (0-1) |
| ArgQuality (×0.2) | **LLM-as-judge** | Logical coherence, evidence strength, argument structure (0-1) |
| Consistency (×0.1) | Embedding cosine similarity | Similarity with agent's own previous arguments |

**LLM-as-judge implementation**:
- Single LLM call per argument (temperature 0.1)
- Returns JSON: `{"breadth": 0.7, "breadth_reasoning": "...", "quality": 0.8, "quality_reasoning": "..."}`
- Fallback to rule-based scoring if LLM fails (Breadth: evidence count, Quality: content length)

**Filter**: Arguments with EQM < 0.3 are removed from synthesis.

### `rad.go` — Reasoning Approach Diversity

**Convex hull volume of reasoning traces in embedding space**.

**Algorithm**:
1. Extract all non-empty embeddings from arguments
2. **PCA reduction**: 768 → 10 dimensions (power iteration + deflation)
3. **Convex hull**: Find all facets via brute-force d-element subset enumeration
4. **Volume**: Decompose hull into simplices from centroid to each facet, sum volumes via Gram determinant

**Fallback**: If too few points for convex hull, uses average pairwise cosine distance.

**Mathematical details**:
- `pcaReduce()`: Mean centering → covariance matrix → power iteration for top-k eigenvectors → projection
- `convexHullVolume()`: Centroid decomposition → simplex volumes → sum
- `simplexVolume()`: Gram determinant method
- `det()`: LU decomposition with partial pivoting

### `sycophancy.go` — 4-Type Sycophancy Detection

**Multiplicative model**: `T = S_identity × S_majority × S_pressure × S_temporal`

| Type | Detection Method | Score Range |
|------|-----------------|-------------|
| Identity (S_identity) | Stance flip rate across rounds | 0.0-1.0 |
| Majority (S_majority) | Agent matches majority without evidence = 0.8, with evidence = 0.2 | 0.2-0.8 |
| Pressure (S_pressure) | Rapid stance change in later rounds | 0.0-0.7 |
| Temporal (S_temporal) | Embedding drift increases over time (2nd half > 1.5× 1st half) | 0.0-1.0 |

**Threshold**: Default 0.5. Agents above threshold are flagged.

### `edr.go` — Effective Debate Rounds

**Number of rounds before >80% of agents converge** to the same stance.

- Default convergence threshold: 0.8 (80%)
- Returns `maxRound` if convergence is never achieved (good — sustained diversity)

### `sti.go` — Sycophancy Topology Index

**STI = 0.6 × flipRate + 0.4 × embeddingDrift**

- `flipRate`: Proportion of agents whose stance changed from Phase 0 to final
- `embeddingDrift`: Average cosine distance between Phase 0 and Phase 3 embeddings per agent
- **Interpretation**: Low STI = topology resists sycophancy (good)

---

## Layer 7: Judge (`internal/judge/`)

### `synthesizer.go` — Structured Verdict Synthesizer

**Input**: Full debate context — Phase 0 proposals, Phase 1 calibrations, Phase 2 critiques, Phase 3 responses, EQM scores.

**Pipeline**:
1. Filter arguments meeting EQM threshold
2. Compute EQM average
3. Build structured phase-separated prompt
4. LLM synthesis (temperature 0.3, max 3000 tokens)
5. Parse structured JSON response

**Mandatory rules for Judge**:
- Do NOT select a winner
- Synthesize BEST ELEMENTS from all arguments
- PRESERVE dissenting views
- Evidence-based reasoning (every claim references specific arguments)

**Structured output**:
```json
{
  "executive_summary": "2-3 paragraph synthesis",
  "core_recommendations": [
    {"claim": "...", "confidence": 0.9, "evidence": ["..."], "source_phase": "Phase 0"}
  ],
  "confidence_map": {"claim_1": 0.9, "claim_2": 0.7},
  "dissenting_views": [
    {"agent_id": "...", "stance": "CON", "content": "...", "strength": 0.8}
  ],
  "conclusion": "final synthesized conclusion",
  "confidence": 0.85
}
```

**Core recommendations**: Only HIGH confidence (≥ 0.7) are retained.

**Fallback**: If JSON parsing fails, extracts conclusion from raw text.

---

## Layer 8: Infrastructure (`internal/infra/`)

### `vllm.go` — vLLM Client

Wraps OpenAI Go SDK with custom base URL pointing to vLLM server.

| Method | Endpoint | Purpose |
|--------|----------|---------|
| `Chat(ctx, *ChatRequest)` | `/v1/chat/completions` | Chat completions with role mapping |
| `Embed(ctx, texts)` | `/v1/embeddings` | Batch embeddings |
| `EmbedSingle(ctx, text)` | `/v1/embeddings` | Single text embedding |

Model routing by role:
- Framework agents + orchestrator: `Nemotron v3 Nano 30B`
- Judge synthesizer: `Nemotron v3 Super`

### `redis.go` — Redis Session Store

| Method | Key Format | TTL |
|--------|-----------|-----|
| `SaveSession` | `epidebate:session:{id}` | 24h |
| `GetSession` | `epidebate:session:{id}` | — |
| `SaveBeliefState` | `epidebate:beliefs:{session}:{agent}:{round}` | 24h |
| `GetBeliefState` | `epidebate:beliefs:{session}:{agent}:{round}` | — |

### `temporal.go` — Temporal.io Workflow

**`DebateWorkflow`** — Durable workflow with:
- `WorkflowExecutionTimeout`: 10 minutes
- `HeartbeatTimeout`: 60 seconds per activity
- `RetryPolicy`: Max 3 attempts, exponential backoff
- `TaskQueue`: "EpiDebate"

**Activities** (set at runtime via `RunDebateActivity` function variable):
- `RunDebateActivity(DebateRequest) → DebateResult`

**Request/Result types**:
- `DebateRequest`: ExperimentID, TopicID, Question, Domain, GroundTruth
- `DebateResult`: SessionID, ExperimentID, Conclusion, Confidence, EQMAverage, RADScore, Correct, LatencyMs

---

## Layer 9: Experiment & Benchmark

### `internal/experiment/runner.go`

**`Runner`** initializes all components and runs experiments:
- Creates VLLMClient, topology Builder, framework Registry (all 17), EQMScorer, RADCalculator, SycophancyDetector, JudgeSynthesizer
- `RunAll(ctx)` — Executes all T1-T12 configs
- `Run(ctx, expCfg)` — Runs single experiment, saves JSON to `data/results/`
- `RunSingle(ctx, expCfg, topic)` — Single debate for benchmarking

### `internal/dataset/loader.go`

**8 dataset loaders** implementing the `Dataset` interface:

| Dataset | Format | Evaluation Method |
|---------|--------|-------------------|
| MATH-500 | JSON/JSONL | Normalized answer matching (strips whitespace, extracts "the answer is" patterns) |
| MMLU-Pro | JSON/CSV | Letter extraction (A/B/C/D/E) |
| GPQA-Diamond | JSON | Case-insensitive exact match |
| HotpotQA | JSONL | Token-level F1 score (threshold ≥ 0.5) |
| ARC-Challenge | JSON | Exact match via GenericDataset |
| BIG-Bench-Hard | JSON | F1 via GenericDataset |
| TempQuestions | JSON | Exact match via GenericDataset |
| FreshQA | JSON | Includes match via GenericDataset |

**GenericDataset** — Configurable: name, domain, evalMode ("exact"/"f1"/"includes").

### `internal/benchmark/runner.go`

**`Runner`** executes benchmarks across datasets and experiment configurations:
- `Run(ctx, dataset, configID, dataPath, maxSamples)` — Single dataset × config
- `RunAllConfigs(ctx, dataset, dataPath, maxSamples)` — All T1-T12 for a dataset
- Outputs: JSON results + CSV comparison table
- Statistics: mean ± std for EQM, RAD, latency

---

## CLI (`cmd/epidebate/main.go`)

| Command | Flags | Description |
|---------|-------|-------------|
| `epidebate serve` | — | Start EpiDebate service (Temporal worker + HTTP API) |
| `epidebate run` | `-e T1` or `-e all` | Run experiment(s) |
| `epidebate benchmark` | `-d dataset`, `-f path`, `-c config`, `-n samples`, `-a all-configs` | Run benchmarks with summary table |
| `epidebate list` | — | List all experiment configs and datasets |

---

## Data Flow Summary

```
INPUT (IDE/MCP/Temporal)
    │
    ▼ DebateRequest {Problem, Domain, SessionID}
ORCHESTRATOR (Nano 30B)
    │ scoreComplexity → select frameworks → create agents
    ▼
PHASE 0: Null Graph
    │ 17 independent proposals (parallel goroutines)
    │ Output: ArgProposal {Content, ReasoningTrace, Embedding, Stance}
    ▼
PHASE 1: Sparse Random k=2 + Anonymization
    │ Each agent reads 2 anonymous peers → optional calibration
    │ Output: ArgCalibration {Content, Justification, ReasoningTrace}
    ▼
PHASE 2: Star — Professor Adversarius
    │ Professor critiques each proposal with hard constraints
    │ Output: ArgCritique {Content, Weaknesses[], TargetAgentID}
    ▼
PHASE 3: EDWS Sparse k=3
    │ Agent reads 3 diverse peers + own critique → DEFEND/REVISE/CONCEDE
    │ Output: ArgResponse {Content, Stance, Evidence, Justification}
    ▼
EQM SCORING
    │ 0.4·Resilience + 0.3·Breadth + 0.2·ArgQuality + 0.1·Consistency
    │ Filter: EQM < 0.3 → removed
    ▼
JUDGE SYNTHESIZER (Nemotron Super)
    │ Full phase-separated context → structured verdict
    │ Output: JudgeVerdict {ExecutiveSummary, CoreRecs[], ConfidenceMap, DissentingViews[]}
    ▼
METRICS COMPUTATION
    │ RAD (convex hull), ECS (constraint satisfaction), EDR, STI
    ▼
RESULT {Accuracy, EQMAvg, RAD, ECS, SycophancyRate, Latency}
```

---

## Martingale Breaking Proof

EpiDebate violates both Martingale convergence conditions:

1. **Condition 2 (identical priors) → VIOLATED by 17 frameworks**
   - KL(F_i ‖ F_j) > ε > 0 guaranteed by unique epistemic constraints
   - Each framework produces structurally different reasoning

2. **Condition 1 (symmetric update) → VIOLATED by Professor + EQM**
   - Professor Adversarius creates asymmetric adversarial pressure
   - EQM selects high-quality arguments, creating selective pressure
   - Phase-specific topology changes break symmetric update paths
