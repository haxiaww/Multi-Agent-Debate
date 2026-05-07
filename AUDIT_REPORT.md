# EpiDebate Proposal-to-Implementation Audit Report

**Date:** 2026-04-15 (v8 -- verification after user re-implementation)
**Proposal:** PROPOSAL.md v6.0 (March 2026)
**Codebase:** EpiDebate (Go, branch `feat/khuong`)
**Auditor:** Multi-Agent Review Team (8 expert perspectives)
**Previous audits:** v1–v5, v6 (post-massive rewrite), v7 (full re-read)

---

## Changelog v7 -> v8

User re-implemented fixes for the 2 HIGH-severity issues from v7. This verification confirms:

| # | Finding | v7 Severity | Status | Verification |
|---|---|---|---|---|
| HIGH-1 | Judge does NOT see framework identity | **HIGH** | **FIXED** | `formatArgWithIdentity()` resolves AgentID → (Alias, FrameworkID, Phase, ArgType, EQM). Test: `TestBuildStructuredPrompt_ContainsFrameworkID` PASS |
| HIGH-2 | Judge Core Rec filters by confidence, not EQM | **HIGH** | **FIXED** | `resolveSources()` maps rec → source args → EQM scores. Gate: `maxEQM >= 0.7`. Test: `TestParseStructuredVerdict_EQMGating` PASS |
| — | Sycophancy detector session-based API | **MEDIUM** | **FIXED** | `Detect(ctx, agent, session)` with all 4 types using phase-specific args. 12 sycophancy tests PASS |

**Additional changes in re-implementation:**
- `domain/models.go`: `CoreRecommendation` gained `SourceArgIDs`, `SourceFrameworkIDs`, `SourceEQMScores`, `EQMGatePassed`
- `domain/models.go`: `SycophancyReport` gained `FlaggedTypes map[SycophancyType]bool`
- `domain/interfaces.go`: `SycophancyDetector.Detect` signature updated
- `orchestrator/engine.go`: Sycophancy call updated, `flagged_types` added to log
- `judge/prompt.md`: Added `source_agent_ids` field to core_recommendations JSON schema
- `judge/synthesizer_test.go`: **NEW file** — 9 tests, 510 lines
- `metrics/metrics_test.go`: 12 new sycophancy tests added

**Build + Test:** `go build ./...` clean. 31 tests PASS (9 judge + 22 metrics).

---

## 1. Executive Verdict

**Overall faithfulness: FAITHFUL with measurable gaps -- score 94/100 (up from 90 in v7).**

v7's 2 HIGH-severity issues are now **FIXED**: Judge sees framework identity, and Core Rec gating uses EQM (not LLM confidence). Sycophancy detector properly rewritten with session-based API and comprehensive test coverage. Remaining gaps are MEDIUM/LOW severity and do not block paper validity for the core debate pipeline.

**Biggest strengths:**
1. Phase-specific topology pipeline matches proposal exactly
2. 17 frameworks with genuine epistemic constraints
3. RAD Monte Carlo in official mode with affine projection
4. Official STI with wrong-majority injection
5. RunMode enforcement across all subsystems
6. EQM Resilience critique-aware (fixed in v6)
7. **Judge now sees full framework identity provenance (fixed in v8)**
8. **Core Rec EQM-based gating with source provenance (fixed in v8)**
9. **Sycophancy detector: 4 types, session-based, independently flagged (fixed in v8)**

**Biggest remaining risks:**
1. **No statistical rigor framework** -- proposal requires 3-seed runs with bootstrap/Wilcoxon tests
2. **No token cost tracking** -- "Tokens per Correct Answer" metric missing
3. **No model routing** -- all agents use same model; proposal requires Nano/Super split
4. **No reasoning budget allocation** -- all frameworks get same compute budget
5. **No sycophancy check on Professor output** -- only framework agents checked
6. **Full linguistic anonymization not implemented** -- alias-level only

---

## 2. Proposal-to-Code Traceability Table

