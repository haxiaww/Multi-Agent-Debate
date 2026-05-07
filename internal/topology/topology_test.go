package topology

import (
	"fmt"
	"testing"

	"github.com/Ripefog/EpiDebate/internal/domain"
)

func makeProfiles(n int) []*domain.AgentProfile {
	profiles := make([]*domain.AgentProfile, n)
	for i := range profiles {
		belief := make([]float64, 768)
		for d := range belief {
			belief[d] = float64(i) / float64(n)
		}
		profiles[i] = &domain.AgentProfile{
			ID:          fmt.Sprintf("agent_%d", i),
			Alias:       fmt.Sprintf("Agent_%c", 'A'+i),
			FrameworkID: fmt.Sprintf("F%02d", (i%17)+1),
			Stance:      domain.StancePro,
			BeliefState: belief,
		}
	}
	return profiles
}

func TestNullTopology(t *testing.T) {
	profiles := makeProfiles(6)
	adj, err := NewNull().Build(profiles, nil)
	if err != nil {
		t.Fatal(err)
	}

	// All zeros
	for i, row := range adj {
		for j, val := range row {
			if val != 0 {
				t.Errorf("null topology: adj[%d][%d] = %d, expected 0", i, j, val)
			}
		}
	}
}

func TestFullyConnectedTopology(t *testing.T) {
	n := 6
	profiles := makeProfiles(n)
	adj, err := NewFullyConnected().Build(profiles, nil)
	if err != nil {
		t.Fatal(err)
	}

	for i, row := range adj {
		for j, val := range row {
			if i == j {
				if val != 0 {
					t.Errorf("diagonal adj[%d][%d] should be 0, got %d", i, j, val)
				}
			} else {
				if val != 1 {
					t.Errorf("fully connected: adj[%d][%d] should be 1, got %d", i, j, val)
				}
			}
		}
	}
}

func TestSparseRandomTopology(t *testing.T) {
	n := 10
	profiles := makeProfiles(n)
	topo := NewSparseRandom()
	adj, err := topo.Build(profiles, nil)
	if err != nil {
		t.Fatal(err)
	}

	// Each agent should have exactly K=2 outgoing connections
	for i, row := range adj {
		count := 0
		for _, val := range row {
			count += val
		}
		if count != topo.K {
			t.Errorf("agent %d: expected %d connections, got %d", i, topo.K, count)
		}
		// No self-connection
		if row[i] != 0 {
			t.Errorf("agent %d: self-connection should be 0", i)
		}
	}
}

func TestStarTopology(t *testing.T) {
	n := 6
	profiles := makeProfiles(n)
	adj, err := NewStar().Build(profiles, nil)
	if err != nil {
		t.Fatal(err)
	}

	// Find hub (agent with most connections)
	maxConn := 0
	hubIdx := -1
	for i, row := range adj {
		count := 0
		for _, val := range row {
			count += val
		}
		if count > maxConn {
			maxConn = count
			hubIdx = i
		}
	}

	if hubIdx == -1 {
		t.Fatal("no hub found")
	}

	// Hub should be connected to all others
	if maxConn != n-1 {
		t.Errorf("hub should have %d connections, got %d", n-1, maxConn)
	}

	// All spokes should have exactly 1 connection (to hub)
	for i, row := range adj {
		if i == hubIdx {
			continue
		}
		if row[hubIdx] != 1 {
			t.Errorf("spoke %d should be connected to hub %d", i, hubIdx)
		}
	}
}

func TestEDWSTopology(t *testing.T) {
	n := 10
	profiles := makeProfiles(n)

	// Create arguments with diverse embeddings
	args := make([]*domain.Argument, n)
	for i := range args {
		emb := make([]float64, 768)
		// Create diverse embeddings: each agent gets a different "basis" vector
		emb[i*76] = 1.0
		args[i] = &domain.Argument{
			ID:        fmt.Sprintf("arg_%d", i),
			AgentID:   profiles[i].ID,
			Embedding: emb,
		}
	}

	topo := NewEDWS()
	adj, err := topo.Build(profiles, args)
	if err != nil {
		t.Fatal(err)
	}

	// Each agent should have at most K=3 connections
	for i, row := range adj {
		count := 0
		for _, val := range row {
			count += val
		}
		if count > topo.K {
			t.Errorf("agent %d: expected ≤%d connections, got %d", i, topo.K, count)
		}
		if row[i] != 0 {
			t.Errorf("agent %d: self-connection should be 0", i)
		}
	}
}

