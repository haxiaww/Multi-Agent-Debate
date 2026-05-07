package infra

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
)

// TemporalWorker manages Temporal.io workflow orchestration for debate phases.
// Provides retries, timeouts, and durable execution of the 5-phase debate pipeline.
type TemporalWorker struct {
	host      string
	namespace string
	queue     string
	c         client.Client
	worker    worker.Worker
	logger    *slog.Logger
}

func NewTemporalWorker(host, namespace, taskQueue string, logger *slog.Logger) *TemporalWorker {
	return &TemporalWorker{
		host:      host,
		namespace: namespace,
		queue:     taskQueue,
		logger:    logger,
	}
}

// Start connects to Temporal server and registers workflows + activities.
func (w *TemporalWorker) Start() error {
	var err error
	w.c, err = client.Dial(client.Options{
		HostPort:  w.host,
		Namespace: w.namespace,
	})
	if err != nil {
		return fmt.Errorf("temporal dial: %w", err)
	}

	w.worker = worker.New(w.c, w.queue, worker.Options{})
	w.worker.RegisterWorkflow(DebateWorkflow)
	// Activities are registered via the activity handler passed to RunDebate

	w.logger.Info("Temporal worker started",
		"host", w.host,
		"namespace", w.namespace,
		"queue", w.queue,
	)

	return w.worker.Start()
}

// Stop gracefully shuts down the worker and closes the Temporal client.
func (w *TemporalWorker) Stop() {
	if w.worker != nil {
		w.worker.Stop()
	}
	if w.c != nil {
		w.c.Close()
	}
}

// Client returns the underlying Temporal client for starting workflows.
func (w *TemporalWorker) Client() client.Client {
	return w.c
}

// ============================================================
// Workflow Types
// ============================================================

// DebateRequest is the input to a DebateWorkflow.
type DebateRequest struct {
	ExperimentID string `json:"experiment_id"`
	TopicID      string `json:"topic_id"`
	Question     string `json:"question"`
	Domain       string `json:"domain"`
	GroundTruth  string `json:"ground_truth"`
}

// DebateResult is the output of a DebateWorkflow.
type DebateResult struct {
	SessionID      string  `json:"session_id"`
	ExperimentID   string  `json:"experiment_id"`
	Conclusion     string  `json:"conclusion"`
	Confidence     float64 `json:"confidence"`
	EQMAverage     float64 `json:"eqm_average"`
	RADScore       float64 `json:"rad_score"`
	Correct        bool    `json:"correct"`
	LatencyMs      int64   `json:"latency_ms"`
}

// DebateWorkflow is the Temporal workflow that orchestrates a full 5-phase debate.
// It delegates to the Engine via activities, providing durable execution with retries.
func DebateWorkflow(ctx workflow.Context, req DebateRequest) (*DebateResult, error) {
	ao := workflow.ActivityOptions{
		StartToCloseTimeout: 10 * time.Minute,
		HeartbeatTimeout:    60 * time.Second,
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval:    5 * time.Second,
			BackoffCoefficient: 2.0,
			MaximumInterval:    60 * time.Second,
			MaximumAttempts:    3,
		},
	}
	ctx = workflow.WithActivityOptions(ctx, ao)

	startTime := workflow.Now(ctx)

	// Run the full debate as a single activity (simplifies state management)
	var result DebateResult
	err := workflow.ExecuteActivity(ctx, RunDebateActivity, req).Get(ctx, &result)
	if err != nil {
		return nil, fmt.Errorf("debate activity: %w", err)
	}

	result.LatencyMs = workflow.Now(ctx).Sub(startTime).Milliseconds()
	return &result, nil
}

// RunDebateActivity is the activity that executes a full debate.
// This is a thin wrapper — the actual logic lives in the Engine.
// The activity function is set at runtime via the activity registry.
var RunDebateActivity func(ctx context.Context, req DebateRequest) (*DebateResult, error)
