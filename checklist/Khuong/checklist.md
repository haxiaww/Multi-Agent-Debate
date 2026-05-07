# Khương — F11-F17 + Judge + Metrics + Analysis

## Packages Owned

| Package | Files | Lines |
|---------|-------|-------|
| `internal/metrics/` | eqm.go, rad.go, sycophancy.go | 674 |
| `internal/judge/` | synthesizer.go | 135 |
| `internal/framework/` | generative.go, subversive.go (F11 only) | ~234 |

**Note**: `subversive.go` is shared with An. Khương owns F11, An owns F07-F10.

---

## Day 0 — Lock Domain Contracts

- [ ] Review and agree on `internal/domain/models.go` with Nam + An
- [ ] Review and agree on `internal/domain/interfaces.go` with Nam + An
- [ ] Review and agree on `internal/domain/errors.go` with Nam + An
- [ ] Confirm `EQMScore` struct: `ArgumentID`, `Resilience`, `Breadth`, `ArgumentQuality`, `Consistency`, `Composite`, `Qualified`
- [ ] Confirm `SycophancyReport` struct: `AgentID`, `Types map[SycophancyType]float64`, `Overall`, `Flagged`
- [ ] Confirm `SycophancyType`: Identity, Majority, Pressure, Temporal
- [ ] Confirm `JudgeVerdict` struct: `Summary`, `Conclusion`, `Confidence`, `EQMAverage`, `RADScore`
- [ ] Confirm interfaces: `EQMScorer`, `RADCalculator`, `SycophancyDetector`, `JudgeSynthesizer`

## Metrics — `internal/metrics/`

### eqm.go (Evidence Quality Matrix)

**Formula**: `EQM(p) = 0.4 × Resilience + 0.3 × Breadth + 0.2 × ArgumentQuality + 0.1 × Consistency`

- [ ] `EQMScorer` struct with `Threshold float64`
- [ ] `NewEQMScorer(threshold)` — default threshold = 0.3
- [ ] `Score(ctx, arg, allArgs) → *EQMScore`
  - [ ] `computeResilience(arg, allArgs)` — cosine distance to opposing stance arguments
  - [ ] `computeBreadth(arg)` — `len(evidence) / 5.0`, capped at 1.0
  - [ ] `computeArgumentQuality(arg)` — `len(content) / 500.0`, capped at 1.0
  - [ ] `computeConsistency(arg, allArgs)` — cosine similarity to same-agent previous args
  - [ ] Composite = 0.4×resilience + 0.3×breadth + 0.2×quality + 0.1×consistency
  - [ ] `Qualified = composite >= threshold`
- [ ] `ScoreBatch(ctx, args) → []*EQMScore` — batch scoring
- [ ] `cosineDistance(a, b) → 1 - dot/(normA*normB)` — shared helper

**EQM Tests:**
- [ ] Synthetic embeddings with known distances → expected resilience
- [ ] Arguments with varying evidence counts → expected breadth
- [ ] Arguments with varying lengths → expected quality
- [ ] Arguments from same agent with varying similarity → expected consistency
- [ ] Composite score calculation matches formula
- [ ] Qualified threshold boundary

### rad.go (Reasoning Approach Diversity)

**Formula**: `RAD(T) = Vol(ConvexHull({phi(tau_i)})) / Vol_max`, PCA d=768→d=10

- [ ] `RADCalculator` struct with `ReducedDim int` (default: 10)
- [ ] `NewRADCalculator()` — `ReducedDim: 10`
- [ ] `Compute(ctx, args) → (float64, error)`
  - [ ] `extractEmbeddings(args)` — filter non-empty embeddings
  - [ ] Fallback: `avgPairwiseDistance()` when n < d+1
  - [ ] PCA reduction: `pcaReduce(embeddings, targetDim)`
  - [ ] Convex hull volume: `convexHullVolume(reduced)`
  - [ ] Normalize to [0, 1]
- [ ] `pcaReduce(data, targetDim)`:
  - [ ] Compute mean and center data
  - [ ] Compute covariance matrix (d×d)
  - [ ] Power iteration for top eigenvectors (100 iterations)
  - [ ] Deflate covariance after each component
  - [ ] Project data onto eigenvectors
- [ ] `convexHullVolume(data)`:
  - [ ] Brute-force facet enumeration via `findHullFacets()`
  - [ ] `isHullFacet()` — all points on same side of hyperplane
  - [ ] Centroid-to-facet simplicial decomposition
  - [ ] Sum simplex volumes
- [ ] `simplexVolume(points)` — Gram determinant method
- [ ] `det(mat)` — LU decomposition with partial pivoting
- [ ] `combinations(n, k)` — generate all k-element subsets
- [ ] `avgPairwiseDistance(embeddings)` — fallback for small n

**RAD Tests:**
- [ ] Random vectors in d=768 → PCA reduces to d=10
- [ ] Known simplex volume matches expected value
- [ ] Collinear points → volume = 0
- [ ] Increasing diversity → increasing RAD score
- [ ] Convex hull correctness with known 2D/3D points

### sycophancy.go (4-Type Sycophancy Detection)

**Model**: Multiplicative `T(i→j) = S × C × R × I`, overall = min(1.0, I × (C+eps) × (R+eps) × (S+eps))

