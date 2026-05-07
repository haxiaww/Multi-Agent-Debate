package benchmark

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Ripefog/EpiDebate/internal/config"
	"github.com/Ripefog/EpiDebate/internal/dataset"
	"github.com/Ripefog/EpiDebate/internal/domain"
	"github.com/Ripefog/EpiDebate/internal/experiment"
)

// Runner executes benchmarks across datasets and experiment configurations.
type Runner struct {
	cfg     *config.Config
	logger  *slog.Logger
	workers int // parallel sample workers (default 1)
}

func NewRunner(cfg *config.Config, logger *slog.Logger) *Runner {
	return &Runner{cfg: cfg, logger: logger, workers: 1}
}

// SetWorkers sets the number of parallel workers for sample execution.
func (r *Runner) SetWorkers(n int) {
	if n < 1 {
		n = 1
	}
	r.workers = n
}

// BenchmarkResult holds results for a single dataset × config run.
type BenchmarkResult struct {
	DatasetName   string            `json:"dataset_name"`
	ExperimentID  string            `json:"experiment_id"`
	Samples       int               `json:"samples"`
	Accuracy      float64           `json:"accuracy"`
	EQMAverage    float64           `json:"eqm_average"`
	EQMStd        float64           `json:"eqm_std"`
	RADScore      float64           `json:"rad_score"`
	RADStd        float64           `json:"rad_std"`
	AvgLatencyMs  int64             `json:"avg_latency_ms"`
	Timestamp     time.Time         `json:"timestamp"`
	PerSample     []*SampleResult   `json:"per_sample,omitempty"`
}

// SampleResult holds results for a single topic within a benchmark.
type SampleResult struct {
	TopicID     string  `json:"topic_id"`
	Correct     bool    `json:"correct"`
	Confidence  float64 `json:"confidence"`
	EQMAverage  float64 `json:"eqm_average"`
	RADScore    float64 `json:"rad_score"`
	LatencyMs   int64   `json:"latency_ms"`
}

// Run executes a benchmark for a given dataset and experiment configuration.
func (r *Runner) Run(ctx context.Context, datasetName, configID, dataPath string, maxSamples int) (*BenchmarkResult, error) {
	// Load dataset
	ds, err := dataset.GetDataset(datasetName)
	if err != nil {
		return nil, fmt.Errorf("get dataset: %w", err)
	}

	topics, err := ds.Load(ctx, dataPath)
	if err != nil {
		return nil, fmt.Errorf("load dataset %s: %w", datasetName, err)
	}

	// Limit samples
	if maxSamples > 0 && maxSamples < len(topics) {
		topics = topics[:maxSamples]
	}

	// Get experiment config
	var expCfg *domain.ExperimentConfig
	configs := config.GetExperimentConfigs()
	for _, c := range configs {
		if c.ID == configID {
			expCfg = c
			break
		}
	}
	if expCfg == nil {
		return nil, fmt.Errorf("experiment config %s not found", configID)
	}

	r.logger.Info("Starting benchmark",
		"dataset", datasetName,
		"config", configID,
		"samples", len(topics),
	)

	expRunner := experiment.NewRunner(r.cfg, r.logger)

	// Ordered result slots and atomics for aggregation
	sampleResults := make([]*SampleResult, len(topics))
	var totalLatency atomic.Int64
	var correctCount atomic.Int32
	var eqmScoresMu sync.Mutex
	var eqmScores, radScores []float64

	if r.workers <= 1 {
		// Sequential mode (original behavior)
		for i, topic := range topics {
			r.runSample(ctx, expRunner, ds, expCfg, i, len(topics), topic,
				sampleResults, &totalLatency, &correctCount, &eqmScoresMu, &eqmScores, &radScores)
		}
	} else {
		// Parallel worker pool
		type indexedTopic struct {
			idx   int
			topic *domain.DebateTopic
		}
		jobs := make(chan indexedTopic, len(topics))

		var wg sync.WaitGroup
		for w := 0; w < r.workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for job := range jobs {
					r.runSample(ctx, expRunner, ds, expCfg, job.idx, len(topics), job.topic,
						sampleResults, &totalLatency, &correctCount, &eqmScoresMu, &eqmScores, &radScores)
				}
			}()
		}

		for i, topic := range topics {
			jobs <- indexedTopic{idx: i, topic: topic}
		}
		close(jobs)
		wg.Wait()
	}

	results := make([]*SampleResult, 0, len(topics))
	for _, sr := range sampleResults {
		if sr != nil {
			results = append(results, sr)
		}
	}

	// Compute aggregate stats
	accuracy := float64(correctCount.Load()) / float64(len(topics))
	eqmMean, eqmStd := stats(eqmScores)
	radMean, radStd := stats(radScores)

	var avgLatency int64
	if len(topics) > 0 {
		avgLatency = totalLatency.Load() / int64(len(topics))
	}

	benchResult := &BenchmarkResult{
		DatasetName:  datasetName,
		ExperimentID: configID,
		Samples:      len(topics),
		Accuracy:     accuracy,
		EQMAverage:   eqmMean,
		EQMStd:       eqmStd,
		RADScore:     radMean,
		RADStd:       radStd,
		AvgLatencyMs: avgLatency,
		Timestamp:    time.Now(),
		PerSample:    results,
	}

	// Save results
	if err := r.saveResult(benchResult); err != nil {
		r.logger.Warn("Failed to save benchmark result", "error", err)
	}

	r.logger.Info("Benchmark completed",
		"dataset", datasetName,
		"config", configID,
		"accuracy", fmt.Sprintf("%.3f", accuracy),
		"eqm_avg", fmt.Sprintf("%.3f ± %.3f", eqmMean, eqmStd),
		"rad_avg", fmt.Sprintf("%.3f ± %.3f", radMean, radStd),
	)

	return benchResult, nil
}

