package dataset

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strings"

	"github.com/Ripefog/EpiDebate/internal/domain"
)

// Dataset provides a standardized interface for loading and evaluating benchmark datasets.
type Dataset interface {
	Name() string
	Load(ctx context.Context, path string) ([]*domain.DebateTopic, error)
	Evaluate(predicted, groundTruth string) (bool, error)
}

// ============================================================
// MATH-500
// ============================================================

type MATH500 struct{}

func NewMATH500() *MATH500 { return &MATH500{} }

func (d *MATH500) Name() string { return "MATH-500" }

type mathItem struct {
	Problem  string `json:"problem"`
	Solution string `json:"solution"`
	Level    int    `json:"level"`
	Type     string `json:"type"`
}

func (d *MATH500) Load(_ context.Context, path string) ([]*domain.DebateTopic, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read MATH-500: %w", err)
	}

	var items []mathItem
	if err := json.Unmarshal(data, &items); err != nil {
		// Try line-delimited JSON
		items = nil
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			var item mathItem
			if err := json.Unmarshal([]byte(line), &item); err != nil {
				continue
			}
			items = append(items, item)
		}
	}

	topics := make([]*domain.DebateTopic, len(items))
	for i, item := range items {
		topics[i] = &domain.DebateTopic{
			ID:          fmt.Sprintf("math_%d", i),
			Question:    item.Problem,
			Domain:      "mathematics",
			GroundTruth: item.Solution,
			Tags:        []string{item.Type, fmt.Sprintf("level_%d", item.Level)},
		}
	}
	return topics, nil
}

func (d *MATH500) Evaluate(predicted, groundTruth string) (bool, error) {
	return normalizeMathAnswer(predicted) == normalizeMathAnswer(groundTruth), nil
}

func normalizeMathAnswer(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, " ", "")
	s = strings.ToLower(s)
	// Extract final answer after common patterns
	for _, prefix := range []string{"theansweris", "answer:", "finalanswer:", "therefore,", "solution:"} {
		if idx := strings.LastIndex(s, prefix); idx != -1 {
			s = s[idx+len(prefix):]
		}
	}
	return strings.TrimRight(s, ".,;")
}

// ============================================================
// MMLU-Pro
// ============================================================

type MMLUPro struct{}

func NewMMLUPro() *MMLUPro { return &MMLUPro{} }

func (d *MMLUPro) Name() string { return "MMLU-Pro" }

type mmluItem struct {
	Question      string   `json:"question"`
	Options       []string `json:"options"`
	CorrectAnswer string   `json:"answer"`
	Category      string   `json:"category"`
}

func (d *MMLUPro) Load(_ context.Context, path string) ([]*domain.DebateTopic, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read MMLU-Pro: %w", err)
	}

	var items []mmluItem
	if err := json.Unmarshal(data, &items); err != nil {
		items = nil
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			var item mmluItem
			if err := json.Unmarshal([]byte(line), &item); err != nil {
				continue
			}
			items = append(items, item)
		}
	}

	topics := make([]*domain.DebateTopic, len(items))
	for i, item := range items {
		// Format question with options
		q := item.Question + "\n"
		for j, opt := range item.Options {
			q += fmt.Sprintf("%c. %s\n", 'A'+j, opt)
		}
		topics[i] = &domain.DebateTopic{
			ID:          fmt.Sprintf("mmlu_%d", i),
			Question:    q,
			Domain:      item.Category,
			GroundTruth: item.CorrectAnswer,
			Tags:        []string{item.Category, "multiple_choice"},
		}
	}
	return topics, nil
}

func (d *MMLUPro) Evaluate(predicted, groundTruth string) (bool, error) {
	pred := strings.ToUpper(strings.TrimSpace(predicted))
	gt := strings.ToUpper(strings.TrimSpace(groundTruth))
	// Extract letter answer (A, B, C, D, E, etc.)
	pred = extractLetter(pred)
	gt = extractLetter(gt)
	return pred == gt, nil
}

func extractLetter(s string) string {
	// If it's a single letter, return it
	if len(s) == 1 && s[0] >= 'A' && s[0] <= 'Z' {
		return s
	}
	// Try to find a letter at the end
	for i := len(s) - 1; i >= 0; i-- {
		if s[i] >= 'A' && s[i] <= 'Z' {
			return string(s[i])
		}
	}
	return s
}

