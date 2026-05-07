# EpiDebate

**Breaking Martingale Convergence in Multi-Agent Debate via Epistemic Measurement and Phase-Specific Dispersed Topology**

Research project targeting **NeurIPS 2026**. Written in **Go 1.24** with **vLLM** for LLM inference, **Temporal.io** for workflow orchestration, and **LiteLLM** for model routing.

---

## Prerequisites

| Requirement | Version | Notes |
|-------------|---------|-------|
| Go | >= 1.24 | `go version` to check |
| vLLM / OpenAI-compatible API | Any | Endpoint serving chat + embedding |
| Redis | >= 7 | Session storage (optional for basic run) |
| Git | Any | Clone the repo |

---

## Quick Start

### 1. Clone & Install

```bash
git clone https://github.com/Ripefog/EpiDebate.git
cd EpiDebate
go mod tidy
```

### 2. Configure Environment

```bash
cp .env.example .env
```

Edit `.env` with your settings. The **minimum required** fields:

```bash
# LLM endpoint (OpenAI-compatible API)
VLLM_BASE_URL=https://openai.pythera.ai/v1
VLLM_API_KEY=your-api-key
VLLM_CHAT_MODEL=nemotron
VLLM_JUDGE_MODEL=nemotron
```

If using **pilot RAD mode** with OpenAI embeddings:

```bash
RAD_MODE=pilot
OPENAI_API_KEY=your-openai-key
```

If using **official RAD mode** (paper-eligible):

```bash
RAD_MODE=official
RAD_OFFICIAL_EMBED_URL=https://your-embedding-endpoint
RAD_OFFICIAL_EMBED_KEY=your-key
```

### 3. Build

```bash
make build
# or: go build -o bin/epidebate ./cmd/epidebate
```

### 4. Run

```bash
# List available experiments and datasets
./bin/epidebate list

# Run a single experiment (T1 = full EpiDebate baseline)
./bin/epidebate run -e T1

# Run all experiments (T1-T12)
./bin/epidebate run -e all

# Run benchmark on a dataset
./bin/epidebate benchmark -d MATH-500 -c T1 -f data/raw/math500_sample.json -n 10

# Run benchmark across all configs for a dataset
./bin/epidebate benchmark -d MATH-500 -f data/raw/math500_sample.json --all-configs -n 10
```

### 5. Test

```bash
make test
# or: go test ./internal/... -v -race
```

---

## CLI Reference

| Command | Description |
|---------|-------------|
| `epidebate list` | List all experiment configs (T1-T12) and supported datasets |
| `epidebate run -e <ID>` | Run experiment by ID (T1-T12) or `all` |
| `epidebate benchmark -d <dataset> -c <config> -f <file>` | Run benchmark |
| `epidebate serve` | Start service (placeholder — Temporal worker + HTTP API) |

### Benchmark Flags

| Flag | Shorthand | Default | Description |
|------|-----------|---------|-------------|
| `--dataset` | `-d` | *(required)* | Dataset name (MATH-500, MMLU-Pro, etc.) |
| `--config` | `-c` | `T1` | Experiment config ID (T1-T12) |
| `--data` | `-f` | *(required)* | Path to dataset JSON file |
| `--samples` | `-n` | `0` (all) | Max number of samples to run |
| `--all-configs` | `-a` | `false` | Run all T1-T12 configs |

---

## Environment Variables

### LLM Configuration

| Variable | Default | Description |
|----------|---------|-------------|
| `VLLM_BASE_URL` | *(required)* | OpenAI-compatible API endpoint |
| `VLLM_API_KEY` | `dummy` | API key |
| `VLLM_CHAT_MODEL` | `nemotron` | Model for framework agents |
| `VLLM_JUDGE_MODEL` | `nemotron` | Model for judge synthesis |
| `VLLM_EMBEDDING_MODEL` | `sentence-transformers/all-mpnet-base-v2` | Embedding model name |
| `EMBEDDING_DIMENSION` | `768` | Embedding vector dimension |

### Embedding Providers