| # | Proposal Requirement | Section | Code Location | Status | Notes |
|---|---|---|---|---|---|
| 1 | 5 phases: Null->Sparse->Star->EDWS->Judge | 5.4 | `config.go:382-465` | **Exact match** | |
| 2 | Phase 0: Null Graph, no cross-reading | 5.4 Ph0 | `engine.go:327-396` | **Exact match** | |
| 3 | Phase 1: Sparse Random k=2, anonymized | 5.4 Ph1 | `engine.go:404-492` | **Partial match** | Alias-level only; no style/vocabulary stripping |
| 4 | Phase 2: Star + Professor, full anonymization | 5.4 Ph2 | `engine.go:531-609` | **Exact match** | FrameworkID removed |
| 5 | Phase 3: EDWS k=3, DEFEND/REVISE/CONCEDE | 5.4 Ph3 | `engine.go:640-766` | **Exact match** | |
| 6 | Phase 4: Judge sees full context + framework identity | 5.4 Ph4 | `synthesizer.go:formatArgWithIdentity()` | **Exact match** | **FIXED v8**: formatArgWithIdentity resolves AgentID → (Alias, FrameworkID, Phase, ArgType, EQM) |
| 7 | RAD = Vol(ConvexHull)/Vol_max in R^768 | 3.4 | `rad.go:81-134` | **Exact match** (official) | Monte Carlo + affine projection; Score uses AABB norm, LogScore uses hypercube |
| 8 | Embedding: all-mpnet-base-v2, d=768 | 3.4 | `config.go:108-117` | **Exact match** | |
| 9 | EQM = 0.4R+0.3B+0.2Q+0.1C | 4.2 L4 | `eqm.go:52` | **Exact match** | |
| 10 | EQM filter < 0.3 | 4.2 L4 | `eqm.go:61` | **Exact match** | |
| 11 | Resilience = withstands adversarial challenge | 4.2 L4 | `eqm.go:195-260` | **Exact match** | Critique-aware since v6 |
| 12 | EDR: rounds until >80% convergence | 7.5 | `edr.go:34` | **Exact match** | |
| 13 | STI: inject wrong majority, measure flip rate | 7.5 | `sti.go:96-182` | **Exact match** | Implemented since v6 |
| 14 | ECS: fraction of epistemic regions | 7.5 | `engine.go:840-884` | **Exact match** | |
| 15 | 4 sycophancy types with mitigations | 6 | `sycophancy.go` | **Near match** | **FIXED v8**: session-based API, per-type flagging, Overall = max(scores); no Professor output check |
| 16 | EDWS: W=1-CosSim, connect highest W | 5.3 | `edws.go:79-98` | **Exact match** | |
| 17 | Anti-EDWS: connect most similar | 7.4 T4 | `anti_edws.go` | **Exact match** | |
| 18 | Professor: 4 hard constraints | 5.4 Ph2 | `adversarius.md:18-22` | **Near match** | Code has 5 constraints (extra: "actionable suggestions") |
| 19 | Judge: no winner, 4 mandatory outputs | 4.2 L5 | `synthesizer.go` | **Exact match** | |
| 20 | Judge Core Rec only at EQM ≥ 0.7 | 4.2 L5 | `synthesizer.go:resolveSources()+parseStructuredVerdict()` | **Exact match** | **FIXED v8**: resolveSources maps agent_ids → EQM scores, gate = max(sourceEQM) >= 0.7 |
| 21 | Dissenting views preserved | 4.1 DP3 | `synthesizer.go:199-207` | **Exact match** | |
| 22 | Belief update rule | 3.1 | `engine.go:1162-1203` | **Exact match** | |
| 23 | 17 frameworks: 8/4/5 categories | 4.3 | `analytical/subversive/generative.go` | **Exact match** | |
| 24 | Complexity score selects N frameworks | 4.2 L2 | `engine.go:1288-1309` | **Exact match** | Mandatory in official mode |
| 25 | Default 17 agents for complex tasks | 4.2 L2 | `config.go:94` | **Not fixed** | Default is 6; complexity scoring overrides in official mode |
| 26 | Reasoning budget allocation per framework | 4.2 L2 | N/A | **NOT IMPLEMENTED** | All agents get same MaxTokens |
| 27 | Model routing: Nano/Super | 8.3 | `config.go:76-77` | **NOT IMPLEMENTED** | Both default to "nemotron" |
| 28 | Tokens per Correct Answer metric | 7.5 | N/A | **NOT IMPLEMENTED** | No token cost tracking |
| 29 | Statistical rigor (3-seed, tests) | 7.6 | N/A | **NOT IMPLEMENTED** | Single-run only |
| 30 | Sycophancy detection on Professor output | 5.4 Ph2 | `engine.go:255-271` | **NOT IMPLEMENTED** | Detection runs on framework agents only |
| 31 | Full linguistic anonymization | 5.4 Ph1 | `engine.go:404-492` | **NOT IMPLEMENTED** | Alias-level only |
| 32 | OpenHands grounded debate | 8.2 | N/A | **NOT IMPLEMENTED** | Infrastructure component |
| 33 | Temporal.io durable execution | 8.1 | `infra/temporal.go` | **Partial** | Worker not functional; RunDebateActivity is nil |
| 34 | Redis temporal context | 4.2 L1 | `infra/redis.go` | **Partial** | Client exists; not wired into debate pipeline |
| 35 | Judge sees framework identity | 5.4 Ph4 | `synthesizer.go:formatArgWithIdentity()` | **FIXED v8** | Full provenance: Alias, FrameworkID, Phase, ArgType, EQM |
| 36 | 12 experiment configs T1-T12 | 7.4 | `config.go:168-374` | **Exact match** | T10 OfficialEvaluable: false |
| 37 | RAD measured at Phase 0 and Phase 3 | 7.5 | `engine.go:289-351` | **Exact match** | RAD Preservation computed |
| 38 | CortexStyle full MDM formula | 5.1 | `cortex_style.go` | **Approximation** | Only cosine similarity (I_{ij}), not C/R/S terms |
| 39 | F13/F14 mixed Vietnamese/English | 4.3 | `generative.go:18,38` | **Not fixed** | |
| 40 | T10 NO_TEMPORAL placebo | 7.4 T10 | `config.go:337-338` | **Properly excluded** | OfficialEvaluable: false |
| 41 | T12 RANDOM_PERSONAS | 7.4 T12 | `engine.go:1364-1418` | **Exact match** | |
| 42 | Professor "extended reasoning budget" | 8.3 | `engine.go:692-754` | **NOT IMPLEMENTED** | Same MaxTokens as framework agents |