// ============================================================
// GPQA Diamond
// ============================================================

type GPQADiamond struct{}

func NewGPQADiamond() *GPQADiamond { return &GPQADiamond{} }

func (d *GPQADiamond) Name() string { return "GPQA-Diamond" }

type gpqaItem struct {
	Question      string   `json:"question"`
	Options       []string `json:"choices"`
	CorrectAnswer string   `json:"correct_answer"`
	Domain        string   `json:"domain"`
}

func (d *GPQADiamond) Load(_ context.Context, path string) ([]*domain.DebateTopic, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read GPQA-Diamond: %w", err)
	}

	var items []gpqaItem
	if err := json.Unmarshal(data, &items); err != nil {
		items = nil
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			var item gpqaItem
			if err := json.Unmarshal([]byte(line), &item); err != nil {
				continue
			}
			items = append(items, item)
		}
	}

	topics := make([]*domain.DebateTopic, len(items))
	for i, item := range items {
		q := item.Question + "\n"
		for j, opt := range item.Options {
			q += fmt.Sprintf("%c. %s\n", 'A'+j, opt)
		}
		topics[i] = &domain.DebateTopic{
			ID:          fmt.Sprintf("gpqa_%d", i),
			Question:    q,
			Domain:      item.Domain,
			GroundTruth: item.CorrectAnswer,
			Tags:        []string{"science", "graduate_level"},
		}
	}
	return topics, nil
}

func (d *GPQADiamond) Evaluate(predicted, groundTruth string) (bool, error) {
	return strings.EqualFold(strings.TrimSpace(predicted), strings.TrimSpace(groundTruth)), nil
}

// ============================================================
// HotpotQA
// ============================================================

type HotpotQA struct{}

func NewHotpotQA() *HotpotQA { return &HotpotQA{} }

func (d *HotpotQA) Name() string { return "HotpotQA" }

type hotpotItem struct {
	Question        string   `json:"question"`
	Answer          string   `json:"answer"`
	SupportingFacts []string `json:"supporting_facts"`
	Level           string   `json:"level"`
}

func (d *HotpotQA) Load(_ context.Context, path string) ([]*domain.DebateTopic, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read HotpotQA: %w", err)
	}

	var items []hotpotItem
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var item hotpotItem
		if err := json.Unmarshal([]byte(line), &item); err != nil {
			continue
		}
		items = append(items, item)
	}

	topics := make([]*domain.DebateTopic, len(items))
	for i, item := range items {
		topics[i] = &domain.DebateTopic{
			ID:          fmt.Sprintf("hotpot_%d", i),
			Question:    item.Question,
			Domain:      "multi_hop_qa",
			GroundTruth: item.Answer,
			Tags:        []string{"multi_hop", item.Level},
		}
	}
	return topics, nil
}

func (d *HotpotQA) Evaluate(predicted, groundTruth string) (bool, error) {
	return f1Match(predicted, groundTruth) >= 0.5, nil
}

// f1Match computes token-level F1 between predicted and ground truth.
func f1Match(predicted, gt string) float64 {
	predTokens := tokenize(predicted)
	gtTokens := tokenize(gt)

	if len(predTokens) == 0 || len(gtTokens) == 0 {
		return 0.0
	}

	predSet := make(map[string]int)
	for _, t := range predTokens {
		predSet[t]++
	}
	gtSet := make(map[string]int)
	for _, t := range gtTokens {
		gtSet[t]++
	}

	var common int
	for token, count := range predSet {
		if gtCount, ok := gtSet[token]; ok {
			common += min(count, gtCount)
		}
	}

	if common == 0 {
		return 0.0
	}

	precision := float64(common) / float64(len(predTokens))
	recall := float64(common) / float64(len(gtTokens))

	return 2 * precision * recall / (precision + recall)
}

