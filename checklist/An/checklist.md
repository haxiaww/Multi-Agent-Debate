# An — Orchestrator + F01-F10 + Phase Pipeline

## Packages Owned

| Package | Files | Lines |
|---------|-------|-------|
| `internal/orchestrator/` | engine.go, phase.go | 427 |
| `internal/framework/` | framework.go, parser.go, analytical.go, subversive.go (F07-F10) | ~440 |

**Note**: `subversive.go` is shared with Khương. An owns F07-F10, Khương owns F11.

---

## Day 0 — Lock Domain Contracts

- [ ] Review and agree on `internal/domain/models.go` with Nam + Khương
- [ ] Review and agree on `internal/domain/interfaces.go` with Nam + Khương
- [ ] Review and agree on `internal/domain/errors.go` with Nam + Khương
- [ ] Confirm `Framework` interface: `ID()`, `Name()`, `Category()`, `EpistemicConstraint()`, `GeneratePrompt()`, `ParseResponse()`
- [ ] Confirm `FrameworkRegistry` interface: `Register()`, `Get()`, `All()`, `ByCategory()`
- [ ] Confirm `FrameworkContext` struct: `Topic`, `Agent`, `Phase`, `Round`, `Arguments`, `Adjacency`, `History`
- [ ] Confirm `FrameworkResponse` struct: `Content`, `Stance`, `Evidence`

## Framework System — `internal/framework/`

### framework.go (Registry + Base + Prompt Builder)
- [ ] `baseFramework` struct: `id`, `name`, `category`, `epistemicConstraint`
- [ ] `baseFramework` methods: `ID()`, `Name()`, `Category()`, `EpistemicConstraint()`
- [ ] `Registry` struct: `map[string]domain.Framework`
- [ ] `Registry.Register(fw)` / `Get(id)` / `All()` / `ByCategory(cat)`
- [ ] `RegisterAll()` — registers all 17 frameworks (F01-F17)
- [ ] `buildPrompt(fw, ctx)` — generates LLM prompt from framework + context
- [ ] `formatVisibleArgs(args, agentID, anonymize)` — Phase 2 anonymization support
  - When `anonymize == true` (Phase == PhaseStarAnon): replace agent IDs with Agent_A, Agent_B, ...
  - When `anonymize == false`: show real agent IDs

### parser.go (JSON Response Parser)
- [ ] `parseJSONResponse(raw) → *FrameworkResponse`
- [ ] Parse `content`, `stance`, `evidence` from LLM JSON output
- [ ] Graceful fallback on malformed JSON

### analytical.go (F01-F06)

| ID | Name | Epistemic Constraint | Status |
|----|------|---------------------|--------|
| F01 | Formal Logic | Valid inference rules only, no appeal to authority | [ ] |
| F02 | Statistical Reasoning | Must reference base rates, confidence intervals | [ ] |
| F03 | Causal Inference | Counterfactual or mechanism required per claim | [ ] |
| F04 | Comparative Analysis | 2+ alternatives with explicit criteria | [ ] |
| F05 | Meta-Analysis | Aggregate evidence quality, report heterogeneity | [ ] |
| F06 | Temporal Reasoning | Temporal context grounding required | [ ] |

Each framework:
- [ ] Struct embedding `baseFramework` with correct id, name, category="analytical"
- [ ] `GeneratePrompt(ctx) → string` — delegates to `buildPrompt()`
- [ ] `ParseResponse(raw) → *FrameworkResponse` — delegates to `parseJSONResponse()`

### subversive.go (F07-F10) — shared file with Khương

| ID | Name | Epistemic Constraint | Status |
|----|------|---------------------|--------|
| F07 | Devil's Advocate | Steel-man the opposing view | [ ] |
| F08 | Red Team | Find logical fallacies, hidden assumptions | [ ] |
| F09 | Edge Case Explorer | 3+ edge cases per argument | [ ] |
| F10 | Stress Test | Worst-case scenario validation | [ ] |

Each framework:
- [ ] Struct embedding `baseFramework` with correct id, name, category="subversive"
- [ ] `GeneratePrompt(ctx)` / `ParseResponse(raw)` — standard pattern

**Important**: Coordinate with Khương on `subversive.go`. An works on branch `feature/an-f07-f10`, merges first. Khương rebases and adds F11.

### Framework Tests
- [ ] Each framework generates correct prompt with context
- [ ] Each framework parses valid JSON response
- [ ] Each framework handles malformed response gracefully
- [ ] Registry: register, get, all, byCategory
- [ ] `formatVisibleArgs` anonymizes when `anonymize=true`
- [ ] `formatVisibleArgs` shows real IDs when `anonymize=false`