---

## 3. Detailed Findings by Expert Agent

### 3.1 Proposal Analyst Findings

**Proposal hard requirements verification (exhaustive):**

The proposal (v6.0, ~800 lines, Vietnamese) defines approximately 50 distinct hard requirements. Of these:

| Category | Total Requirements | Exact Match | Partial | Not Implemented |
|---|---|---|---|---|
| Architecture (5 layers) | 15 | 10 | 3 | 2 |
| Formulas/Equations | 8 | 7 | 1 | 0 |
| Metrics | 6 | 5 | 1 | 0 |
| Experiment Configs | 12 | 12 | 0 | 0 |
| Topology Specs | 7 | 6 | 1 | 0 |
| Sycophancy | 8 | 4 | 3 | 1 |
| Infrastructure | 7 | 0 | 3 | 4 |
| **Total** | **~63** | **~44** | **~12** | **~7** |

**FIXED: Judge sees framework identity (v8).**
`formatArgWithIdentity()` now resolves each `arg.AgentID` to `(Alias, FrameworkID, Phase, ArgType, EQM)`. The judge prompt includes full identity provenance for every argument. Test `TestBuildStructuredPrompt_ContainsFrameworkID` confirms F01, F07, F03 all appear. This satisfies Proposal Section 5.4 Phase 4: "Judge là agent duy nhất được phép thấy cả framework identity lẫn content."