func tokenize(s string) []string {
	s = strings.ToLower(strings.TrimSpace(s))
	return strings.Fields(s)
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// ============================================================
// Generic Dataset (for ABC-Challenge, HARD-Bench, TempQuestions, FreshQA)
// ============================================================

type GenericDataset struct {
	name     string
	domain   string
	evalMode string // "exact", "f1", "includes"
}

func NewGenericDataset(name, domain, evalMode string) *GenericDataset {
	return &GenericDataset{name: name, domain: domain, evalMode: evalMode}
}

type genericItem struct {
	Question    string `json:"question"`
	Answer      string `json:"answer"`
	GroundTruth string `json:"ground_truth"`
	Category    string `json:"category"`
}

func (d *GenericDataset) Name() string { return d.name }

func (d *GenericDataset) Load(_ context.Context, path string) ([]*domain.DebateTopic, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", d.name, err)
	}

	var items []genericItem
	if err := json.Unmarshal(data, &items); err != nil {
		items = nil
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			var item genericItem
			if err := json.Unmarshal([]byte(line), &item); err != nil {
				continue
			}
			items = append(items, item)
		}
	}

	topics := make([]*domain.DebateTopic, len(items))
	for i, item := range items {
		gt := item.GroundTruth
		if gt == "" {
			gt = item.Answer
		}
		topics[i] = &domain.DebateTopic{
			ID:          fmt.Sprintf("%s_%d", strings.ToLower(d.name), i),
			Question:    item.Question,
			Domain:      d.domain,
			GroundTruth: gt,
			Tags:        []string{item.Category},
		}
	}
	return topics, nil
}

func (d *GenericDataset) Evaluate(predicted, groundTruth string) (bool, error) {
	switch d.evalMode {
	case "exact":
		return strings.EqualFold(strings.TrimSpace(predicted), strings.TrimSpace(groundTruth)), nil
	case "f1":
		return f1Match(predicted, groundTruth) >= 0.5, nil
	case "includes":
		return strings.Contains(
			strings.ToLower(predicted),
			strings.ToLower(strings.TrimSpace(groundTruth)),
		), nil
	default:
		return strings.EqualFold(strings.TrimSpace(predicted), strings.TrimSpace(groundTruth)), nil
	}
}

// ============================================================
// Dataset Registry
// ============================================================

// GetDataset returns the appropriate dataset loader by name.
func GetDataset(name string) (Dataset, error) {
	switch strings.ToLower(name) {
	case "math-500", "math500", "math":
		return NewMATH500(), nil
	case "mmlu-pro", "mmlupro", "mmlu":
		return NewMMLUPro(), nil
	case "gpqa-diamond", "gpqadiamond", "gpqa":
		return NewGPQADiamond(), nil
	case "hotpotqa", "hotpot":
		return NewHotpotQA(), nil
	case "arc-challenge", "arc":
		return NewGenericDataset("ARC-Challenge", "commonsense_science", "f1"), nil
	case "big-bench-hard", "bbh", "bigbenchhard":
		return NewGenericDataset("BIG-Bench-Hard", "adversarial_reasoning", "exact"), nil
	case "tempquestions", "temp":
		return NewGenericDataset("TempQuestions", "temporal_reasoning", "f1"), nil
	case "freshqa", "fresh":
		return NewGenericDataset("FreshQA", "knowledge", "includes"), nil
	case "benchmark-3levels", "benchmark_3levels", "3levels":
		return NewGenericDataset("benchmark_3levels", "debate", "includes"), nil
	default:
		return nil, fmt.Errorf("unknown dataset: %s", name)
	}
}

// AvailableDatasets returns all supported dataset names.
func AvailableDatasets() []string {
	return []string{
		"MATH-500", "MMLU-Pro", "GPQA-Diamond", "HotpotQA",
		"ARC-Challenge", "BIG-Bench-Hard", "TempQuestions", "FreshQA",
		"benchmark_3levels",
	}
}

// ComputeAccuracy computes accuracy from a list of correct/incorrect results.
func ComputeAccuracy(results []bool) float64 {
	if len(results) == 0 {
		return 0.0
	}
	var correct int
	for _, r := range results {
		if r {
			correct++
		}
	}
	return float64(correct) / float64(len(results))
}

// ComputeMeanStd computes mean and standard deviation.
func ComputeMeanStd(values []float64) (mean, std float64) {
	if len(values) == 0 {
		return 0, 0
	}
	var sum float64
	for _, v := range values {
		sum += v
	}
	mean = sum / float64(len(values))

	if len(values) < 2 {
		return mean, 0
	}

	var variance float64
	for _, v := range values {
		diff := v - mean
		variance += diff * diff
	}
	variance /= float64(len(values) - 1)
	std = math.Sqrt(variance)
	return mean, std
}
