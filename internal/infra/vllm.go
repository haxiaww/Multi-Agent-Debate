package infra

import (
	"context"
	"fmt"

	"github.com/openai/openai-go"
	"github.com/openai/openai-go/option"
	"github.com/openai/openai-go/packages/param"

	"github.com/tidwall/gjson"

	"github.com/Ripefog/EpiDebate/internal/domain"
)

// VLLMClient wraps the official OpenAI Go SDK to call vLLM's
// OpenAI-compatible endpoints for both chat completions and embeddings.
type VLLMClient struct {
	client          *openai.Client
	embeddingClient *openai.Client // separate client for embeddings (e.g., OpenAI)
	chatModel       string
	embeddingModel  string
}

func NewVLLMClient(baseURL, apiKey, chatModel, embeddingModel string) *VLLMClient {
	client := openai.NewClient(
		option.WithBaseURL(baseURL),
		option.WithAPIKey(apiKey),
	)
	return &VLLMClient{
		client:         &client,
		chatModel:      chatModel,
		embeddingModel: embeddingModel,
	}
}

// NewVLLMClientWithEmbedding creates a client with separate embedding endpoint.
func NewVLLMClientWithEmbedding(baseURL, apiKey, chatModel, embeddingBaseURL, embeddingAPIKey, embeddingModel string) *VLLMClient {
	chatClient := openai.NewClient(
		option.WithBaseURL(baseURL),
		option.WithAPIKey(apiKey),
	)
	embClient := openai.NewClient(
		option.WithBaseURL(embeddingBaseURL),
		option.WithAPIKey(embeddingAPIKey),
	)
	return &VLLMClient{
		client:          &chatClient,
		embeddingClient: &embClient,
		chatModel:       chatModel,
		embeddingModel:  embeddingModel,
	}
}

// Chat sends a chat completion request to vLLM via OpenAI SDK.
func (c *VLLMClient) Chat(ctx context.Context, req *domain.ChatRequest) (*domain.ChatResponse, error) {
	// Convert messages to SDK format
	messages := make([]openai.ChatCompletionMessageParamUnion, len(req.Messages))
	for i, msg := range req.Messages {
		switch msg.Role {
		case "system":
			messages[i] = openai.SystemMessage(msg.Content)
		case "assistant":
			messages[i] = openai.AssistantMessage(msg.Content)
		default:
			messages[i] = openai.UserMessage(msg.Content)
		}
	}

	// Use request model if specified, otherwise fall back to client default
	model := c.chatModel
	if req.Model != "" {
		model = req.Model
	}

	params := openai.ChatCompletionNewParams{
		Model:    model,
		Messages: messages,
	}

	// Enable vLLM native thinking mode (chat_template_kwargs: {thinking: true})
	params.SetExtraFields(map[string]any{
		"chat_template_kwargs": map[string]any{"thinking": true},
	})

	if req.Temperature > 0 {
		params.Temperature = param.NewOpt(req.Temperature)
	}
	if req.MaxTokens > 0 {
		params.MaxTokens = param.NewOpt(int64(req.MaxTokens))
	}
	if req.JSONMode {
		params.ResponseFormat = openai.ChatCompletionNewParamsResponseFormatUnion{
			OfJSONObject: &openai.ResponseFormatJSONObjectParam{},
		}
	}

	resp, err := c.client.Chat.Completions.New(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("openai chat completion: %w", err)
	}

	return convertChatResponse(resp), nil
}

// Embed gets embeddings for a batch of texts via embedding client (OpenAI) or fallback to chat client.
func (c *VLLMClient) Embed(ctx context.Context, texts []string) ([][]float64, error) {
	ec := c.client
	if c.embeddingClient != nil {
		ec = c.embeddingClient
	}
	resp, err := ec.Embeddings.New(ctx, openai.EmbeddingNewParams{
		Model: c.embeddingModel,
		Input: openai.EmbeddingNewParamsInputUnion{
			OfArrayOfStrings: texts,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("openai embeddings: %w", err)
	}

	embeddings := make([][]float64, len(resp.Data))
	for i, d := range resp.Data {
		embeddings[i] = d.Embedding
	}
	return embeddings, nil
}

// EmbedSingle gets embedding for a single text.
func (c *VLLMClient) EmbedSingle(ctx context.Context, text string) ([]float64, error) {
	embs, err := c.Embed(ctx, []string{text})
	if err != nil {
		return nil, err
	}
	if len(embs) == 0 {
		return nil, fmt.Errorf("no embedding returned")
	}
	return embs[0], nil
}

// convertChatResponse maps SDK response to domain model.
func convertChatResponse(resp *openai.ChatCompletion) *domain.ChatResponse {
	choices := make([]domain.ChatChoice, len(resp.Choices))
	for i, c := range resp.Choices {
		// Extract reasoning from non-standard fields (e.g. reasoning_content, provider_specific_fields)
		rawMsg := c.Message.RawJSON()
		reasoning := gjson.Get(rawMsg, "reasoning_content").String()
		if reasoning == "" {
			reasoning = gjson.Get(rawMsg, "provider_specific_fields.reasoning_content").String()
		}
		if reasoning == "" {
			reasoning = gjson.Get(rawMsg, "provider_specific_fields.reasoning").String()
		}

		choices[i] = domain.ChatChoice{
			Message: domain.ChatMessage{
				Role:      string(c.Message.Role),
				Content:   c.Message.Content,
				Reasoning: reasoning,
			},
			Index: int(c.Index),
		}
	}

	return &domain.ChatResponse{
		ID:      resp.ID,
		Choices: choices,
		Usage: domain.ChatUsage{
			PromptTokens:     int(resp.Usage.PromptTokens),
			CompletionTokens: int(resp.Usage.CompletionTokens),
			TotalTokens:      int(resp.Usage.TotalTokens),
		},
	}
}
