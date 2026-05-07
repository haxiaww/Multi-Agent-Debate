package metrics

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"math/rand"
	"strings"

	"github.com/Ripefog/EpiDebate/internal/config"
	"github.com/Ripefog/EpiDebate/internal/domain"
)

// RADCalculator computes Reasoning Approach Diversity.
//
// Proposal definition:
//
//	RAD(T) = Vol(ConvexHull({φ(τ_i)}_{i=1}^N)) / Vol_max
//
// Where:
//   - T = {τ_1, …, τ_N} are reasoning traces of N framework agents
//   - φ : T → R^d is sentence-transformer embedding (all-mpnet-base-v2, d=768)
//   - ConvexHull(·) is the convex hull in R^d
//   - Vol_max is the volume of the bounding hypercube in R^d (= 2^d)
//
// Two scores are reported:
//   - Score (practical): Vol(hull) / Vol(AABB) in [0,1]
//   - LogScore (proposal-faithful): ln(Vol_hull) - ln(2^d)
//
// Since exact convex hull volume in R^768 is intractable, the algorithm:
//  1. Projects points from R^d to R^(N-1) affine subspace
//  2. Estimates convex hull volume via Monte Carlo hit-or-miss
//  3. Computes log(RAD) in log-space for numerical stability
//
// Supports two modes:
//   - "official": Monte Carlo in full R^d, all-mpnet-base-v2, metric="RAD"
//   - "pilot": PCA reduction + brute-force OR Monte Carlo, metric="RAD_proxy"
type RADCalculator struct {
	mode           string
	embeddingModel string
	embeddingDim   int
	reducedDim     int
	mcSamples      int
	logger         *slog.Logger
}

func NewRADCalculator(cfg config.RADConfig, logger *slog.Logger) (*RADCalculator, error) {
	rc := &RADCalculator{
		mode:           cfg.Mode,
		embeddingModel: cfg.EmbeddingModel,
		embeddingDim:   cfg.EmbeddingDim,
		reducedDim:     cfg.ReducedDim,
		mcSamples:      cfg.MonteCarloSamples,
		logger:         logger,
	}
	if err := rc.validate(); err != nil {
		return nil, err
	}
	return rc, nil
}

func (c *RADCalculator) validate() error {
	switch c.mode {
	case "official":
		if c.embeddingModel == "" {
			return fmt.Errorf("RAD official mode requires RAD_EMBEDDING_MODEL to be set, got empty")
		}
		if c.embeddingDim <= 0 {
			return fmt.Errorf("RAD official mode requires RAD_EMBEDDING_DIM > 0, got %d", c.embeddingDim)
		}
	case "pilot":
		// Any model/dim allowed
	default:
		return fmt.Errorf("RAD mode must be 'pilot' or 'official', got %q", c.mode)
	}
	return nil
}

// Compute returns the RAD result with score and provenance metadata.
// Uses reasoning embeddings (arg.ReasoningEmbedding), not content embeddings.
func (c *RADCalculator) Compute(_ context.Context, args []*domain.Argument) (*domain.RADResult, error) {
	embeddings, actualDim := extractReasoningEmbeddings(args, c.logger)

	metricName := "RAD_proxy"
	paperEligible := false
	embedProvider := "openai_compatible"
	if c.mode == "official" {
		metricName = "RAD"
		paperEligible = true
		embedProvider = "custom_http"
	}

	if len(embeddings) < 2 {
		return &domain.RADResult{
			Score:             0.0,
			LogScore:          math.Inf(-1),
			MetricName:        metricName,
			PaperEligible:     paperEligible,
			Mode:              c.mode,
			EmbeddingProvider: embedProvider,
			EmbeddingModel:    c.embeddingModel,
			EmbeddingDim:      actualDim,
			NumArgs:           len(embeddings),
		}, nil
	}

	var score, logScore float64
	var methodNote string
	var mcSamples int

	if c.mode == "official" || c.reducedDim <= 0 {
		// Official mode: Monte Carlo convex hull volume in R^d via affine projection
		score, logScore, methodNote = computeMonteCarloRAD(embeddings, actualDim, c.mcSamples)
		mcSamples = c.mcSamples
	} else {
		// Pilot mode with PCA fallback
		score, logScore, methodNote = computePCARAD(embeddings, actualDim, c.reducedDim)
	}

	return &domain.RADResult{
		Score:             math.Max(0.0, math.Min(1.0, score)),
		LogScore:          logScore,
		MetricName:        metricName,
		PaperEligible:     paperEligible,
		Mode:              c.mode,
		EmbeddingProvider: embedProvider,
		EmbeddingModel:    c.embeddingModel,
		EmbeddingDim:      actualDim,
		ReducedDim:        c.reducedDim,
		PCAMethodNote:     methodNote,
		MonteCarloSamples: mcSamples,
		NumArgs:           len(embeddings),
	}, nil
}