## Orchestrator — `internal/orchestrator/`

### engine.go (Main Debate Loop)
- [ ] `Engine` struct uses **domain interfaces** (not concrete types):
  - `llm domain.LLMClient`
  - `embedder domain.EmbeddingClient`
  - `topology domain.TopologyBuilder`
  - `registry domain.FrameworkRegistry`
  - `eqm domain.EQMScorer`
  - `rad domain.RADCalculator`
  - `sycophancy domain.SycophancyDetector`
  - `judge domain.JudgeSynthesizer`
- [ ] `NewEngine(llm, embedder, topo, registry, eqm, rad, syco, judge, logger)`
- [ ] `RunDebate(ctx, config, topic) → *DebateSession`
  - [ ] Create session with agents (round-robin framework assignment)
  - [ ] Create PhasePipeline
  - [ ] Loop through config.Phases:
    - [ ] Assign hard constraints if `phaseConfig.HardConstraint`
    - [ ] Build topology via `e.topology.BuildTopology(type, agents)`
    - [ ] Run `phaseConfig.Rounds` rounds per phase
    - [ ] EQM scoring after each phase (if threshold > 0)
    - [ ] Belief update: `updateBeliefs(session, adj, alpha, klLimit)`
    - [ ] Sycophancy detection per agent per phase
    - [ ] Clear hard constraints after phase
  - [ ] Judge synthesis at Phase 4
  - [ ] RAD computation on final arguments
  - [ ] Set session status = StatusComplete

### engine.go — `runPhaseRound(ctx, session, adj, config)`
- [ ] For each agent:
  - [ ] Get framework from registry
  - [ ] Get visible args (filtered by adjacency)
  - [ ] Build `FrameworkContext` with topic, agent, phase, round, visible args, history
  - [ ] Generate prompt → call LLM → parse response
  - [ ] Embed the argument content
  - [ ] Create `Argument` with id, agent, phase, round, content, stance, evidence, embedding

### engine.go — `updateBeliefs(session, adj, alpha, klLimit)`
- [ ] Formula: `B_i^{t+1} = B_i^t + alpha × sum_neighbors[B_j^t - B_i^t]`
- [ ] KL divergence constraint: if `KL(old || new) > klLimit`, scale back update
- [ ] Clamp to [0, 1]: `math.Max(0, math.Min(1, x))` for each dimension

### engine.go — `klDivergence(p, q)`
- [ ] `KL(P || Q) = sum_i [(p_i + eps) * log((p_i + eps) / (q_i + eps))]`
- [ ] eps = 1e-10 to avoid log(0)

### engine.go — `getVisibleArgs(allArgs, adj, agentID)`
- [ ] Filter arguments by adjacency matrix (agent can only see connected agents' args)

### engine.go — `getAgentHistory(allArgs, agentID)`
- [ ] Return all past arguments from a specific agent

### phase.go (Phase Pipeline + Hard Constraints)
- [ ] `PhasePipeline` struct with `Phases []PhaseConfig`
- [ ] `AssignHardConstraints(agents)` — 60% DEFEND, 25% REVISE, 15% CONCEDE
- [ ] Set `agent.ConstraintLocked = true`
- [ ] `ClearHardConstraints(agents)` — reset to empty/false
- [ ] `ValidatePhaseTransition(scores, threshold)` — at least 50% qualified

### Orchestrator Tests
- [ ] Mock all domain interfaces (EQM, RAD, Sycophancy, Judge, LLM, Embedder)
- [ ] Test 5-phase pipeline with mock topology
- [ ] Test belief update with known adjacency + beliefs
- [ ] Test KL divergence scaling
- [ ] Test [0,1] clamping
- [ ] Test hard constraint assignment distribution
- [ ] Test sycophancy detection loop

## Dependency Notes

**An depends on Nam's packages:**
- `domain/` — interfaces and models (locked Day 0)
- `topology/` — `TopologyBuilder` interface implementation
- `infra/` — `LLMClient`, `EmbeddingClient` implementations

**An codes against Khương's interfaces (no import):**
- `domain.EQMScorer` — implemented by Khương's `metrics/eqm.go`
- `domain.RADCalculator` — implemented by Khương's `metrics/rad.go`
- `domain.SycophancyDetector` — implemented by Khương's `metrics/sycophancy.go`
- `domain.JudgeSynthesizer` — implemented by Khương's `judge/synthesizer.go`

**An MUST NOT import:**
- `internal/metrics/`
- `internal/judge/`

Use mock implementations in tests.