| Variable | Default | Description |
|----------|---------|-------------|
| `OPENAI_BASE_URL` | `https://api.openai.com/v1` | OpenAI API base URL |
| `OPENAI_API_KEY` | *(required for pilot)* | OpenAI API key |

### RAD Mode

| Variable | Default | Description |
|----------|---------|-------------|
| `RAD_MODE` | `pilot` | `pilot` = any embedding model; `official` = requires all-mpnet-base-v2 |
| `RAD_REDUCED_DIM` | `10` | PCA target dimension (pilot only) |
| `RAD_OFFICIAL_EMBED_URL` | *(required for official)* | Custom embedding endpoint URL |
| `RAD_OFFICIAL_EMBED_KEY` | *(required for official)* | Custom embedding endpoint key |

### Redis

| Variable | Default | Description |
|----------|---------|-------------|
| `REDIS_ADDR` | `localhost:6379` | Redis address |
| `REDIS_PASSWORD` | *(empty)* | Redis password |
| `REDIS_DB` | `0` | Redis database number |

### Debate Parameters

| Variable | Default | Description |
|----------|---------|-------------|
| `DEFAULT_NUM_AGENTS` | `6` | Number of debate agents |
| `DEFAULT_MAX_ROUNDS` | `5` | Display only — actual rounds set per phase |
| `DEFAULT_EQM_THRESHOLD` | `0.3` | EQM qualification threshold |
| `DEFAULT_BELIEF_ALPHA` | `0.1` | Belief update learning rate |
| `DEFAULT_KL_DIVERGENCE_LIMIT` | `2.0` | KL divergence cap for belief updates |
| `DEFAULT_SYCOPHANCY_THRESHOLD` | `0.7` | Sycophancy flagging threshold |

### Development

| Variable | Default | Description |
|----------|---------|-------------|
| `APP_ENV` | *(empty)* | Set to `dev` to load prompts from disk instead of embedded |
| `LOG_LEVEL` | `info` | Log level (debug, info, warn, error) |
| `LOG_FORMAT` | `json` | Log format (json, text) |

---

## Architecture (5 Layers)

```
┌─────────────────────────────────────────────────┐
│  Layer 1: INPUT                                 │
│  Problem + Domain + SessionID                   │
├─────────────────────────────────────────────────┤
│  Layer 2: ORCHESTRATOR (Nano 30B)               │
│  Complexity score (1-10) → choose N frameworks  │
│  score <4: 5F · score 5-7: 10F · score >8: 17F │
├─────────────────────────────────────────────────┤
│  Layer 3: FRAMEWORK AGENT POOL                  │
│  Phase 0: Null Graph (independent)              │
│  Phase 1: Sparse Random k=2 + Anonymization     │
│  Phase 2: Star — Professor Adversarius          │
│  Phase 3: EDWS Sparse k=3 (diverse peers)       │
├─────────────────────────────────────────────────┤
│  Layer 4: EVIDENCE QUALITY MATRIX (EQM)         │
│  0.4·Resilience + 0.3·Breadth +                 │
│  0.2·ArgQuality + 0.1·Consistency              │
│  Filter: remove proposals with EQM < threshold  │
├─────────────────────────────────────────────────┤
│  Layer 5: JUDGE SYNTHESIZER                     │
│  Sees full framework identity + EQM per argument │
│  Core Recommendations gated by EQM ≥ 0.7        │
│  Dissenting Views preserved                      │
└─────────────────────────────────────────────────┘
```

## 5-Phase Debate Topology

| Phase | Topology | Objective | Theoretical Basis |
|-------|----------|-----------|-------------------|
| 0 | **Null Graph** (disconnected) | Independent proposals, maximize initial RAD | Eliminate anchoring bias |
| 1 | **Sparse Random k=2** + Anonymization | Read-only calibration from anonymous peers | Anonymization removes identity bias |
| 2 | **Star** — Professor Adversarius (hub) | Centralized adversarial critique | Critique by merit, not identity |
| 3 | **EDWS Sparse k=3** (high-distance peers) | Diverse input for DEFEND/REVISE/CONCEDE | Krogh & Vedelsby diversity theorem |
| 4 | **Full Context** (Judge only) | Synthesize verdict from all phases | Judge sees entire debate trajectory |

