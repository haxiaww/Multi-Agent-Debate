package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/joho/godotenv"
	"github.com/spf13/cobra"

	"github.com/Ripefog/EpiDebate/internal/benchmark"
	"github.com/Ripefog/EpiDebate/internal/config"
	"github.com/Ripefog/EpiDebate/internal/dataset"
	"github.com/Ripefog/EpiDebate/internal/experiment"
)

func main() {
	_ = godotenv.Load()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	rootCmd := &cobra.Command{
		Use:   "epidebate",
		Short: "EpiDebate — Multi-Agent Debate with Epistemic Measurement",
	}

	// serve command
	serveCmd := &cobra.Command{
		Use:   "serve",
		Short: "Start the EpiDebate debate service",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load()
			if err != nil {
				return fmt.Errorf("load config: %w", err)
			}

			logger.Info("EpiDebate service starting",
				"vllm", cfg.VLLM.BaseURL,
				"redis", cfg.Redis.Addr,
			)

			// TODO: Start Temporal worker, HTTP API server
			logger.Info("Service ready")
			select {}
		},
	}

	// run command — execute a specific experiment
	var experimentID string
	runCmd := &cobra.Command{
		Use:   "run",
		Short: "Run an experiment (T1-T12) or 'all'",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load()
			if err != nil {
				return fmt.Errorf("load config: %w", err)
			}

			runner := experiment.NewRunner(cfg, logger)
			ctx := context.Background()

			if experimentID == "all" {
				results, err := runner.RunAll(ctx)
				if err != nil {
					return err
				}
				for _, r := range results {
					logger.Info("Experiment completed",
						"id", r.ExperimentID,
						"eqm_avg", fmt.Sprintf("%.3f", r.EQMAverage),
						"rad", fmt.Sprintf("%.3f", r.RADScore),
						"latency_ms", r.LatencyMs,
					)
				}
			} else {
				result, err := runner.RunByID(ctx, experimentID)
				if err != nil {
					return err
				}
				logger.Info("Experiment completed",
					"id", result.ExperimentID,
					"eqm_avg", fmt.Sprintf("%.3f", result.EQMAverage),
					"rad", fmt.Sprintf("%.3f", result.RADScore),
					"latency_ms", result.LatencyMs,
				)
			}
			return nil
		},
	}
	runCmd.Flags().StringVarP(&experimentID, "experiment", "e", "T1", "Experiment ID (T1-T12) or 'all'")

	// benchmark command — run benchmarks on datasets
	var (
		benchDataset  string
		benchConfig   string
		benchData     string
		benchSamples  int
		benchAll      bool
		benchParallel int
	)
	benchCmd := &cobra.Command{
		Use:   "benchmark",
		Short: "Run benchmarks on datasets",
		Long: `Run EpiDebate benchmarks on supported datasets.

Supports 8 datasets: MATH-500, MMLU-Pro, GPQA-Diamond, HotpotQA,
ABC-Challenge, HARD-Bench, TempQuestions, FreshQA.

Examples:
  epidebate benchmark --dataset MATH-500 --config T1 --data ./data/raw/math500.json --samples 100
  epidebate benchmark --dataset MMLU-Pro --config T1 --data ./data/raw/mmlu_pro.json --samples 500 --parallel 4`,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load()
			if err != nil {
				return fmt.Errorf("load config: %w", err)
			}

			benchRunner := benchmark.NewRunner(cfg, logger)
			benchRunner.SetWorkers(benchParallel)
			ctx := context.Background()

			if benchParallel > 1 {
				logger.Info("Parallel mode enabled", "workers", benchParallel)
			}

			if benchAll {
				results, err := benchRunner.RunAllConfigs(ctx, benchDataset, benchData, benchSamples)
				if err != nil {
					return err
				}
				fmt.Printf("\n=== Benchmark Summary: %s ===\n", benchDataset)
				fmt.Printf("%-6s %-8s %-10s %-12s %-12s\n", "Config", "Samples", "Accuracy", "EQM (mean±std)", "RAD (mean±std)")
				fmt.Println(strings.Repeat("-", 55))
				for _, r := range results {
					fmt.Printf("%-6s %-8d %-10.4f %.3f±%.3f    %.3f±%.3f\n",
						r.ExperimentID, r.Samples, r.Accuracy,
						r.EQMAverage, r.EQMStd, r.RADScore, r.RADStd)
				}
			} else {
				result, err := benchRunner.Run(ctx, benchDataset, benchConfig, benchData, benchSamples)
				if err != nil {
					return err
				}
				fmt.Printf("\n=== Benchmark Result ===\n")
				fmt.Printf("Dataset:  %s\n", result.DatasetName)
				fmt.Printf("Config:   %s\n", result.ExperimentID)
				fmt.Printf("Samples:  %d\n", result.Samples)
				fmt.Printf("Accuracy: %.4f\n", result.Accuracy)
				fmt.Printf("EQM:      %.4f ± %.4f\n", result.EQMAverage, result.EQMStd)
				fmt.Printf("RAD:      %.4f ± %.4f\n", result.RADScore, result.RADStd)
				fmt.Printf("Latency:  %d ms avg\n", result.AvgLatencyMs)
			}
			return nil
		},
	}
	benchCmd.Flags().StringVarP(&benchDataset, "dataset", "d", "", "Dataset name (required)")
	benchCmd.Flags().StringVarP(&benchConfig, "config", "c", "T1", "Experiment config ID (T1-T12) or 'all'")
	benchCmd.Flags().StringVarP(&benchData, "data", "f", "", "Path to dataset file (required)")
	benchCmd.Flags().IntVarP(&benchSamples, "samples", "n", 0, "Max samples to run (0 = all)")
	benchCmd.Flags().BoolVarP(&benchAll, "all-configs", "a", false, "Run all T1-T12 configs")
	benchCmd.Flags().IntVarP(&benchParallel, "parallel", "p", 1, "Number of parallel workers")
	benchCmd.MarkFlagRequired("dataset")
	benchCmd.MarkFlagRequired("data")

	// list command — show available experiments and datasets
	listCmd := &cobra.Command{
		Use:   "list",
		Short: "List available experiments and datasets",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Println("=== Experiment Configs ===")
			configs := config.GetExperimentConfigs()
			fmt.Printf("%-4s %-25s %-50s %-6s %-6s\n", "ID", "Name", "Description", "Agents", "Rounds")
			fmt.Println(strings.Repeat("-", 95))
			for _, c := range configs {
				fmt.Printf("%-4s %-25s %-50s %-6d %-6d\n", c.ID, c.Name, c.Description, c.NumAgents, c.MaxRounds)
			}

			fmt.Println("\n=== Supported Datasets ===")
			for _, ds := range dataset.AvailableDatasets() {
				fmt.Printf("  • %s\n", ds)
			}
		},
	}

	rootCmd.AddCommand(serveCmd, runCmd, benchCmd, listCmd)

	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}