// RunAllConfigs runs benchmark across all T1-T12 configs for a given dataset.
func (r *Runner) RunAllConfigs(ctx context.Context, datasetName, dataPath string, maxSamples int) ([]*BenchmarkResult, error) {
	configs := config.GetExperimentConfigs()
	results := make([]*BenchmarkResult, 0, len(configs))

	for _, cfg := range configs {
		result, err := r.Run(ctx, datasetName, cfg.ID, dataPath, maxSamples)
		if err != nil {
			r.logger.Error("Config benchmark failed", "config", cfg.ID, "error", err)
			continue
		}
		results = append(results, result)
	}

	// Save comparison table
	if err := r.saveComparisonCSV(datasetName, results); err != nil {
		r.logger.Warn("Failed to save comparison CSV", "error", err)
	}

	return results, nil
}

// runSample executes a single benchmark sample and stores the result.
func (r *Runner) runSample(
	ctx context.Context,
	expRunner *experiment.Runner,
	ds dataset.Dataset,
	expCfg *domain.ExperimentConfig,
	idx, total int,
	topic *domain.DebateTopic,
	sampleResults []*SampleResult,
	totalLatency *atomic.Int64,
	correctCount *atomic.Int32,
	eqmScoresMu *sync.Mutex,
	eqmScores, radScores *[]float64,
) {
	start := time.Now()

	r.logger.Info("Running sample",
		"index", idx+1,
		"total", total,
		"topic_id", topic.ID,
	)

	result, err := expRunner.RunSingle(ctx, expCfg, *topic)
	if err != nil {
		r.logger.Error("Sample failed",
			"topic_id", topic.ID,
			"error", err,
		)
		sampleResults[idx] = &SampleResult{
			TopicID:   topic.ID,
			Correct:   false,
			LatencyMs: time.Since(start).Milliseconds(),
		}
		totalLatency.Add(time.Since(start).Milliseconds())
		return
	}

	predicted := result.Answer
	if predicted == "" {
		predicted = result.Conclusion
	}
	correct, evalErr := ds.Evaluate(predicted, topic.GroundTruth)
	if evalErr != nil {
		r.logger.Warn("Evaluation failed", "topic_id", topic.ID, "error", evalErr)
	}

	latency := time.Since(start).Milliseconds()
	totalLatency.Add(latency)

	if correct {
		correctCount.Add(1)
	}

	eqmScoresMu.Lock()
	*eqmScores = append(*eqmScores, result.EQMAverage)
	*radScores = append(*radScores, result.RADScore)
	eqmScoresMu.Unlock()

	sampleResults[idx] = &SampleResult{
		TopicID:    topic.ID,
		Correct:    correct,
		Confidence: result.Confidence,
		EQMAverage: result.EQMAverage,
		RADScore:   result.RADScore,
		LatencyMs:  latency,
	}

	r.logger.Info("Sample completed",
		"topic_id", topic.ID,
		"correct", correct,
		"eqm", fmt.Sprintf("%.3f", result.EQMAverage),
		"rad", fmt.Sprintf("%.3f", result.RADScore),
		"latency_ms", latency,
	)
}

func (r *Runner) saveResult(result *BenchmarkResult) error {
	dir := "data/results/benchmark"
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	path := filepath.Join(dir, fmt.Sprintf("%s_%s_%s.json",
		result.DatasetName,
		result.ExperimentID,
		result.Timestamp.Format("20060102_150405"),
	))

	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

func (r *Runner) saveComparisonCSV(datasetName string, results []*BenchmarkResult) error {
	dir := "data/results/benchmark"
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	path := filepath.Join(dir, fmt.Sprintf("%s_comparison_%s.csv",
		datasetName,
		time.Now().Format("20060102_150405"),
	))

	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	w := csv.NewWriter(f)
	defer w.Flush()

	header := []string{"Config", "Samples", "Accuracy", "EQM_Mean", "EQM_Std", "RAD_Mean", "RAD_Std", "Avg_Latency_ms"}
	if err := w.Write(header); err != nil {
		return err
	}

	for _, r := range results {
		row := []string{
			r.ExperimentID,
			fmt.Sprintf("%d", r.Samples),
			fmt.Sprintf("%.4f", r.Accuracy),
			fmt.Sprintf("%.4f", r.EQMAverage),
			fmt.Sprintf("%.4f", r.EQMStd),
			fmt.Sprintf("%.4f", r.RADScore),
			fmt.Sprintf("%.4f", r.RADStd),
			fmt.Sprintf("%d", r.AvgLatencyMs),
		}
		if err := w.Write(row); err != nil {
			return err
		}
	}

	return nil
}

func stats(values []float64) (mean, std float64) {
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