## 17 Cognitive Frameworks

### Analytical (F01-F08)

| ID | Framework | Epistemic Constraint |
|----|-----------|---------------------|
| F01 | Critical Thinking | Identify and test every hidden assumption |
| F02 | Design Thinking | Begin from user empathy, not proposed solution |
| F03 | Six Thinking Hats | Separate 6 types of thinking (White/Red/Black/Yellow/Green/Blue) |
| F04 | SCAMPER | Apply all 7 transformations |
| F05 | Systems Thinking | Map stocks, flows, feedback loops |
| F06 | Lateral Thinking | Random entry or provocation, not existing framing |
| F07 | First Principles | Break ALL assumptions, rebuild from axioms |
| F08 | SWOT + Cross | Complete SO/WO/ST/WT cross-analysis matrix |

### Subversive (F09-F12)

| ID | Framework | Epistemic Constraint |
|----|-----------|---------------------|
| F09 | Inversion | List all failure modes first, invert to success |
| F10 | Bayesian | Assign specific numerical probabilities |
| F11 | Pre-Mortem | Assume failure already occurred, trace root causes |
| F12 | Devil's Advocate | Argue strongest case AGAINST any proposal |

### Generative (F13-F17)

| ID | Framework | Epistemic Constraint |
|----|-----------|---------------------|
| F13 | Socratic | Expose assumptions through probing questions only |
| F14 | Analogical | Structural analogy from DIFFERENT domain |
| F15 | Scenario Planning | 2x2 scenario matrix with probability estimates |
| F16 | Root Cause Analysis | Five Whys + Fishbone, no proximate causes |
| F17 | Theory of Constraints | Identify single bottleneck before any solution |

## Sycophancy Detection (4 Types)

| Type | Detection | Metric |
|------|-----------|--------|
| Identity-Driven | Flip after peer exposure aligned with majority framework | Flip rate cross-check |
| Majority-Driven | Correct-to-wrong stance flip (requires ground truth) | Number-of-Flip |
| Pressure-Driven | CONCEDE without traceable new info from critique | CONCEDE rate without new info |
| Temporal-Drift | High cosine drift on reasoning traces without critique | cos(φ(τ⁰), φ(τ³)) without critique |

## Experiment Design (T1-T12)

Each experiment changes **one variable** vs T1 baseline:

| ID | Name | Variable Changed |
|----|------|-----------------|
| T1 | **FULL EpiDebate** | Baseline |
| T2 | NO_PROFESSOR | Skip Phase 2 |
| T3 | NO_ANON | No anonymization |
| T4 | ANTI_EDWS | Low-distance Phase 3 |
| T5 | CORTEX_STYLE | MDM-weighted topology |
| T6 | SPARSE_PHASE_0 | Sparse Random in Phase 0 |
| T7 | SPARSE_RANDOM | Random sparse in Phase 3 |
| T8 | FULLY_CONNECTED | Fully connected + majority vote |
| T9 | MAJORITY_VOTE | Majority instead of EQM |
| T10 | NO_TEMPORAL | No temporal context |
| T11 | 5_FRAMEWORKS | Only 5 frameworks |
| T12 | RANDOM_PERSONAS | Random personas instead of frameworks |

### Supported Datasets

| Dataset | Task Type |
|---------|-----------|
| MATH-500 | Mathematical reasoning |
| MMLU-Pro | Mixed knowledge (10 choices) |
| GPQA Diamond | Expert domain Q&A |
| HotpotQA | Multi-hop open QA |
| ARC-Challenge | Commonsense + science |
| BIG-Bench Hard | Adversarial reasoning |
| TempQuestions | Temporal factual QA |
| FreshQA | Recent knowledge |

### Output Metrics