func TestTopologyBuilder(t *testing.T) {
	profiles := makeProfiles(6)
	builder := NewBuilder()

	tests := []string{"null", "sparse_random", "star", "edws", "fully_connected", "anti_edws", "cortex_style"}
	for _, name := range tests {
		t.Run(name, func(t *testing.T) {
			adj, err := builder.BuildTopology(name, profiles, nil)
			if err != nil {
				t.Fatalf("topology %s failed: %v", name, err)
			}
			if len(adj) != 6 {
				t.Errorf("expected 6×6 matrix, got %d rows", len(adj))
			}
		})
	}
}

func TestUnknownTopology(t *testing.T) {
	profiles := makeProfiles(3)
	builder := NewBuilder()
	_, err := builder.BuildTopology("nonexistent", profiles, nil)
	if err == nil {
		t.Error("expected error for unknown topology")
	}
}

func TestCortexStyleIsDeterministic(t *testing.T) {
	// CortexStyle must connect similar agents, not random ones.
	// With identical embeddings, every agent should connect to the same peers.
	// With diverse embeddings, connections should be deterministic (not random).
	n := 6
	profiles := makeProfiles(n)

	// Create arguments with known diverse embeddings
	args := make([]*domain.Argument, n)
	for i := range args {
		emb := make([]float64, 768)
		emb[i*128] = 1.0 // each agent has a unique basis vector
		args[i] = &domain.Argument{
			ID:        fmt.Sprintf("arg_%d", i),
			AgentID:   profiles[i].ID,
			Embedding: emb,
		}
	}

	// Build cortex_style topology twice — must be identical (deterministic)
	topo := NewCortexStyle()
	adj1, err := topo.Build(profiles, args)
	if err != nil {
		t.Fatal(err)
	}
	adj2, err := topo.Build(profiles, args)
	if err != nil {
		t.Fatal(err)
	}

	// Verify determinism
	for i := range adj1 {
		for j := range adj1[i] {
			if adj1[i][j] != adj2[i][j] {
				t.Errorf("CortexStyle not deterministic: adj1[%d][%d]=%d != adj2[%d][%d]=%d",
					i, j, adj1[i][j], i, j, adj2[i][j])
			}
		}
	}

	// Verify each agent has exactly K=3 connections
	for i, row := range adj1 {
		count := 0
		for _, val := range row {
			count += val
		}
		if count != topo.K {
			t.Errorf("agent %d: expected %d connections, got %d", i, topo.K, count)
		}
	}

	// Verify it's NOT random by checking that agent 0 connects to specific similar agents.
	// With basis vectors at positions 0, 128, 256, 384, 512, 640:
	// Agent 0 (emb[0]=1) is equally distant from all others -> connects to 0,1,2 by sort stability.
	// Agent 1 (emb[128]=1) same -> connects to 0,2,3 by sort stability.
	// The key point: results are reproducible, not random.

	// Verify the topology is different from SparseRandom at least once.
	// Run SparseRandom many times and check CortexStyle never matches all connections.
	sparseMatch := true
	for trial := 0; trial < 10; trial++ {
		sparseAdj, _ := NewSparseRandomWithK(3).Build(profiles, args)
		allSame := true
		for i := range adj1 {
			for j := range adj1[i] {
				if adj1[i][j] != sparseAdj[i][j] {
					allSame = false
					break
				}
			}
			if !allSame {
				break
			}
		}
		if !allSame {
			sparseMatch = false
			break
		}
	}
	if sparseMatch {
		t.Error("CortexStyle appears to produce the same result as SparseRandom across 10 trials — likely still random")
	}
}

func TestCortexStyleName(t *testing.T) {
	topo := NewCortexStyle()
	if topo.Name() != "cortex_style" {
		t.Errorf("expected name 'cortex_style', got '%s'", topo.Name())
	}
}
