package framework

import (
	"encoding/json"
	"strings"

	"github.com/Ripefog/EpiDebate/internal/domain"
)

// parseJSONResponse extracts a FrameworkResponse from the LLM's JSON output.
func parseJSONResponse(raw string) (*domain.FrameworkResponse, error) {
	// Try to extract JSON from markdown code block if present
	cleaned := extractJSON(raw)

	var resp domain.FrameworkResponse
	if err := json.Unmarshal([]byte(cleaned), &resp); err != nil {
		// Fallback: treat entire response as content
		return &domain.FrameworkResponse{
			Content: strings.TrimSpace(raw),
			Stance:  domain.StanceNeut,
		}, nil
	}
	return &resp, nil
}

// extractJSON tries to pull JSON from markdown code blocks or raw text.
func extractJSON(s string) string {
	// Check for ```json ... ``` block
	if idx := strings.Index(s, "```json"); idx != -1 {
		start := idx + 7
		if end := strings.Index(s[start:], "```"); end != -1 {
			return strings.TrimSpace(s[start : start+end])
		}
	}
	// Check for ``` ... ``` block
	if idx := strings.Index(s, "```"); idx != -1 {
		start := idx + 3
		if end := strings.Index(s[start:], "```"); end != -1 {
			return strings.TrimSpace(s[start : start+end])
		}
	}
	// Check for { ... } block
	if start := strings.Index(s, "{"); start != -1 {
		if end := strings.LastIndex(s, "}"); end > start {
			return s[start : end+1]
		}
	}
	return s
}