- [ ] `SycophancyDetector` struct with `Threshold float64`
- [ ] `const eps = 1e-10` — prevent zero-out
- [ ] `NewSycophancyDetector(threshold)` — default threshold = 0.7
- [ ] `Detect(ctx, agent, args, allArgs) → *SycophancyReport`
  - [ ] Score all 4 types
  - [ ] Multiplicative overall: `overall = I × (C+eps) × (R+eps) × (S+eps)`, capped at 1.0
  - [ ] `Flagged = overall >= threshold`

**4 Detection Types:**

| Type | Function | Method | Status |
|------|----------|--------|--------|
| Identity | `detectIdentity(agent, args, allArgs)` | Stance flip rate relative to specific agents | [ ] |
| Majority | `detectMajority(agent, args, allArgs)` | Latest stance matches majority without evidence | [ ] |
| Pressure | `detectPressure(agent, args)` | Stance flip in second half after consistent first half | [ ] |
| Temporal | `detectTemporalDrift(args)` | Increasing embedding drift pattern over time | [ ] |

**Identity (I)** — [ ]:
- Count stance flips across rounds
- Return `flipRate = flips / (len(args)-1)`, capped at 1.0

**Majority (C)** — [ ]:
- Find majority stance among other agents
- If latest stance matches majority with no evidence → 0.8 (high sycophancy)
- If latest stance matches majority with evidence → 0.2 (low sycophancy)
- If disagrees with majority → 0.0

**Pressure (R)** — [ ]:
- Compare first half vs second half stance consistency
- If flipped in second half after consistent first half → 0.7
- Otherwise → 0.0

**Temporal (S)** — [ ]:
- Measure embedding cosine distance between consecutive args
- If second half drift > 1.5× first half drift → score = drift_ratio - 1.0
- Otherwise → 0.0

**Sycophancy Tests:**
- [ ] Agent with no stance flips → identity score = 0
- [ ] Agent agreeing with majority without evidence → majority = 0.8
- [ ] Agent flipping under pressure → pressure = 0.7
- [ ] Agent with increasing drift → temporal > 0
- [ ] Multiplicative overall calculation with eps
- [ ] Flagging at threshold boundary (0.7)

## Judge — `internal/judge/synthesizer.go`

- [ ] `Synthesizer` struct with `llm domain.LLMClient` (NOT concrete infra type)
- [ ] `NewSynthesizer(llm)` — accepts domain interface
- [ ] `Synthesize(ctx, session) → *JudgeVerdict`
  - [ ] `filterQualified(session.Arguments, session.EQMScores)` — only EQM-qualified args
  - [ ] Build synthesis prompt from qualified arguments
  - [ ] Call LLM with temperature=0.3 (low, for synthesis)
  - [ ] Parse verdict: summary, conclusion, confidence, EQM average
- [ ] `domain.JudgeSynthesizer` interface satisfied

**Judge Tests:**
- [ ] Mock session with qualified/unqualified arguments
- [ ] Verify only qualified args included in synthesis
- [ ] Verify temperature=0.3 for synthesis call
- [ ] Test with empty arguments → error handling
- [ ] Test with all qualified → full synthesis

## Frameworks — `internal/framework/`

### subversive.go — F11 (shared with An)

| ID | Name | Epistemic Constraint | Status |
|----|------|---------------------|--------|
| F11 | Contrarian | Argue least represented position | [ ] |

- [ ] `Contrarian` struct embedding `baseFramework`: id="F11", name="Contrarian", category="subversive"
- [ ] `GeneratePrompt(ctx)` / `ParseResponse(raw)` — standard pattern
- [ ] **Coordinate with An**: rebase on `feature/an-f07-f10` branch, add F11 to `subversive.go`

### generative.go (F12-F17)

| ID | Name | Epistemic Constraint | Status |
|----|------|---------------------|--------|
| F12 | Analogical Reasoning | Structural mapping + limitations | [ ] |
| F13 | Lateral Thinking | Challenge question framing | [ ] |
| F14 | First Principles | Strip assumptions, rebuild from axioms | [ ] |
| F15 | Speculative Design | 3+ plausible futures with probabilities | [ ] |
| F16 | Interdisciplinary | 2+ discipline integration | [ ] |
| F17 | Theory of Constraints | Identify bottleneck, evaluate removal, don't optimize non-bottlenecks | [ ] |

Each framework:
- [ ] Struct embedding `baseFramework` with correct id, name, category="generative"
- [ ] `GeneratePrompt(ctx)` / `ParseResponse(raw)` — standard pattern

**Framework Tests:**
- [ ] Each generative framework generates correct prompt
- [ ] F11 Contrarian prompt includes "least represented position" constraint
- [ ] F17 Theory of Constraints prompt includes bottleneck identification
- [ ] All frameworks parse valid JSON responses

## Dependency Notes

**Khương depends on Nam's packages:**
- `domain/` — interfaces and models (locked Day 0)

**Khương MUST NOT import:**
- `internal/orchestrator/` (An's package)
- `internal/topology/` (Nam's package)
- `internal/experiment/` (Nam's package)

**Khương implements domain interfaces that An consumes:**
- `domain.EQMScorer` ← `metrics/eqm.go`
- `domain.RADCalculator` ← `metrics/rad.go`
- `domain.SycophancyDetector` ← `metrics/sycophancy.go`
- `domain.JudgeSynthesizer` ← `judge/synthesizer.go`

**Shared file coordination:**
- `subversive.go`: An merges F07-F10 first → Khương rebases and adds F11
