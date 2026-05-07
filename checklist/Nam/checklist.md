# Nam — Infra + Topology + Experiment Runner

## Packages Owned

| Package | Files | Lines |
|---------|-------|-------|
| `internal/infra/` | vllm.go, redis.go, temporal.go | 247 |
| `internal/topology/` | topology.go, null.go, sparse.go, star.go, edws.go, fully_connected.go | 252 |
| `internal/config/` | config.go | 303 |
| `internal/experiment/` | runner.go | 144 |
| `internal/domain/` | models.go, interfaces.go, errors.go (LOCKED Day 0) | 389 |
| `cmd/epidebate/` | main.go | 109 |

---

## Day 0 — Lock Domain Contracts

- [ ] Review and agree on `internal/domain/models.go` with An + Khương
- [ ] Review and agree on `internal/domain/interfaces.go` with An + Khương
- [ ] Review and agree on `internal/domain/errors.go` with An + Khương
- [ ] Confirm all structs: `AgentProfile`, `Argument`, `DebateSession`, `EQMScore`, `JudgeVerdict`, `ExperimentConfig`, `PhaseConfig`, `SycophancyReport`, `FrameworkContext`, `FrameworkResponse`, `DebateTopic`, `ChatRequest/Response`
- [ ] Confirm all interfaces: `Framework`, `FrameworkRegistry`, `TopologyBuilder`, `LLMClient`, `EmbeddingClient`, `EQMScorer`, `RADCalculator`, `SycophancyDetector`, `JudgeSynthesizer`
- [ ] Confirm `DebatePhase` enum: PhaseNull, PhaseSparseRandom, PhaseStarAnon, PhaseEDWS, PhaseJudge
- [ ] Confirm `HardConstraint` type: DEFEND, REVISE, CONCEDE
- [ ] Confirm `SycophancyType` enum: Identity, Majority, Pressure, Temporal

## Topology — `internal/topology/`

### topology.go (Builder/Factory)
- [ ] `Builder.BuildTopology(name, profiles) → adj matrix` — factory dispatching by name
- [ ] Support all 5 names: `"null"`, `"sparse_random"`, `"star"`, `"edws"`, `"fully_connected"`
- [ ] `zeroMatrix(n)` — helper for N×N zero matrix

### null.go (Phase 0)
- [ ] `Null.Build(profiles) → zeroMatrix(n)` — no connections
- [ ] `Null.Name() → "null"`

### sparse.go (Phase 1)
- [ ] `SparseRandom` with `Density: 0.3` (30% connection probability)
- [ ] Erdos-Renyi random graph generation
- [ ] Deterministic seed option for reproducibility in experiments
- [ ] `SparseRandom.Name() → "sparse_random"`

### star.go (Phase 2)
- [ ] `Star` topology — hub-spoke pattern
- [ ] `EnableAnon: true` — `assignAnonymousAliases()` maps agent IDs to Agent_A, Agent_B, etc.
- [ ] `Star.Name() → "star"`

### edws.go (Phase 3)
- [ ] `EDWS` struct with `K: 3`, `DistanceThreshold: 0.3`
- [ ] `epistemicDistance(a, b) → 1 - cosine_similarity` — pairwise cosine distance
- [ ] Sort neighbors by distance descending, connect top-K above threshold
- [ ] `EDWS.Name() → "edws"`

### fully_connected.go (Ablation — T4)
- [ ] `FullyConnected.Build()` — all-to-all except self-loops
- [ ] `FullyConnected.Name() → "fully_connected"`

### Topology Tests
- [ ] Null: verify zero matrix for n=6
- [ ] SparseRandom: verify ~30% density, reproducible with seed
- [ ] Star: verify hub connectivity, anonymous aliases assigned
- [ ] EDWS: verify K=3 connections, cosine distance correctness
- [ ] FullyConnected: verify all pairs connected except diagonal

## Infra — `internal/infra/`

### vllm.go (vLLM Client)
- [ ] `NewVLLMClient(baseURL, apiKey, chatModel, embeddingModel)` — uses openai-go SDK
- [ ] `Chat(ctx, *ChatRequest) → *ChatResponse` — POST `/v1/chat/completions`
- [ ] `Embed(ctx, texts) → [][]float64` — POST `/v1/embeddings`
- [ ] `EmbedSingle(ctx, text) → []float64` — convenience wrapper
- [ ] `convertChatResponse()` — maps SDK response to domain.ChatResponse
- [ ] Implements `domain.LLMClient` and `domain.EmbeddingClient` interfaces

### redis.go (Session Store)
- [ ] `NewRedisStore(addr, password, db)` — go-redis client
- [ ] `Ping(ctx)` — connectivity check
- [ ] `SaveSession(ctx, session)` / `GetSession(ctx, id)` — JSON serialize/deserialize
- [ ] `SaveBeliefState(ctx, sessionID, agentID, round, beliefs)` — per-round belief audit
- [ ] `GetBeliefState(ctx, sessionID, agentID, round)` — belief retrieval
- [ ] `Close()` — graceful shutdown

### temporal.go (Workflow Engine)
- [ ] `TemporalWorker` stub: `NewTemporalWorker(host, namespace, taskQueue)`
- [ ] `Start()` — TODO: connect to Temporal server, register workflows
- [ ] `Stop()` — TODO: graceful shutdown

### Infra Tests
- [ ] vLLM: mock HTTP server for chat + embeddings
- [ ] Redis: test container or miniredis for session store
- [ ] Verify `domain.LLMClient` interface satisfaction
- [ ] Verify `domain.EmbeddingClient` interface satisfaction

## Config — `internal/config/config.go`

- [ ] `Config` struct: VLLM, Redis, Temporal, Debate, Log sections
- [ ] `DebateConfig`: NumAgents=6, MaxRounds=5, EQMThreshold=0.3, BeliefAlpha=0.1, KLDivergenceLimit=2.0, SycophancyThreshold=0.7
- [ ] `Load()` — read from env vars with defaults
- [ ] `GetExperimentConfigs()` — returns T1-T12 array
- [ ] `defaultPhases()` — rounds 1/2/2/3/1 with correct topology types
- [ ] `flatPhases()` — all fully_connected for T4 ablation
- [ ] `noEDWSPhases()` — sparse_random replaces EDWS for T5 ablation
- [ ] `allFrameworkIDs()` — generates F01..F17 (17 IDs)

## Experiment Runner — `internal/experiment/runner.go`

- [ ] `Runner` struct with logger, config, infra dependencies
- [ ] `Run(ctx, experimentID, topic)` — load config, create engine, run debate, collect results
- [ ] Engine construction: wire Nam's infra + topology with An's orchestrator + Khương's metrics/judge
- [ ] Result serialization and storage
- [ ] Error handling and logging

## CLI — `cmd/epidebate/main.go`

- [ ] Parse CLI flags: `run -e T1`, `list`, etc.
- [ ] Load config from env
- [ ] Initialize infra (vLLM, Redis)
- [ ] Initialize topology builder
- [ ] Initialize framework registry (call `framework.RegisterAll()`)
- [ ] Initialize metrics (EQM, RAD, Sycophancy)
- [ ] Initialize judge
- [ ] Create engine and run experiment

## Integration Notes

- Nam's code has **zero dependencies** on An's or Khương's packages
- An and Khương depend on Nam's `domain/` interfaces
- Nam wires everything together in `experiment/runner.go` and `cmd/epidebate/main.go`
- Must provide concrete implementations of all domain interfaces to the engine
