package domain

import "context"

// ============================================================
// Topology Interface — Person A owns implementations
// ============================================================

// Topology builds an adjacency matrix for agent communication.
type Topology interface {
	// Build returns an N×N adjacency matrix where N = len(profiles).
	// matrix[i][j] = 1 means agent i can receive messages from agent j.
	// args provides argument embeddings for distance-based topologies (EDWS, Anti-EDWS).
	Build(profiles []*AgentProfile, args []*Argument) ([][]int, error)
	Name() string
}

// TopologyBuilder creates topologies by name.
type TopologyBuilder interface {
	BuildTopology(name string, profiles []*AgentProfile, args []*Argument) ([][]int, error)
}

// ============================================================
// Framework Interface — Person B owns implementations
// ============================================================

// Framework generates prompts and parses responses for a cognitive framework.
type Framework interface {
	// ID returns the framework identifier (e.g. "F01", "F07").
	ID() string
	// Name returns the human-readable name.
	Name() string
	// Category returns "analytical", "subversive", or "generative".
	Category() string
	// EpistemicConstraint returns the constraint string for this framework.
	EpistemicConstraint() string
	// GeneratePrompt builds the agent prompt for the given debate context.
	GeneratePrompt(ctx FrameworkContext) (string, error)
	// ParseResponse extracts structured data from the LLM response.
	ParseResponse(raw string) (*FrameworkResponse, error)
}

// FrameworkContext is the input to prompt generation.
type FrameworkContext struct {
	Topic       DebateTopic
	Agent       *AgentProfile
	Phase       DebatePhase
	Round       int
	Arguments   []*Argument // Visible arguments from other agents
	Adjacency   [][]int     // Who this agent can see
	History     []*Argument // This agent's own past arguments
}

// FrameworkResponse is the parsed LLM output.
type FrameworkResponse struct {
	Content   string   `json:"content"`
	Stance    Stance   `json:"stance"`
	Evidence  []string `json:"evidence"`
	Confidence float64 `json:"confidence"`
}

// FrameworkRegistry manages all available frameworks.
type FrameworkRegistry interface {
	Register(f Framework)
	Get(id string) (Framework, bool)
	All() []Framework
	ByCategory(category string) []Framework
}

// ============================================================
// Metrics Interface — Person C owns implementations
// ============================================================

// EQMScorer computes Evidence Quality Matrix scores.
type EQMScorer interface {
	Score(ctx context.Context, arg *Argument, allArgs []*Argument) (*EQMScore, error)
	ScoreBatch(ctx context.Context, args []*Argument) ([]*EQMScore, error)
}

// RADCalculator computes Reasoning Approach Diversity.
type RADCalculator interface {
	// Compute returns the RAD result with score and provenance metadata.
	Compute(ctx context.Context, args []*Argument) (*RADResult, error)
}

// SycophancyDetector checks for 4 types of sycophancy.
type SycophancyDetector interface {
	Detect(ctx context.Context, agent *AgentProfile, session *DebateSession) (*SycophancyReport, error)
}

// ECSCalculator computes Epistemic Constraint Satisfaction Score.
// Measures how well each agent's arguments satisfy their epistemic constraints
// (e.g., DEFEND must support, REVISE must cite critique, CONCEDE must explain).
type ECSCalculator interface {
	Compute(ctx context.Context, session *DebateSession) (float64, error)
}

// ============================================================
// Judge Interface — Person C owns implementations
// ============================================================

// JudgeSynthesizer produces the final verdict from qualified arguments.
type JudgeSynthesizer interface {
	Synthesize(ctx context.Context, session *DebateSession) (*JudgeVerdict, error)
}

// ============================================================
// LLM Client Interface — Person A owns implementations
// ============================================================

// LLMClient calls vLLM for chat completions.
type LLMClient interface {
	Chat(ctx context.Context, req *ChatRequest) (*ChatResponse, error)
}

// EmbeddingClient calls vLLM for embeddings (model set in client config).
type EmbeddingClient interface {
	Embed(ctx context.Context, texts []string) ([][]float64, error)
	EmbedSingle(ctx context.Context, text string) ([]float64, error)
}

// ChatRequest mirrors the OpenAI chat completion API.
type ChatRequest struct {
	Model         string        `json:"model"`
	Messages      []ChatMessage `json:"messages"`
	Temperature   float64       `json:"temperature,omitempty"`
	MaxTokens     int           `json:"max_tokens,omitempty"`
	JSONMode      bool          `json:"json_mode,omitempty"` // force response_format: json_object
}

type ChatMessage struct {
	Role      string `json:"role"`
	Content   string `json:"content"`
	Reasoning string `json:"reasoning,omitempty"`
}

// ChatResponse mirrors the OpenAI chat completion response.
type ChatResponse struct {
	ID      string       `json:"id"`
	Choices []ChatChoice `json:"choices"`
	Usage   ChatUsage    `json:"usage"`
}

type ChatChoice struct {
	Message ChatMessage `json:"message"`
	Index   int         `json:"index"`
}

type ChatUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// ============================================================
// Orchestrator Interface — Person B owns implementations
// ============================================================

// Orchestrator runs the full debate pipeline.
type Orchestrator interface {
	RunDebate(ctx context.Context, config *ExperimentConfig, topic DebateTopic) (*DebateSession, error)
}