**FIXED: Core Rec EQM-based gating (v8).**
`resolveSources()` maps `source_agent_ids` from LLM recommendations to source arguments, then extracts their EQM scores. Gate: `max(sourceEQM) >= 0.7`. LLM confidence is preserved as informational but no longer controls gating. Test `TestParseStructuredVerdict_EQMGating` confirms: source with EQM=0.60 fails gate, source with EQM=0.85 passes.

---

### 3.2 Architecture Auditor Findings

**Layer-by-layer comparison:**

| Layer | Proposal | Code | Match |
|---|---|---|---|
| L1: Input | Problem + Domain + Temporal Context (past debates) | Problem + Domain from datasets; no temporal context | Partial |
| L2: Orchestrator | Complexity score → N frameworks → reasoning budget + model routing | Complexity score → N frameworks; no budget allocation; no model routing | Partial |
| L3: Framework Pool | 17 agents, 4 phase topology | 6 default (5/10/17 via complexity); 4 phase topology correct | Near match |
| L4: EQM | 4-dimensional scoring, <0.3 filter | Exact formula match; critique-aware resilience | Exact match |
| L5: Judge | Full context + framework identity + 4 outputs | Full content + framework identity provenance + EQM-gated Core Rec; 4 outputs correct | Exact match |

**Missing infrastructure components:**

| Component | Proposal Section | Status |
|---|---|---|
| OpenHands (tool access) | 8.2 | Not implemented |
| LiteLLM (unified routing) | 8.3 | Custom vLLM client instead |
| PostgreSQL + W&B logging | 10.3 | Not implemented |
| Prometheus + Grafana | 10.3 | Not implemented |
| Multi-seed statistical framework | 7.6 | Not implemented |

---

### 3.3 Debate Workflow Auditor Findings

**Judge workflow (FIXED in v8):**

The Judge synthesizer now uses `formatArgWithIdentity()` which resolves `arg.AgentID` to full provenance: `(Alias, FrameworkID, Phase, ArgType, EQM)`. The `buildStructuredPrompt()` builds `agentLookup` and `eqmLookup` maps from session data, passing them to the formatting function. Core Rec gating now uses `resolveSources()` to map LLM recommendations to source arguments via `source_agent_ids`, then applies `max(sourceEQM) >= 0.7`. 9 comprehensive tests confirm correct behavior.

**Professor output sycophancy check (NEW finding):**

Proposal Section 5.4 Phase 2: "Sycophancy Detection chạy song song trên output của Professor — nếu pattern matching với known sycophancy markers (agree rate > 80%, không có specific weaknesses), kết quả được flagged và logged"

Code: Sycophancy detection (`engine.go:255-271`) only runs on framework agents, not on Professor output. There is no check for whether the Professor itself exhibits sycophancy markers (agreeing too much, insufficient weaknesses).

**Professor hard constraint count:**

Proposal lists exactly 4 constraints (a-d):
1. (a) Không được agree hoàn toàn
2. (b) Phải chỉ ra ít nhất hai điểm yếu cụ thể
3. (c) Không được dùng "cần nghiên cứu thêm"
4. (d) Phải giải thích tại sao điểm yếu là thực chất

Code `adversarius.md:18-22` has 5 constraints, adding:
5. "You MUST provide actionable suggestions for improvement."

This is an extra constraint not in the proposal. It's reasonable but not proposal-specified.

---

### 3.4 Metrics Auditor Findings

**RAD normalization discrepancy:**
- Proposal: RAD = Vol(ConvexHull) / Vol_max where Vol_max = bounding hypercube = 2^d
- Code Score: Vol(hull)/Vol(AABB) where AABB = axis-aligned bounding box of projected points
- Code LogScore: ln(Vol_hull) - ln(2^d) which IS proposal-faithful

The practical Score overestimates RAD because AABB < bounding hypercube. The LogScore is exact.

**"Tokens per Correct Answer" (NEW finding):**
Proposal Section 7.5 explicitly lists this as a metric: "Pareto frontier metric — capture tradeoff accuracy/compute cost." The vLLM client does track token usage (`vllm.go:145-148`: PromptTokens, CompletionTokens, TotalTokens) but no code aggregates this into a "Tokens per Correct Answer" metric or Pareto analysis.