// ============================================================
// Monte Carlo Convex Hull Volume Estimation
// ============================================================

// computeMonteCarloRAD estimates RAD via Monte Carlo integration.
//
// Algorithm:
//  1. Center data, compute SVD via Gram matrix trick → intrinsic rank r
//  2. Project N points from R^d to R^r intrinsic subspace
//  3. Find bounding hypercube parameter L = max_j(M_j - m_j) in R^r
//  4. Monte Carlo: sample M points in AABB, test convex hull membership
//  5. Vol(hull) ≈ (hits/M) * Vol(AABB)
//  6. RAD = Vol(hull) / L^r   (normalized in same R^r space)
func computeMonteCarloRAD(embeddings [][]float64, dim int, numSamples int) (score, logScore float64, methodNote string) {
	n := len(embeddings)
	if n < 2 {
		return 0.0, math.Inf(-1), "insufficient_points"
	}

	// Step 1: SVD-based projection to intrinsic subspace
	projected, r, singularValues := svdProjection(embeddings)

	if r == 0 {
		return 0.0, math.Inf(-1), "all_points_identical"
	}

	// Step 2: Find AABB of projected points
	aabbMin, aabbMax := findAABB(projected, r)

	// Compute L = max_j(extent_j) — bounding hypercube edge in R^r
	L := 0.0
	for j := 0; j < r; j++ {
		extent := aabbMax[j] - aabbMin[j]
		if extent > L {
			L = extent
		}
	}
	if L < 1e-15 {
		return 0.0, math.Inf(-1), "all_points_coplanar"
	}

	// Compute log(Vol(AABB)) for hull volume estimation
	logVolAABB := 0.0
	for j := 0; j < r; j++ {
		extent := aabbMax[j] - aabbMin[j]
		if extent > 1e-15 {
			logVolAABB += math.Log(extent)
		}
	}

	// Step 3: Monte Carlo sampling
	seed := computeSeed(embeddings)
	rng := rand.New(rand.NewSource(seed))

	hits := 0
	for i := 0; i < numSamples; i++ {
		sample := randomPointInAABB(aabbMin, aabbMax, r, rng)
		if isInsideConvexHull(sample, projected, r) {
			hits++
		}
	}

	// Step 4: Compute RAD = Vol(hull) / L^r  (normalized in R^r)
	logVolMax := float64(r) * math.Log(L) // ln(L^r)

	if hits == 0 {
		return 0.0, math.Inf(-1), "monte_carlo_zero_hits"
	}

	// Vol(hull) = (hits/numSamples) * Vol(AABB)
	logVolHull := math.Log(float64(hits)) - math.Log(float64(numSamples)) + logVolAABB

	// RAD = Vol(hull) / L^r
	logScore = logVolHull - logVolMax
	score = math.Exp(logScore)

	// Clamp to [0, 1]
	if score < 0 {
		score = 0
	}
	if score > 1 {
		score = 1
	}

	methodNote = fmt.Sprintf(
		"MC hull in R^%d via SVD R^%d→R^%d (σ=%v), L^%d=%.4f, %d samples %d hits",
		dim, dim, r, fmtSingVals(singularValues, r), r, L, numSamples, hits,
	)

	return score, logScore, methodNote
}

// ============================================================
// Pilot Mode PCA Fallback
// ============================================================

// computePCARAD uses PCA reduction + brute-force convex hull (pilot mode only).
func computePCARAD(embeddings [][]float64, dim int, reducedDim int) (score, logScore float64, methodNote string) {
	if len(embeddings) < reducedDim+1 {
		score = avgPairwiseDistance(embeddings)
		logScore = math.Log(score) - float64(dim)*math.Log(2.0)
		return score, logScore, fmt.Sprintf("avg_pairwise_distance_%d_points_%d_dim", len(embeddings), dim)
	}

	reduced := pcaReduce(embeddings, reducedDim)
	volume := estimateHullVolume(reduced)
	score = math.Min(1.0, math.Max(0.0, volume))
	logScore = math.Log(math.Max(1e-300, score)) - float64(dim)*math.Log(2.0)
	methodNote = fmt.Sprintf("PCA reduction R^%d to R^%d then convex hull (pilot mode approximation; proposal does not specify PCA)", dim, reducedDim)
	return score, logScore, methodNote
}

