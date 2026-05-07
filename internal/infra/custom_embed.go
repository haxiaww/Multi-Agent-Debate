package infra

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/Ripefog/EpiDebate/internal/domain"
)

// CustomHTTPEmbeddingClient calls a custom /embeddings endpoint
// that returns embedding vectors with dimension configured via RAD_EMBEDDING_DIM.
//
// Request format:
//
//	POST /embeddings
//	Header: X-API-KEY: <apiKey>
//	Body: {"input": ["text1", "text2", ...]}
//
// Response format:
//
//	{"data": [[0.1, 0.2, ...], ...], "dim": <RAD_EMBEDDING_DIM>}
type CustomHTTPEmbeddingClient struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
	logger     *slog.Logger
	dim        int
}

type CustomHTTPEmbedConfig struct {
	BaseURL string
	APIKey  string
	Dim     int
	Logger  *slog.Logger
}

func NewCustomHTTPEmbeddingClient(cfg CustomHTTPEmbedConfig) *CustomHTTPEmbeddingClient {
	return &CustomHTTPEmbeddingClient{
		baseURL: cfg.BaseURL,
		apiKey:  cfg.APIKey,
		dim:     cfg.Dim,
		logger:  cfg.Logger,
		httpClient: &http.Client{
			Timeout: 60 * time.Second,
		},
	}
}

// embeddingRequest is the JSON body sent to /embeddings.
type embeddingRequest struct {
	Input []string `json:"input"`
}

// embeddingResponse is the JSON body returned by /embeddings.
type embeddingResponse struct {
	Data [][]float64 `json:"data"`
	Dim  int         `json:"dim"`
}

// Embed calls the custom /embeddings endpoint for a batch of texts.
func (c *CustomHTTPEmbeddingClient) Embed(ctx context.Context, texts []string) ([][]float64, error) {
	if len(texts) == 0 {
		return nil, nil
	}

	body, err := json.Marshal(embeddingRequest{Input: texts})
	if err != nil {
		return nil, fmt.Errorf("custom embed: marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/embeddings", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("custom embed: create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-KEY", c.apiKey)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("custom embed: HTTP request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("custom embed: endpoint returned HTTP %d: %s", resp.StatusCode, string(respBody))
	}

	var result embeddingResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("custom embed: decode response: %w", err)
	}

	if len(result.Data) != len(texts) {
		return nil, fmt.Errorf("custom embed: expected %d embeddings, got %d", len(texts), len(result.Data))
	}

	// Validate dimensions
	for i, emb := range result.Data {
		if len(emb) != c.dim {
			if c.logger != nil {
				c.logger.Warn("custom embed: dimension mismatch",
					"index", i,
					"expected", c.dim,
					"got", len(emb),
				)
			}
			return nil, fmt.Errorf("custom embed: embedding %d has dim %d, expected %d", i, len(emb), c.dim)
		}
	}

	return result.Data, nil
}

// EmbedSingle gets embedding for a single text.
func (c *CustomHTTPEmbeddingClient) EmbedSingle(ctx context.Context, text string) ([]float64, error) {
	embs, err := c.Embed(ctx, []string{text})
	if err != nil {
		return nil, err
	}
	if len(embs) == 0 {
		return nil, fmt.Errorf("custom embed: no embedding returned")
	}
	return embs[0], nil
}

// HealthCheck verifies the endpoint is reachable by embedding a test string.
func (c *CustomHTTPEmbeddingClient) HealthCheck(ctx context.Context) error {
	_, err := c.EmbedSingle(ctx, "health check")
	if err != nil {
		return fmt.Errorf("custom embedding health check failed: %w", err)
	}
	return nil
}

// Dim returns the expected embedding dimension.
func (c *CustomHTTPEmbeddingClient) Dim() int { return c.dim }

// Ensure CustomHTTPEmbeddingClient implements domain.EmbeddingClient.
var _ domain.EmbeddingClient = (*CustomHTTPEmbeddingClient)(nil)