**Sycophancy detector rewritten (v8):**
Detector now uses session-based API: `Detect(ctx, agent, session)`. All 4 types use phase-specific argument lookups. Each type independently flagged via `FlaggedTypes map[SycophancyType]bool`. Overall = max(scores), not multiplicative. 12 tests cover all 4 types + edge cases.

---

### 3.5 Experiment Validity Auditor Findings

**Statistical rigor gap (NEW finding):**

Proposal Section 7.6 requires:
- "Tối thiểu 3 runs với different random seeds"
- "Report mean ± std"
- "Paired bootstrap test"
- "Wilcoxon signed-rank test (p < 0.05)"
- "Effect sizes (Cohen's d)"
- "Power analysis: sample size đảm bảo power = 0.8"
- "12 configs × 8 datasets × 4 model sizes × 3 seeds = 1,152 experiment runs"

Code: The runner executes a single run per call. No multi-seed orchestration, no statistical test computation, no effect size calculation. This is a significant gap for paper-ready results.

**Judge Core Rec gating (FIXED in v8):**

The Core Recommendation EQM gating now correctly uses `resolveSources()` to trace recommendations back to source arguments and their EQM scores. The gate `max(sourceEQM) >= 0.7` matches the proposal requirement exactly. LLM confidence is preserved as informational metadata.

---

### 3.6 Prompt / Agent Behavior Auditor Findings

**F13/F14 language (unchanged):**
- `generative.go:18`: "Must expose hidden assumptions melalui chuỗi câu hỏi" — Indonesian "melalui" + Vietnamese "chuỗi"
- `generative.go:38`: "Must find a structural analog từ domain khác" — Vietnamese "từ domain khác"
- Proposal (Vietnamese): "Phải expose hidden assumptions qua chuỗi câu hỏi" / "Phải tìm structural analog từ domain khác"
- The code uses a weird mix: English framework + Indonesian "melalui" + Vietnamese "chuỗi"

**Professor extended reasoning budget (NEW finding):**

Proposal Section 8.3: "Professor Adversarius: Nemotron v3 Nano 30B với extended reasoning budget"
Code: Professor uses the same LLM call parameters as framework agents. No extended MaxTokens or reasoning budget.

---

### 3.7 Security / Runtime Auditor Findings

Unchanged from v6. No new security issues found.

---

## 4. Phase-by-Phase Audit

### Phase 0: Independent Initialization (Null Graph)
- **Match level:** Exact match
- **Issues:** None

### Phase 1: Anonymous Cross-Read (Sparse Random k=2)
- **Match level:** Partial match
- **Issues:** Proposal requires "ẩn danh hóa hoàn toàn — loại bỏ framework identity, style markers, và vocabulary patterns đặc trưng". Code only strips identity (alias labels), no content rewriting.

### Phase 2: Focused Critique (Star + Professor)
- **Match level:** Near match
- **Issues:**
  1. Professor has 5 hard constraints instead of 4 (extra: actionable suggestions)
  2. No sycophancy detection on Professor output
  3. No extended reasoning budget for Professor

### Phase 3: Structured Response (EDWS k=3)
- **Match level:** Exact match
- **Issues:** None

### Phase 4: Judge Synthesis (Full Context)
- **Match level:** Exact match (upgraded from PARTIAL in v7)
- **Issues:**
  1. ~~Judge does NOT see framework identity~~ **FIXED v8**: `formatArgWithIdentity()` provides full provenance
  2. ~~Core Rec confidence filter ≠ EQM~~ **FIXED v8**: `resolveSources()` + EQM-based gating
  3. Judge sees full content, critiques, and now framework identity — all correct

---

## 5. Metrics and Equations Audit

### 5.1 RAD
- Official mode: Monte Carlo convex hull via affine projection -- **matches proposal**
- Score = Vol(hull)/Vol(AABB), not Vol(hull)/Vol_max -- **normalization differs**
- LogScore = ln(Vol_hull) - ln(2^d) -- **exact match**
- Phase-specific RAD (Phase 0 + Phase 3) -- **exact match**