// ============================================================
// SVD Projection: R^d → R^r (intrinsic dimension)
// ============================================================

// svdProjection projects N points from R^d to their intrinsic subspace R^r
// using SVD via the Gram matrix trick (efficient for N << d).
//
// Algorithm:
//  1. Center data: x_tilde_i = x_i - mu
//  2. Build Gram matrix G = X_tilde * X_tilde^T (N×N, not d×d)
//  3. Eigendecompose G → eigenvalues λ_k, eigenvectors u_k
//  4. Singular values σ_k = sqrt(λ_k)
//  5. Intrinsic rank r = count(σ_k > ε)
//  6. Basis vectors w_k = X_tilde^T * u_k / sqrt(λ_k) (in R^d)
//  7. Project: z_i = X_tilde * W_r → points in R^r
//
// Returns projected points, intrinsic rank r, and singular values.
func svdProjection(points [][]float64) ([][]float64, int, []float64) {
	n := len(points)
	if n < 2 {
		return nil, 0, nil
	}
	d := len(points[0])

	// Step 1: Compute centroid and center
	centroid := make([]float64, d)
	for _, p := range points {
		for j := 0; j < d; j++ {
			centroid[j] += p[j]
		}
	}
	for j := range centroid {
		centroid[j] /= float64(n)
	}

	centered := make([][]float64, n)
	for i, p := range points {
		centered[i] = make([]float64, d)
		for j := 0; j < d; j++ {
			centered[i][j] = p[j] - centroid[j]
		}
	}

	// Step 2: Build N×N Gram matrix G = (1/(n-1)) * X * X^T
	gram := make([][]float64, n)
	for i := range gram {
		gram[i] = make([]float64, n)
	}
	for i := 0; i < n; i++ {
		for j := i; j < n; j++ {
			var dot float64
			for k := 0; k < d; k++ {
				dot += centered[i][k] * centered[j][k]
			}
			gram[i][j] = dot
			gram[j][i] = dot
		}
	}

	// Step 3: Power iteration to find eigenvectors and eigenvalues
	maxComponents := n - 1 // max affine dimension
	type eigenResult struct {
		u         []float64 // eigenvector of Gram matrix (in R^N)
		lambda    float64   // eigenvalue
		sigma     float64   // singular value = sqrt(lambda)
		direction []float64 // corresponding direction in R^d
	}
	eigenResults := make([]eigenResult, 0, maxComponents)

	for comp := 0; comp < maxComponents; comp++ {
		// Initialize eigenvector
		u := make([]float64, n)
		for i := range u {
			u[i] = 1.0 / float64(n)
		}

		// Power iteration
		for iter := 0; iter < 200; iter++ {
			newU := make([]float64, n)
			for i := 0; i < n; i++ {
				for j := 0; j < n; j++ {
					newU[i] += gram[i][j] * u[j]
				}
			}
			var norm float64
			for _, v := range newU {
				norm += v * v
			}
			norm = math.Sqrt(norm)
			if norm < 1e-15 {
				break
			}
			for i := range newU {
				u[i] = newU[i] / norm
			}
		}

		// Compute eigenvalue λ = u^T * G * u
		var lambda float64
		for i := 0; i < n; i++ {
			for j := 0; j < n; j++ {
				lambda += u[i] * gram[i][j] * u[j]
			}
		}

		sigma := math.Sqrt(math.Max(0, lambda))

		// Compute direction in R^d: w = X_tilde^T * u / sqrt(lambda)
		var direction []float64
		if lambda > 1e-30 {
			sqrtLambda := math.Sqrt(lambda)
			direction = make([]float64, d)
			for j := 0; j < d; j++ {
				for i := 0; i < n; i++ {
					direction[j] += centered[i][j] * u[i]
				}
				direction[j] /= sqrtLambda
			}
		}

		eigenResults = append(eigenResults, eigenResult{
			u: u, lambda: lambda, sigma: sigma, direction: direction,
		})

		// Deflate Gram matrix: G = G - λ * u * u^T
		for i := 0; i < n; i++ {
			for j := 0; j < n; j++ {
				gram[i][j] -= lambda * u[i] * u[j]
			}
		}
	}

	// Step 4: Determine intrinsic rank r (singular values > ε)
	const rankEpsilon = 1e-8
	r := 0
	singularValues := make([]float64, len(eigenResults))
	for i, er := range eigenResults {
		singularValues[i] = er.sigma
		if er.sigma > rankEpsilon {
			r++
		}
	}

	if r == 0 {
		return nil, 0, singularValues
	}

	// Step 5: Project all points onto r significant directions
	projected := make([][]float64, n)
	for i := range points {
		projected[i] = make([]float64, r)
		for k := 0; k < r; k++ {
			if eigenResults[k].direction != nil {
				for j := 0; j < d; j++ {
					projected[i][k] += centered[i][j] * eigenResults[k].direction[j]
				}
			}
		}
	}

	return projected, r, singularValues
}

