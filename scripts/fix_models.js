const fs = require('fs');
const path = require('path');

const filePath = path.join(__dirname, '..', 'internal', 'domain', 'models.go');
let content = fs.readFileSync(filePath, 'utf-8');

// 1. Replace RADResult struct
const oldRAD = `// RADResult wraps RAD score with provenance metadata.
type RADResult struct {
	Score             float64 \`json:"score"\`
	MetricName        string  \`json:"metric_name"\`        // "RAD_proxy" or "RAD"
	PaperEligible     bool    \`json:"paper_eligible"\`
	Mode              string  \`json:"mode"\`               // "pilot" or "official"
	EmbeddingProvider string  \`json:"embedding_provider"\` // "custom_http" or "openai_compatible"
	EmbeddingModel    string  \`json:"embedding_model"\`
	EmbeddingDim      int     \`json:"embedding_dim"\`
	ReducedDim        int     \`json:"reduced_dim"\`                  // PCA target dimension
	PCAMethodNote     string  \`json:"pca_method_note,omitempty"\`    // documents PCA as implementation approximation
	NumArgs           int     \`json:"num_args_scored"\`
}`;

const newRAD = `// RADResult wraps RAD score with provenance metadata.
//
// Proposal definition: RAD(T) = Vol(ConvexHull({phi(tau_i)})) / Vol_max
// where phi = all-mpnet-base-v2 (d=768) on reasoning traces, Vol_max = 2^d.
//
// Two scores are reported:
//   - Score: Vol(hull)/Vol(AABB) in [0,1] — practical diversity measure
//   - LogScore: ln(Vol_hull) - ln(2^d) — proposal-faithful log-space value
type RADResult struct {
	Score             float64 \`json:"score"\`                       // Vol(hull)/Vol(AABB), practical [0,1]
	LogScore          float64 \`json:"log_score"\`                  // ln(Vol_hull) - ln(2^d), proposal-faithful
	MetricName        string  \`json:"metric_name"\`        // "RAD_proxy" or "RAD"
	PaperEligible     bool    \`json:"paper_eligible"\`
	Mode              string  \`json:"mode"\`               // "pilot" or "official"
	EmbeddingProvider string  \`json:"embedding_provider"\` // "custom_http" or "openai_compatible"
	EmbeddingModel    string  \`json:"embedding_model"\`
	EmbeddingDim      int     \`json:"embedding_dim"\`
	ReducedDim        int     \`json:"reduced_dim"\`                  // PCA target dimension (pilot only)
	PCAMethodNote     string  \`json:"pca_method_note,omitempty"\`    // documents method used
	MonteCarloSamples int     \`json:"monte_carlo_samples,omitempty"\` // MC samples for official mode
	PhaseMeasured     string  \`json:"phase_measured,omitempty"\`     // "PhaseNull" or "PhaseEDWS"
	NumArgs           int     \`json:"num_args_scored"\`
}`;

if (content.includes(oldRAD)) {
  content = content.replace(oldRAD, newRAD);
  console.log('RADResult: SUCCESS');
} else {
  console.log('RADResult: NOT FOUND');
}

// 2. Add RADPhase0Score, RADPhase3Score, RADPreservation to JudgeVerdict
const oldVerdict = `	STIMetricName       string            \`json:"sti_metric_name"\` // "STI_observational_proxy" or "STI"
	SourceArgs          []string            \`json:"source_argument_ids"\``;

const newVerdict = `	STIMetricName       string            \`json:"sti_metric_name"\` // "STI_observational_proxy" or "STI"
	RADPhase0Score      float64           \`json:"rad_phase0_score"\`    // RAD after Phase 0
	RADPhase3Score      float64           \`json:"rad_phase3_score"\`    // RAD after Phase 3
	RADPreservation     float64           \`json:"rad_preservation"\`    // RAD(Phase3)/RAD(Phase0) diversity preservation
	SourceArgs          []string            \`json:"source_argument_ids"\``;

if (content.includes(oldVerdict)) {
  content = content.replace(oldVerdict, newVerdict);
  console.log('JudgeVerdict: SUCCESS');
} else {
  console.log('JudgeVerdict: NOT FOUND');
}

// 3. Add RADPhase0Score, RADPhase3Score, RADPreservation to ExperimentResult
const oldResult = `	STIMetricName    string           \`json:"sti_metric_name"\`
	SycophancyRate   float64        \`json:"sycophancy_rate"\``;

const newResult = `	STIMetricName    string           \`json:"sti_metric_name"\`
	RADPhase0Score   float64        \`json:"rad_phase0_score"\`
	RADPhase3Score   float64        \`json:"rad_phase3_score"\`
	RADPreservation  float64        \`json:"rad_preservation"\`
	SycophancyRate   float64        \`json:"sycophancy_rate"\``;

if (content.includes(oldResult)) {
  content = content.replace(oldResult, newResult);
  console.log('ExperimentResult: SUCCESS');
} else {
  console.log('ExperimentResult: NOT FOUND');
}

fs.writeFileSync(filePath, content, 'utf-8');
console.log('DONE');