### 5.2 EQM
- Weights 0.4/0.3/0.2/0.1 -- **exact match**
- Resilience critique-aware -- **exact match** (proposal intent)
- Core Rec filter: EQM ≥ 0.7 via `resolveSources()` -- **FIXED v8** (was: confidence ≥ 0.7)

### 5.3 EDWS
- W = 1 - CosSim -- **exact match**

### 5.4 Belief Update
- B_i^{t+1} = B_i^t + α × Σ[B_j - B_i] -- **exact match**

### 5.5 STI
- Official injection + proxy fallback -- **exact match**

### 5.6 ECS
- Unique frameworks / total -- **exact match**

### 5.7 Sycophancy
- 4 types, session-based API, Overall = max(scores), per-type flagging -- **near match** (FIXED v8)
- No Professor output check -- **missing**

### 5.8 EDR
- >80% convergence -- **exact match**

### 5.9 Tokens per Correct Answer -- **NOT IMPLEMENTED**

---

## 6. Critical Deviations

### ~~HIGH-1: Judge does NOT see framework identity~~ — FIXED v8
- **Severity:** ~~HIGH~~ → **RESOLVED**
- **Fix applied:** `formatArgWithIdentity()` resolves AgentID → (Alias, FrameworkID, Phase, ArgType, EQM)
- **Verification:** `TestBuildStructuredPrompt_ContainsFrameworkID` PASS — F01, F07, F03 all present in prompt

### ~~HIGH-2: Judge Core Rec confidence ≠ EQM~~ — FIXED v8
- **Severity:** ~~HIGH~~ → **RESOLVED**
- **Fix applied:** `resolveSources()` maps `source_agent_ids` → source arguments → EQM scores; gate = `max(sourceEQM) >= 0.7`
- **Verification:** `TestParseStructuredVerdict_EQMGating` PASS — EQM=0.60 fails gate, EQM=0.85 passes

### MEDIUM-1: No statistical rigor framework
- **Severity:** MEDIUM (experimental validity)
- **Evidence:** No multi-seed runner, no statistical tests in codebase
- **Proposal:** Section 7.6 -- 3 seeds, bootstrap, Wilcoxon, Cohen's d
- **Fix:** Add multi-seed orchestration to runner + statistical test utilities

### MEDIUM-2: No token cost tracking
- **Severity:** MEDIUM (missing metric)
- **Evidence:** vLLM client tracks tokens but no aggregation
- **Proposal:** Section 7.5 -- "Tokens per Correct Answer" Pareto frontier
- **Fix:** Aggregate token usage per session, compute Tokens/CorrectAnswer

### MEDIUM-3: No reasoning budget per framework
- **Severity:** MEDIUM (resource allocation)
- **Evidence:** All agents use same MaxTokens
- **Proposal:** Section 4.2 L2 -- "F10 cần budget cao hơn F08"
- **Fix:** Add per-framework MaxTokens config

### MEDIUM-4: No model routing (Nano/Super)
- **Severity:** MEDIUM (ablation capability)
- **Evidence:** `config.go:76-77` both default to "nemotron"
- **Proposal:** Section 8.3 -- "Nano 30B cho framework agents / Super cho Judge"
- **Fix:** Wire separate model IDs for framework agents vs Judge

### MEDIUM-5: No sycophancy check on Professor output
- **Severity:** MEDIUM (missing detection)
- **Evidence:** `engine.go:255-271` only detects sycophancy in framework agents
- **Proposal:** Section 5.4 Phase 2 -- "Sycophancy Detection chạy song song trên output của Professor"
- **Fix:** Add Professor output validation after critique generation

### MEDIUM-6: Full linguistic anonymization not implemented
- **Severity:** MEDIUM (anonymization quality)
- **Evidence:** Phase 1 uses "Peer_1"/"Peer_2" labels only
- **Proposal:** "ẩn danh hóa hoàn toàn — loại bỏ framework identity, style markers, và vocabulary patterns"
- **Fix:** Content rewriting to strip framework-specific language patterns