// fmtSingVals formats the top singular values for method notes.
func fmtSingVals(svals []float64, r int) string {
	if len(svals) == 0 {
		return "[]"
	}
	show := r
	if show > 4 {
		show = 4
	}
	parts := make([]string, show)
	for i := 0; i < show; i++ {
		parts[i] = fmt.Sprintf("%.4f", svals[i])
	}
	s := "[" + strings.Join(parts, ",")
	if len(svals) > show {
		s += fmt.Sprintf(",...](r=%d", r)
	} else {
		s += fmt.Sprintf("](r=%d", r)
	}
	return s
}

// ============================================================
// AABB (Axis-Aligned Bounding Box)
// ============================================================

func findAABB(points [][]float64, dim int) (min, max []float64) {
	min = make([]float64, dim)
	max = make([]float64, dim)
	for j := 0; j < dim; j++ {
		min[j] = math.Inf(1)
		max[j] = math.Inf(-1)
	}
	for _, p := range points {
		for j := 0; j < dim; j++ {
			if p[j] < min[j] {
				min[j] = p[j]
			}
			if p[j] > max[j] {
				max[j] = p[j]
			}
		}
	}
	return min, max
}

func randomPointInAABB(min, max []float64, dim int, rng *rand.Rand) []float64 {
	p := make([]float64, dim)
	for j := 0; j < dim; j++ {
		p[j] = min[j] + rng.Float64()*(max[j]-min[j])
	}
	return p
}

// ============================================================
// Convex Hull Membership Test
// ============================================================

// isInsideConvexHull tests whether point p is inside the convex hull
// of the given points. Uses the LP formulation:
//
//	Find λ_i such that Σ λ_i * x_i = p, Σ λ_i = 1, λ_i ≥ 0
//
// For small N (≤ 17), solved by checking if the point can be expressed
// as a non-negative convex combination using an active-set approach.
func isInsideConvexHull(point []float64, hullPoints [][]float64, dim int) bool {
	n := len(hullPoints)
	if n == 0 {
		return false
	}

	// For very small hulls, use direct check
	if n <= dim+1 {
		return isInsideSimplex(point, hullPoints, dim)
	}

	// General case: solve via iterative closest-point projection
	// Find the closest point in the convex hull to 'point'
	// If distance ≈ 0, the point is inside.
	// Use Frank-Wolfe algorithm (conditional gradient) for speed.
	lambda := frankWolfe(point, hullPoints, dim, 50)

	// Check if the convex combination is close to the query point
	diff := make([]float64, dim)
	for j := 0; j < dim; j++ {
		var val float64
		for i := 0; i < n; i++ {
			val += lambda[i] * hullPoints[i][j]
		}
		diff[j] = point[j] - val
	}
	distSq := 0.0
	for _, d := range diff {
		distSq += d * d
	}

	// Tolerance: point is inside if distance < threshold
	// Scale threshold by the AABB size for numerical stability
	return distSq < 1e-10
}