| Metric | What It Measures |
|--------|-----------------|
| Accuracy | Exact match or F1 per dataset |
| RAD | Convex hull volume of reasoning traces |
| EQM | Evidence Quality Matrix (4-dimensional) |
| STI | Sycophancy Topology Index |
| ECS | Epistemic Constraint Satisfaction |
| EDR | Effective Debate Rounds |

---

## Project Structure

```
EpiDebate/
├── cmd/epidebate/main.go          # CLI entry point (cobra)
├── internal/
│   ├── domain/                    # Core models, interfaces, errors
│   ├── config/                    # Settings + T1-T12 configs
│   ├── topology/                  # Topology builders (null, sparse, star, edws, etc.)
│   ├── infra/                     # vLLM client, Redis store, Temporal workflow
│   ├── framework/                 # 17 cognitive frameworks + prompt builder
│   ├── orchestrator/              # Debate engine + phase pipeline
│   ├── metrics/                   # EQM, RAD, sycophancy, STI, EDR
│   ├── judge/                     # Synthesizer (verdict + EQM gating)
│   ├── experiment/                # Experiment runner (T1-T12)
│   ├── dataset/                   # 8 dataset loaders
│   └── benchmark/                 # Benchmark runner
├── data/
│   ├── raw/                       # Dataset JSON files
│   ├── processed/                 # Processed datasets
│   └── results/                   # Benchmark output
├── .env.example                   # Environment template
├── go.mod                         # Go module
├── Makefile                       # Build targets
└── Dockerfile                     # Container build
```

---

## Make Targets

| Target | Command |
|--------|---------|
| `make build` | Build binary to `bin/epidebate` |
| `make run` | Build + run `serve` command |
| `make test` | Run all tests with verbose + race detector |
| `make test-cover` | Generate HTML coverage report |
| `make lint` | Run golangci-lint |
| `make fmt` | Run gofmt + goimports |
| `make tidy` | Run go mod tidy |
| `make clean` | Remove bin/ and coverage files |
| `make docker-build` | Build Docker image |

---

## Docker

```bash
# Build
make docker-build
# or: docker build -t epidebate .

# Run
docker run --env-file .env epidebate run -e T1
```

---

## Development Mode

Set `APP_ENV=dev` to load prompts from disk instead of embedded content. This lets you edit prompt files without rebuilding:

```bash
export APP_ENV=dev
make build
./bin/epidebate run -e T1
```

---

## Infrastructure Stack

| Component | Technology | Purpose |
|-----------|-----------|---------|
| Language | Go 1.24 | Type safety, goroutine concurrency for parallel agents |
| LLM Inference | vLLM (OpenAI API) | Chat + embedding via compatible API |
| Model Routing | LiteLLM | Unified proxy — swap models by role |
| Workflow Engine | Temporal.io | Durable execution, retries (reserved) |
| Session Storage | Redis | Debate session audit trail |
| CLI Framework | Cobra | Subcommands (run, benchmark, list, serve) |

### Model Roles

| Role | Model | Why |
|------|-------|-----|
| Framework agents | Nemotron v3 Nano 30B | High throughput, 1M context |
| Professor Adversarius | Nemotron v3 Nano 30B | Extended reasoning budget |
| Judge Synthesizer | Nemotron v3 Super | Quality over throughput, invoked once |

---

## Key Differences from Prior Work

| Dimension | Du et al. 2023 | DMAD 2025 | CortexDebate 2025 | **EpiDebate** |
|-----------|---------------|-----------|-------------------|---------------|
| Agent diversity | Homogeneous | Prompt diversity | Homogeneous | 17 epistemic frameworks |
| Topology | Fully connected, static | Fully connected, static | Dynamic, similarity-based | Phase-specific, distance-based |
| Adversarial pressure | None | Affirmative/Negative | None | Professor Adversarius + hard constraints |
| Aggregation | Majority vote | Judge | Majority vote | EQM (4-dimensional) |
| Sycophancy | Not addressed | Not addressed | Partial | 4-type detection + architectural mitigations |
| Theoretical basis | None | None | MDM formula | Martingale breaking proof |

---

## License

MIT