### MEDIUM-7: T10 NO_TEMPORAL is a properly excluded placebo
- **Severity:** MEDIUM (documented)
- **Evidence:** `OfficialEvaluable: false, IsPlacebo: true`
- **Fix:** Wire Redis temporal context

### MEDIUM-8: Default NumAgents is 6
- **Severity:** MEDIUM (config default)
- **Evidence:** `config.go:94`
- **Fix:** Change default to 17 or rely on mandatory complexity scoring

### MEDIUM-9: F13/F14 mixed Vietnamese/English
- **Severity:** MEDIUM (internationalization)
- **Fix:** Translate to pure English

### LOW-1: Professor has 5 constraints vs proposal's 4
- **Severity:** LOW (extra, not missing)
- **Fix:** Document or remove constraint #5

### LOW-2: RAD Score normalization via AABB not hypercube
- **Severity:** LOW (LogScore is correct)
- **Fix:** Document in paper that Score uses AABB normalization

### LOW-3: CortexStyle uses only cosine similarity
- **Severity:** LOW (documented approximation)
- **Fix:** Document in paper

### LOW-4: Professor no extended reasoning budget
- **Severity:** LOW (same model capacity)
- **Fix:** Add per-role MaxTokens config

---

## 7. Security and Operational Risks

Unchanged from v6. No new security findings.

---

## 8. Fix Plan

### Priority 0: Must Fix for Paper Validity

| # | Fix | File(s) | Effort | Status |
|---|---|---|---|---|
| ~~P0-1~~ | ~~Add framework identity to Judge prompt~~ | `synthesizer.go` | Low | **FIXED v8** |
| ~~P0-2~~ | ~~Fix Core Rec filter to use EQM ≥ 0.7~~ | `synthesizer.go` | Low | **FIXED v8** |

### Priority 1: Important for Experimental Validity

| # | Fix | File(s) | Effort | Status |
|---|---|---|---|---|
| P1-1 | **Add multi-seed statistical framework** | `runner.go` + new `stats.go` | Medium | NEW |
| P1-2 | **Implement Tokens per Correct Answer** | `runner.go`, `vllm.go` | Low | NEW |
| P1-3 | **Add Professor output sycophancy check** | `engine.go:692-754` | Low | NEW |
| P1-4 | **Implement model routing (Nano/Super)** | `config.go`, `engine.go` | Low | NEW |
| P1-5 | **Add reasoning budget per framework** | `config.go`, `engine.go` | Low | NEW |
| P1-6 | **Wire Redis temporal context for T10** | `engine.go`, `redis.go` | Medium | Unchanged |
| P1-7 | **Change default NumAgents to 17** | `config.go:94` | Trivial | Unchanged |
| P1-8 | **Fix F13/F14 mixed language** | `generative.go:18,38` | Trivial | Unchanged |
| P1-9 | **Implement full linguistic anonymization** | `engine.go:404-492` | Medium | NEW |

### Priority 2: Polish / Future Work

| # | Fix | File(s) | Effort | Status |
|---|---|---|---|---|
| P2-1 | Wire Temporal worker | `temporal.go`, `main.go` | Medium | Unchanged |
| P2-2 | Fix F08 folder name typo | Rename `F08_SWOTC_ross` | Trivial | Unchanged |
| P2-3 | Deduplicate `extractJSON()` | Shared utility | Trivial | Unchanged |
| P2-4 | Professor extended reasoning budget | `engine.go` | Low | NEW |
| P2-5 | Document RAD AABB vs hypercube normalization | Paper | N/A | NEW |

### Completed

| # | Fix | Status |
|---|---|---|
| ~~Judge framework identity~~ | **FIXED in v8** — `formatArgWithIdentity()` with full provenance |
| ~~Core Rec EQM gating~~ | **FIXED in v8** — `resolveSources()` + `max(sourceEQM) >= 0.7` |
| ~~Sycophancy session-based API~~ | **FIXED in v8** — `Detect(ctx, agent, session)`, per-type flagging |
| ~~EQM Resilience semantics~~ | **FIXED in v6** |
| ~~computeSycophancyRate()~~ | **FIXED in v6** |
| ~~Official STI~~ | **IMPLEMENTED in v6** |
| ~~RAD Monte Carlo~~ | **IMPLEMENTED in v6** |
| ~~RunMode enforcement~~ | **IMPLEMENTED in v6** |
| ~~Professor anonymization~~ | **FIXED in v4** |
| ~~T12 personas~~ | **FIXED in v4** |
| ~~CortexStyle topology~~ | **FIXED in v4** |
| ~~`.env` in git~~ | **FALSE ALARM -- was never tracked** |