// isInsideSimplex checks if a point is inside a simplex (N ≤ dim+1).
// Uses barycentric coordinates via Cramer's rule.
func isInsideSimplex(point []float64, vertices [][]float64, dim int) bool {
	n := len(vertices)
	if n == 0 {
		return false
	}
	if n == 1 {
		// Single point
		distSq := 0.0
		for j := 0; j < dim; j++ {
			d := point[j] - vertices[0][j]
			distSq += d * d
		}
		return distSq < 1e-10
	}

	// Solve for barycentric coordinates
	// Build system: V * lambda = point - v0, with sum(lambda) <= 1, lambda >= 0
	k := n - 1 // dimension of simplex
	if k == 0 {
		return true
	}

	// Build matrix A where column j = vertices[j+1] - vertices[0]
	A := make([][]float64, dim)
	for j := 0; j < dim; j++ {
		A[j] = make([]float64, k)
		for i := 0; i < k; i++ {
			A[j][i] = vertices[i+1][j] - vertices[0][j]
		}
	}

	// Right-hand side: point - vertices[0]
	b := make([]float64, dim)
	for j := 0; j < dim; j++ {
		b[j] = point[j] - vertices[0][j]
	}

	// Solve A^T A x = A^T b (least squares for overdetermined system)
	// For k ≤ dim, A is dim × k
	ATA := make([][]float64, k)
	for i := 0; i < k; i++ {
		ATA[i] = make([]float64, k)
		for j := 0; j < k; j++ {
			var sum float64
			for r := 0; r < dim; r++ {
				sum += A[r][i] * A[r][j]
			}
			ATA[i][j] = sum
		}
	}

	ATb := make([]float64, k)
	for i := 0; i < k; i++ {
		var sum float64
		for r := 0; r < dim; r++ {
			sum += A[r][i] * b[r]
		}
		ATb[i] = sum
	}

	// Solve k×k system via Gaussian elimination
	lambda := solveLinearSystem(ATA, ATb, k)
	if lambda == nil {
		return false
	}

	// Check: all lambda >= -tolerance and sum <= 1 + tolerance
	tol := 1e-6
	sumLambda := 0.0
	for _, l := range lambda {
		if l < -tol {
			return false
		}
		sumLambda += l
	}
	return sumLambda <= 1.0+tol
}

// frankWolfe solves the convex hull projection problem:
// min ||X*λ - p||^2 s.t. λ >= 0, sum(λ) = 1
// Returns the optimal λ.
func frankWolfe(point []float64, hullPoints [][]float64, dim int, maxIter int) []float64 {
	n := len(hullPoints)

	// Initialize at centroid
	lambda := make([]float64, n)
	for i := range lambda {
		lambda[i] = 1.0 / float64(n)
	}

	for iter := 0; iter < maxIter; iter++ {
		// Compute gradient: g_i = -2 * (point - X*lambda)^T * x_i
		residual := make([]float64, dim)
		for j := 0; j < dim; j++ {
			var val float64
			for i := 0; i < n; i++ {
				val += lambda[i] * hullPoints[i][j]
			}
			residual[j] = point[j] - val
		}

		// Find vertex with most negative gradient (most aligned with residual)
		bestIdx := 0
		bestGrad := math.Inf(1)
		for i := 0; i < n; i++ {
			grad := 0.0
			for j := 0; j < dim; j++ {
				grad -= residual[j] * hullPoints[i][j]
			}
			if grad < bestGrad {
				bestGrad = grad
				bestIdx = i
			}
		}

		// Line search: find optimal step size gamma
		// f(gamma) = || (1-gamma)*X*lambda + gamma*x_s - p ||^2
		// d = X*lambda_old - x_s
		d := make([]float64, dim)
		for j := 0; j < dim; j++ {
			d[j] = 0.0
			for i := 0; i < n; i++ {
				d[j] += lambda[i] * hullPoints[i][j]
			}
			d[j] -= hullPoints[bestIdx][j]
		}

		// Optimal gamma = -d^T * residual / ||d||^2
		dDotR := 0.0
		dDotD := 0.0
		for j := 0; j < dim; j++ {
			dDotR += d[j] * residual[j]
			dDotD += d[j] * d[j]
		}

		gamma := 0.0
		if dDotD > 1e-20 {
			gamma = -dDotR / dDotD
		}
		// Clamp to [0, 1]
		if gamma < 0 {
			gamma = 0
		}
		if gamma > 1 {
			gamma = 1
		}

		// Update lambda
		for i := 0; i < n; i++ {
			lambda[i] = (1-gamma)*lambda[i]
		}
		lambda[bestIdx] += gamma

		// Convergence check
		if gamma < 1e-12 {
			break
		}
	}

	return lambda
}

// solveLinearSystem solves Ax = b using Gaussian elimination with partial pivoting.
func solveLinearSystem(A [][]float64, b []float64, n int) []float64 {
	// Copy to avoid mutation
	mat := make([][]float64, n)
	for i := 0; i < n; i++ {
		mat[i] = make([]float64, n+1)
		copy(mat[i][:n], A[i])
		mat[i][n] = b[i]
	}

	for i := 0; i < n; i++ {
		// Partial pivoting
		maxRow := i
		for k := i + 1; k < n; k++ {
			if math.Abs(mat[k][i]) > math.Abs(mat[maxRow][i]) {
				maxRow = k
			}
		}
		mat[i], mat[maxRow] = mat[maxRow], mat[i]

		if math.Abs(mat[i][i]) < 1e-15 {
			return nil
		}

		for k := i + 1; k < n; k++ {
			factor := mat[k][i] / mat[i][i]
			for j := i; j <= n; j++ {
				mat[k][j] -= factor * mat[i][j]
			}
		}
	}

	// Back substitution
	x := make([]float64, n)
	for i := n - 1; i >= 0; i-- {
		x[i] = mat[i][n]
		for j := i + 1; j < n; j++ {
			x[i] -= mat[i][j] * x[j]
		}
		x[i] /= mat[i][i]
	}

	return x
}

