package domain

import "fmt"

type ErrTopologyBuild struct {
	Topology string
	Reason   string
}

func (e *ErrTopologyBuild) Error() string {
	return fmt.Sprintf("topology %q: %s", e.Topology, e.Reason)
}

type ErrFrameworkNotFound struct {
	ID string
}

func (e *ErrFrameworkNotFound) Error() string {
	return fmt.Sprintf("framework %q not found", e.ID)
}

type ErrEQMThreshold struct {
	Score     float64
	Threshold float64
}

func (e *ErrEQMThreshold) Error() string {
	return fmt.Sprintf("EQM score %.3f below threshold %.3f", e.Score, e.Threshold)
}

type ErrSycophancyDetected struct {
	AgentID string
	Type    SycophancyType
	Score   float64
}

func (e *ErrSycophancyDetected) Error() string {
	return fmt.Sprintf("sycophancy detected: agent=%s type=%s score=%.3f", e.AgentID, e.Type, e.Score)
}

type ErrDebateFailed struct {
	SessionID string
	Reason    string
}

func (e *ErrDebateFailed) Error() string {
	return fmt.Sprintf("debate %s failed: %s", e.SessionID, e.Reason)
}

type ErrVLLMRequest struct {
	Endpoint string
	Status   int
	Body     string
}

func (e *ErrVLLMRequest) Error() string {
	return fmt.Sprintf("vLLM %s: status=%d body=%s", e.Endpoint, e.Status, e.Body)
}