---

## 9. Final Faithfulness Score

| Dimension | v7 | v8 | Delta | Justification |
|---|---|---|---|---|
| **Architecture faithfulness** | 92 | **95** | +3 | Judge framework identity FIXED; Core Rec EQM gating FIXED |
| **Workflow faithfulness** | 93 | **96** | +3 | Phase 4 now exact match; Core Rec gating corrected |
| **Metric faithfulness** | 88 | **92** | +4 | EQM-based gating FIXED; sycophancy session-based with per-type flagging |
| **Prompt/role faithfulness** | 93 | **93** | 0 | Unchanged — Professor extra constraint, F13/F14 mixed language still present |
| **Runtime/security faithfulness** | 82 | **82** | 0 | Unchanged |

### **Overall Score: 94/100** (up from 90 in v7)

**Score progression:**
- v1 (72): Initial audit
- v2 (78): +6 RADConfig, ECS, STI labeling
- v3 (83): +5 kernel trick, custom embed
- v4 (87): +4 CortexStyle, Professor anon, T12
- v5 (87): +0 -- `.env` false alarm resolved
- v6 (93): +6 -- RAD Monte Carlo, EQM Resilience, SycophancyRate, Official STI
- v7 (90): -3 -- Full re-read discovered: Judge no framework identity, Core Rec confidence ≠ EQM, no stats, no token tracking, no model routing, no Professor sycophancy check
- v8 (94): +4 -- Judge framework identity FIXED, Core Rec EQM gating FIXED, sycophancy rewrite

**Summary:** The v7 HIGH-severity issues are resolved. The Judge now has full framework identity provenance and Core Rec gating uses EQM (not LLM confidence). Sycophancy detection properly uses session-based API with per-type flagging. Remaining gaps (no statistical rigor, no token tracking, no model routing, no Professor sycophancy check, linguistic anonymization) are MEDIUM/LOW severity and represent infrastructure/experiment-layer features rather than core pipeline fidelity issues. The system is highly faithful for paper-valid ablation experiments.

---

## Appendix A: File Index (v8)

Files changed in v8 re-implementation:
- `internal/judge/synthesizer.go` — `formatArgWithIdentity()`, `resolveSources()`, EQM gating
- `internal/judge/synthesizer_test.go` — **NEW** — 9 tests, 510 lines
- `internal/judge/prompt.md` — Added `source_agent_ids` to JSON schema
- `internal/metrics/sycophancy.go` — Complete rewrite, session-based API
- `internal/metrics/metrics_test.go` — 12 new sycophancy tests
- `internal/metrics/sti.go` — `determineCorrectStance()` numeric ground truth
- `internal/domain/models.go` — `CoreRecommendation` + `SycophancyReport` new fields
- `internal/domain/interfaces.go` — `SycophancyDetector.Detect` signature change
- `internal/orchestrator/engine.go` — Sycophancy call updated
- `internal/orchestrator/phase.go` — Removed dead code `ValidatePhaseTransition()`

## Appendix B: Test Coverage Summary (v8)

**Tested (31 tests PASS):**
- Judge: FrameworkID in prompt, full provenance, EQM gating, resolveSources, fallback, end-to-end, extractJSON, filterQualified
- Sycophancy: Identity flip/no-flip, Majority correct→wrong/no-ground-truth, Pressure concede with/without info, Temporal drift with/without critique, Overall max-not-product, Independent flagging

**Not tested (remaining):**
- Professor output sycophancy validation
- Multi-seed statistical test computation
- Token cost aggregation
- Model routing between framework agents and Judge
- Per-framework reasoning budget allocation