// ============================================================
// Embedding Extraction — Reasoning Traces
// ============================================================

// extractReasoningEmbeddings pulls reasoning trace embedding vectors from arguments.
// Uses arg.ReasoningEmbedding (not arg.Embedding) per proposal definition.
// Auto-detects the actual embedding dimension from the first valid embedding found.
func extractReasoningEmbeddings(args []*domain.Argument, logger *slog.Logger) ([][]float64, int) {
	// First pass: detect dimension
	detectedDim := 0
	for _, arg := range args {
		if len(arg.ReasoningEmbedding) > 0 {
			detectedDim = len(arg.ReasoningEmbedding)
			break
		}
	}

	if detectedDim == 0 {
		logger.Warn("RAD: no reasoning embeddings found in any argument")
		return nil, 0
	}

	// Second pass: collect matching embeddings
	var result [][]float64
	skipped := 0
	for _, arg := range args {
		if len(arg.ReasoningEmbedding) == 0 {
			skipped++
			continue
		}
		if len(arg.ReasoningEmbedding) != detectedDim {
			skipped++
			continue
		}
		result = append(result, arg.ReasoningEmbedding)
	}

	if skipped > 0 && logger != nil {
		logger.Warn("RAD: skipped arguments with missing/mismatched reasoning embeddings",
			"skipped", skipped,
			"detected_dim", detectedDim,
			"valid", len(result),
		)
	}
	return result, detectedDim
}

// ============================================================
// Seed computation for deterministic MC
// ============================================================

func computeSeed(embeddings [][]float64) int64 {
	// Deterministic seed from embedding data
	var h float64
	for i, e := range embeddings {
		for j, v := range e {
			h += v * float64(i+1) * float64(j+1) * 0.001
		}
	}
	// Convert to int64 seed
	seed := int64(math.Abs(h) * 1e6)
	if seed == 0 {
		seed = 42
	}
	return seed
}

// ============================================================
// Helper functions
// ============================================================

func dotProduct(a, b []float64) float64 {
	var sum float64
	for i := range a {
		sum += a[i] * b[i]
	}
	return sum
}

func vecNorm(v []float64) float64 {
	var sum float64
	for _, x := range v {
		sum += x * x
	}
	return math.Sqrt(sum)
}

// ============================================================
// PCA Reduction (pilot mode fallback)
// ============================================================

// pcaReduce performs PCA dimensionality reduction.
// When n < d (fewer samples than dimensions), uses the kernel trick:
// computes eigenvectors of the n×n Gram matrix X·X^T.
func pcaReduce(data [][]float64, targetDim int) [][]float64 {
	if len(data) == 0 {
		return data
	}

	n := len(data)
	d := len(data[0])

	if targetDim > d {
		targetDim = d
	}
	if targetDim > n {
		targetDim = n
	}

	// Step 1: Compute mean
	mean := make([]float64, d)
	for _, vec := range data {
		for j := 0; j < d; j++ {
			mean[j] += vec[j]
		}
	}
	for j := range mean {
		mean[j] /= float64(n)
	}

	// Step 2: Center
	centered := make([][]float64, n)
	for i, vec := range data {
		centered[i] = make([]float64, d)
		for j := 0; j < d; j++ {
			centered[i][j] = vec[j] - mean[j]
		}
	}

	// Step 3: Strategy based on n vs d
	var eigenvectors [][]float64

	if n < d {
		// Kernel trick: n×n Gram matrix
		gram := make([][]float64, n)
		for i := range gram {
			gram[i] = make([]float64, n)
		}
		for i := 0; i < n; i++ {
			for j := i; j < n; j++ {
				var dot float64
				for k := 0; k < d; k++ {
					dot += centered[i][k] * centered[j][k]
				}
				gram[i][j] = dot / float64(n-1)
				gram[j][i] = gram[i][j]
			}
		}

		type eigenResult struct {
			u      []float64
			lambda float64
		}
		eigenResults := make([]eigenResult, targetDim)

		for comp := 0; comp < targetDim; comp++ {
			u := make([]float64, n)
			for i := range u {
				u[i] = 1.0 / float64(n)
			}

			for iter := 0; iter < 100; iter++ {
				newU := make([]float64, n)
				for i := 0; i < n; i++ {
					for j := 0; j < n; j++ {
						newU[i] += gram[i][j] * u[j]
					}
				}
				var norm float64
				for _, v := range newU {
					norm += v * v
				}
				norm = math.Sqrt(norm)
				if norm < 1e-15 {
					break
				}
				for i := range newU {
					u[i] = newU[i] / norm
				}
			}

			var lambda float64
			for i := 0; i < n; i++ {
				for j := 0; j < n; j++ {
					lambda += u[i] * gram[i][j] * u[j]
				}
			}
			eigenResults[comp] = eigenResult{u: u, lambda: lambda}

			for i := 0; i < n; i++ {
				for j := 0; j < n; j++ {
					gram[i][j] -= lambda * u[i] * u[j]
				}
			}
		}

		eigenvectors = make([][]float64, targetDim)
		for comp := 0; comp < targetDim; comp++ {
			er := eigenResults[comp]
			v := make([]float64, d)
			if er.lambda > 1e-15 {
				sqrtLambda := math.Sqrt(er.lambda)
				for j := 0; j < d; j++ {
					for i := 0; i < n; i++ {
						v[j] += centered[i][j] * er.u[i]
					}
					v[j] /= sqrtLambda
				}
			}
			eigenvectors[comp] = v
		}
	} else {
		// Standard d×d covariance
		cov := make([][]float64, d)
		for i := range cov {
			cov[i] = make([]float64, d)
		}
		for i := 0; i < d; i++ {
			for j := i; j < d; j++ {
				var sum float64
				for k := 0; k < n; k++ {
					sum += centered[k][i] * centered[k][j]
				}
				cov[i][j] = sum / float64(n-1)
				cov[j][i] = cov[i][j]
			}
		}

		eigenvectors = make([][]float64, targetDim)
		for comp := 0; comp < targetDim; comp++ {
			vec := make([]float64, d)
			for i := range vec {
				vec[i] = 1.0 / float64(d)
			}

			for iter := 0; iter < 100; iter++ {
				newVec := make([]float64, d)
				for i := 0; i < d; i++ {
					for j := 0; j < d; j++ {
						newVec[i] += cov[i][j] * vec[j]
					}
				}
				var norm float64
				for _, v := range newVec {
					norm += v * v
				}
				norm = math.Sqrt(norm)
				if norm < 1e-15 {
					break
				}
				for i := range newVec {
					vec[i] = newVec[i] / norm
				}
			}
			eigenvectors[comp] = vec

			var eigenvalue float64
			for i := 0; i < d; i++ {
				for j := 0; j < d; j++ {
					eigenvalue += vec[i] * cov[i][j] * vec[j]
				}
			}
			for i := 0; i < d; i++ {
				for j := 0; j < d; j++ {
					cov[i][j] -= eigenvalue * vec[i] * vec[j]
				}
			}
		}
	}

	// Project
	result := make([][]float64, n)
	for i := 0; i < n; i++ {
		result[i] = make([]float64, targetDim)
		for comp := 0; comp < targetDim; comp++ {
			for j := 0; j < d; j++ {
				result[i][comp] += centered[i][j] * eigenvectors[comp][j]
			}
		}
	}

	return result
}

// estimateHullVolume estimates convex hull volume (pilot mode fallback).
func estimateHullVolume(data [][]float64) float64 {
	n := len(data)
	if n < 2 {
		return 0.0
	}
	d := len(data[0])

	if n <= 2*d && n <= 20 {
		return convexHullVolume(data)
	}

	return avgPairwiseDistance(data)
}

// convexHullVolume computes exact volume for small point sets.
func convexHullVolume(data [][]float64) float64 {
	n := len(data)
	if n < 2 {
		return 0.0
	}
	d := len(data[0])

	if n <= d {
		return simplexVolumeRad(data)
	}

	facets := findHullFacets(data, n, d)
	if len(facets) == 0 {
		return simplexVolumeRad(data)
	}

	centroid := make([]float64, d)
	for _, p := range data {
		for j := 0; j < d; j++ {
			centroid[j] += p[j]
		}
	}
	for j := range centroid {
		centroid[j] /= float64(n)
	}

	var totalVolume float64
	for _, facet := range facets {
		simplex := make([][]float64, 0, d+1)
		simplex = append(simplex, centroid)
		for _, idx := range facet {
			simplex = append(simplex, data[idx])
		}
		totalVolume += simplexVolumeRad(simplex)
	}
	return totalVolume
}

func findHullFacets(data [][]float64, n, d int) [][]int {
	subsets := combinations(n, d)
	var facets [][]int
	for _, sub := range subsets {
		if isHullFacet(data, sub, n) {
			facets = append(facets, sub)
		}
	}
	return facets
}

func isHullFacet(data [][]float64, subset []int, n int) bool {
	subsetSet := make(map[int]bool, len(subset))
	for _, idx := range subset {
		subsetSet[idx] = true
	}
	var sign float64
	for i := 0; i < n; i++ {
		if subsetSet[i] {
			continue
		}
		sv := signedDet(data, subset, i)
		if sv == 0 {
			continue
		}
		if sign == 0 {
			sign = sv
		} else if (sign > 0) != (sv > 0) {
			return false
		}
	}
	return sign != 0
}

func signedDet(data [][]float64, subset []int, pointIdx int) float64 {
	d := len(subset)
	ref := data[subset[0]]
	mat := make([][]float64, d)
	for i := 0; i < d-1; i++ {
		mat[i] = make([]float64, d)
		for j := 0; j < d; j++ {
			mat[i][j] = data[subset[i+1]][j] - ref[j]
		}
	}
	mat[d-1] = make([]float64, d)
	for j := 0; j < d; j++ {
		mat[d-1][j] = data[pointIdx][j] - ref[j]
	}
	return detRad(mat)
}

func simplexVolumeRad(points [][]float64) float64 {
	k := len(points) - 1
	if k < 1 {
		return 0.0
	}
	dim := len(points[0])
	gram := make([][]float64, k)
	for i := 0; i < k; i++ {
		gram[i] = make([]float64, k)
		for j := 0; j < k; j++ {
			for dd := 0; dd < dim; dd++ {
				gram[i][j] += (points[i+1][dd] - points[0][dd]) * (points[j+1][dd] - points[0][dd])
			}
		}
	}
	d := detRad(gram)
	if d < 0 {
		d = 0
	}
	fact := 1.0
	for i := 2; i <= k; i++ {
		fact *= float64(i)
	}
	return math.Sqrt(d) / fact
}

func detRad(mat [][]float64) float64 {
	n := len(mat)
	m := make([][]float64, n)
	for i := range mat {
		m[i] = make([]float64, n)
		copy(m[i], mat[i])
	}
	var d float64 = 1.0
	for i := 0; i < n; i++ {
		maxRow := i
		for k := i + 1; k < n; k++ {
			if math.Abs(m[k][i]) > math.Abs(m[maxRow][i]) {
				maxRow = k
			}
		}
		if maxRow != i {
			m[i], m[maxRow] = m[maxRow], m[i]
			d *= -1
		}
		if math.Abs(m[i][i]) < 1e-12 {
			return 0
		}
		d *= m[i][i]
		for k := i + 1; k < n; k++ {
			factor := m[k][i] / m[i][i]
			for j := i + 1; j < n; j++ {
				m[k][j] -= factor * m[i][j]
			}
		}
	}
	return d
}

func combinations(n, k int) [][]int {
	var result [][]int
	combo := make([]int, k)
	var gen func(start, idx int)
	gen = func(start, idx int) {
		if idx == k {
			c := make([]int, k)
			copy(c, combo)
			result = append(result, c)
			return
		}
		for i := start; i <= n-k+idx; i++ {
			combo[idx] = i
			gen(i+1, idx+1)
		}
	}
	gen(0, 0)
	return result
}

func avgPairwiseDistance(embeddings [][]float64) float64 {
	if len(embeddings) < 2 {
		return 0.0
	}
	var totalDist float64
	var count int
	for i := 0; i < len(embeddings); i++ {
		for j := i + 1; j < len(embeddings); j++ {
			totalDist += cosineDistanceRad(embeddings[i], embeddings[j])
			count++
		}
	}
	if count == 0 {
		return 0.0
	}
	return totalDist / float64(count)
}

func cosineDistanceRad(a, b []float64) float64 {
	if len(a) == 0 || len(b) == 0 || len(a) != len(b) {
		return 1.0
	}
	var dot, normA, normB float64
	for i := range a {
		dot += a[i] * b[i]
		normA += a[i] * a[i]
		normB += b[i] * b[i]
	}
	if normA == 0 || normB == 0 {
		return 1.0
	}
	return 1.0 - dot/(math.Sqrt(normA)*math.Sqrt(normB))
}

