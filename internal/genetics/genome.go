package genetics

import (
	"fmt"
	"math"
	"math/rand/v2"
)

const (
	// Initial starter genome trait defaults.
	defaultLearningRate = 0.01
	defaultForgetRate   = 0.001
	defaultHerbivory    = 0.78
	defaultCarrion      = 0.12
	defaultCarnivory    = 0.10

	initVisionAngleMin = math.Pi * 0.55
	initVisionAngleMax = math.Pi * 1.45
	initBodySizeMin    = 0.90
	initBodySizeMax    = 1.12
	initBiasRange      = 0.35

	// Starter brain wiring probabilities and weight bounds.
	initInputToHiddenProb  = 0.35
	initRecurrentSelfProb  = 0.35
	initHiddenToOutputProb = 0.70
	initInputToOutputProb  = 0.28
	initWeightRange        = 1.0
	initRecurrentRange     = 0.5

	// Diet normalization and validation tolerances.
	minValidDietSum   = 1e-9
	dietUnitTolerance = 1e-12
	dietValidateTol   = 1e-4

	// Combined genome distance weights (diet L1 has weight 1.0).
	bodySizeDistanceWeight  = 0.5
	visionFOVDistanceWeight = 0.6

	// Sexual crossover parameters.
	crossoverBlendMin      = 0.25
	crossoverBlendSpan     = 0.50
	crossoverKeepEdgeProbA = 0.70
	crossoverKeepEdgeProbB = 0.50

	// Synapse weight and neuron bias mutation parameters.
	weightMutateRateScale = 4.0
	weightResetChance     = 0.10
	weightResetRange      = 2.0
	weightMutateStdDev    = 0.30
	minWeight             = -4.0
	maxWeight             = 4.0

	biasMutateRateScale = 3.0
	biasResetChance     = 0.10
	biasResetRange      = 1.5
	biasMutateStdDev    = 0.20
	minBias             = -2.5
	maxBias             = 2.5

	// Life, morphology, and plasticity trait mutation bounds and step sizes.
	metabolismStdDev = 0.02
	minMetabolism    = 0.15
	maxMetabolism    = 0.80

	reproThresholdStdDev = 5.0
	minReproThreshold    = 90.0
	maxReproThreshold    = 260.0

	mutationRateScale  = 0.5
	mutationRateStdDev = 0.005
	minMutationRate    = 0.002
	maxMutationRate    = 0.20

	learningRateStdDev = 0.005
	minLearningRate    = 0.0
	maxLearningRate    = 0.10

	forgetRateStdDev = 0.001
	minForgetRate    = 0.0
	maxForgetRate    = 0.05

	visionAngleRateScale = 2.0
	visionAngleStdDev    = 0.28
	minVisionAngle       = 0.35
	maxVisionAngle       = 2.0 * math.Pi

	bodySizeRateScale = 1.5
	bodySizeStdDev    = 0.06
	minBodySize       = 0.75
	maxBodySize       = 1.45

	scentProfileRateScale = 2.0
	scentProfileStdDev    = 0.08
	initScentProfileMin   = 0.15
	initScentProfileMax   = 0.85

	// Diet simplex mutation parameters.
	dietMutateRateScale = 8.0
	dietLargeJumpChance = 0.15
	dietSmallStepStdDev = 0.10
	dietLargeStepStdDev = 0.24

	// Structural brain mutation parameters (symmetric add/prune stops passive Input->Output edge bloat).
	addConnectionRateScale    = 1.0
	removeConnectionRateScale = 1.0
	minConnectionsToPrune     = 2
	addHiddenRateScale        = 1.0
	removeHiddenRateScale     = 0.35
	addConnectionMaxAttempts  = 16
	newConnectionWeightRange  = 1.5
	newHiddenBiasRange        = 0.25
	newHiddenWeightRange      = 0.35
	matureNeuronDegreeLimit   = 3
	matureNeuronPruneChance   = 0.25
)

// GeneConnection defines a directed weighted synapse between two neuron indices.
type GeneConnection struct {
	From   int     `json:"from"`
	To     int     `json:"to"`
	Weight float64 `json:"weight"`
}

// Genome is the heritable blueprint of an organism's brain topology and life traits.
// Neuron index layout:
//   - [0 .. numInputs-1]                      : input neurons
//   - [numInputs .. numInputs+numOutputs-1]   : output neurons
//   - [numInputs+numOutputs .. NeuronCount-1] : hidden neurons
type Genome struct {
	ID                    uint64           `json:"id"`
	NeuronCount           int              `json:"neuron_count"`
	Biases                []float64        `json:"biases,omitempty"`
	Connections           []GeneConnection `json:"connections"`
	LearningRate          float64          `json:"learning_rate"`
	ForgetRate            float64          `json:"forget_rate"`
	Metabolism            float64          `json:"metabolism"`
	MutationRate          float64          `json:"mutation_rate"`
	ReproductionThreshold float64          `json:"reproduction_threshold"`
	VisionAngle           float64          `json:"vision_angle"`  // Full cone of vision in radians [0.35, 2*pi]
	BodySize              float64          `json:"body_size"`     // Relative adult body size [0.75, 1.45]
	ScentProfile          float64          `json:"scent_profile"` // Cuticular odor ratio in [0, 1] across Chem D (1-p) and Chem E (p)
	Herbivory             float64          `json:"herbivory"`     // Plant digestion affinity (H+C+P = 1)
	Carrion               float64          `json:"carrion"`      // Corpse digestion & night scent affinity (H+C+P = 1)
	Carnivory             float64          `json:"carnivory"`    // Live predation & bite affinity (H+C+P = 1)
}

// NewInitial creates a starter genome with random weights, biases, and sparse initial connectivity.
func NewInitial(
	id uint64,
	numInputs, numOutputs, neuronCount int,
	allowRecurrent bool,
	mutationRate, metabolism, reproThreshold float64,
	rng *rand.Rand,
) Genome {
	minNeurons := numInputs + numOutputs
	if neuronCount < minNeurons {
		neuronCount = minNeurons
	}

	biases := make([]float64, neuronCount)
	for i := numInputs; i < neuronCount; i++ {
		biases[i] = randRange(rng, -initBiasRange, initBiasRange)
	}

	g := Genome{
		ID:                    id,
		NeuronCount:           neuronCount,
		Biases:                biases,
		Connections:           make([]GeneConnection, 0, numInputs*2+numOutputs*2),
		LearningRate:          defaultLearningRate,
		ForgetRate:            defaultForgetRate,
		Metabolism:            metabolism,
		MutationRate:          mutationRate,
		ReproductionThreshold: reproThreshold,
		VisionAngle:           randRange(rng, initVisionAngleMin, initVisionAngleMax),
		BodySize:              randRange(rng, initBodySizeMin, initBodySizeMax),
		ScentProfile:          randRange(rng, initScentProfileMin, initScentProfileMax),
		Herbivory:             defaultHerbivory,
		Carrion:               defaultCarrion,
		Carnivory:             defaultCarnivory,
	}
	g.NormalizeDiet()

	outStart := numInputs
	hiddenStart := numInputs + numOutputs

	// Wire inputs -> hidden and hidden -> outputs.
	for h := hiddenStart; h < neuronCount; h++ {
		connected := false
		for in := 0; in < numInputs; in++ {
			if rng.Float64() < initInputToHiddenProb {
				g.Connections = append(g.Connections, GeneConnection{
					From:   in,
					To:     h,
					Weight: randRange(rng, -initWeightRange, initWeightRange),
				})
				connected = true
			}
		}
		if !connected && numInputs > 0 {
			g.Connections = append(g.Connections, GeneConnection{
				From:   rng.IntN(numInputs),
				To:     h,
				Weight: randRange(rng, -initWeightRange, initWeightRange),
			})
		}
		if allowRecurrent && rng.Float64() < initRecurrentSelfProb {
			g.Connections = append(g.Connections, GeneConnection{
				From:   h,
				To:     h,
				Weight: randRange(rng, -initRecurrentRange, initRecurrentRange),
			})
		}
		for out := outStart; out < hiddenStart; out++ {
			if rng.Float64() < initHiddenToOutputProb {
				g.Connections = append(g.Connections, GeneConnection{
					From:   h,
					To:     out,
					Weight: randRange(rng, -initWeightRange, initWeightRange),
				})
			}
		}
	}

	// Ensure every motor output has direct sensory drive so starter populations move and forage.
	for out := outStart; out < hiddenStart; out++ {
		connected := false
		for in := 0; in < numInputs; in++ {
			if rng.Float64() < initInputToOutputProb {
				g.Connections = append(g.Connections, GeneConnection{
					From:   in,
					To:     out,
					Weight: randRange(rng, -initWeightRange, initWeightRange),
				})
				connected = true
			}
		}
		if !connected && numInputs > 0 {
			g.Connections = append(g.Connections, GeneConnection{
				From:   rng.IntN(numInputs),
				To:     out,
				Weight: randRange(rng, -initWeightRange, initWeightRange),
			})
		}
	}

	return g
}

// NormalizeDiet ensures Herbivory, Carrion, and Carnivory are non-negative, finite, and sum to 1.
func (g *Genome) NormalizeDiet() {
	if isInvalidNonNeg(g.Herbivory) {
		g.Herbivory = 0
	}
	if isInvalidNonNeg(g.Carrion) {
		g.Carrion = 0
	}
	if isInvalidNonNeg(g.Carnivory) {
		g.Carnivory = 0
	}
	sum := g.Herbivory + g.Carrion + g.Carnivory
	if sum <= minValidDietSum {
		g.Herbivory = defaultHerbivory
		g.Carrion = defaultCarrion
		g.Carnivory = defaultCarnivory
		return
	}
	if math.Abs(sum-1.0) <= dietUnitTolerance {
		return
	}
	inv := 1.0 / sum
	g.Herbivory *= inv
	g.Carrion *= inv
	g.Carnivory *= inv
}

func isInvalidNonNeg(v float64) bool {
	return math.IsNaN(v) || math.IsInf(v, 0) || v < 0
}

// DietDistance returns the L1 distance in [0, 2] between two genomes' diet simplex vectors.
func (g Genome) DietDistance(other Genome) float64 {
	return math.Abs(g.Herbivory-other.Herbivory) +
		math.Abs(g.Carrion-other.Carrion) +
		math.Abs(g.Carnivory-other.Carnivory)
}

// GenomeDistance returns a combined ecological and morphological divergence score
// weighting diet, body size, and vision optics.
func (g Genome) GenomeDistance(other Genome) float64 {
	dietDist := g.DietDistance(other)
	sizeDist := math.Abs(g.BodySize - other.BodySize)
	fovDist := math.Abs(g.VisionAngle-other.VisionAngle) / maxVisionAngle
	return dietDist + sizeDist*bodySizeDistanceWeight + fovDist*visionFOVDistanceWeight
}

// Clone returns an independent deep copy of the genome with a new ID.
func (g Genome) Clone(newID uint64) Genome {
	conns := make([]GeneConnection, len(g.Connections))
	copy(conns, g.Connections)
	var biases []float64
	if len(g.Biases) > 0 {
		biases = make([]float64, len(g.Biases))
		copy(biases, g.Biases)
	}
	g.ID = newID
	g.Biases = biases
	g.Connections = conns
	return g
}

type edgePair struct {
	from int
	to   int
}

// Crossover deterministically recombines two parent genomes into a valid child genome.
func Crossover(a, b Genome, newID uint64, numInputs, numOutputs int, allowRecurrent bool, rng *rand.Rand) Genome {
	neuronCount := a.NeuronCount
	if rng.IntN(2) == 1 {
		neuronCount = b.NeuronCount
	}
	minNeurons := numInputs + numOutputs
	if neuronCount < minNeurons {
		neuronCount = minNeurons
	}

	pick := func(va, vb float64) float64 {
		if rng.IntN(2) == 0 {
			return va
		}
		return vb
	}
	blend := crossoverBlendMin + rng.Float64()*crossoverBlendSpan

	biases := make([]float64, neuronCount)
	for i := numInputs; i < neuronCount; i++ {
		hasA := i < len(a.Biases)
		hasB := i < len(b.Biases)
		switch {
		case hasA && hasB:
			biases[i] = pick(a.Biases[i], b.Biases[i])
		case hasA:
			biases[i] = a.Biases[i]
		case hasB:
			biases[i] = b.Biases[i]
		}
	}

	child := Genome{
		ID:                    newID,
		NeuronCount:           neuronCount,
		Biases:                biases,
		Connections:           make([]GeneConnection, 0, max(len(a.Connections), len(b.Connections))),
		LearningRate:          pick(a.LearningRate, b.LearningRate),
		ForgetRate:            pick(a.ForgetRate, b.ForgetRate),
		Metabolism:            pick(a.Metabolism, b.Metabolism),
		MutationRate:          pick(a.MutationRate, b.MutationRate),
		ReproductionThreshold: pick(a.ReproductionThreshold, b.ReproductionThreshold),
		VisionAngle:           pick(a.VisionAngle, b.VisionAngle),
		BodySize:              pick(a.BodySize, b.BodySize),
		ScentProfile:          clamp(a.ScentProfile*blend+b.ScentProfile*(1.0-blend), 0, 1),
		Herbivory:             a.Herbivory*blend + b.Herbivory*(1.0-blend),
		Carrion:               a.Carrion*blend + b.Carrion*(1.0-blend),
		Carnivory:             a.Carnivory*blend + b.Carnivory*(1.0-blend),
	}
	child.NormalizeDiet()

	// Map parent B's connections for deterministic lookup (never iterated directly).
	bMap := make(map[edgePair]float64, len(b.Connections))
	for _, c := range b.Connections {
		bMap[edgePair{c.From, c.To}] = c.Weight
	}

	seen := make(map[edgePair]struct{}, len(a.Connections)+len(b.Connections))
	validEdge := func(from, to int) bool {
		if from < 0 || from >= neuronCount || to < numInputs || to >= neuronCount {
			return false
		}
		if !allowRecurrent && !isFeedForward(from, to, numInputs, numOutputs) {
			return false
		}
		return true
	}

	for _, c := range a.Connections {
		if !validEdge(c.From, c.To) {
			continue
		}
		ep := edgePair{c.From, c.To}
		if _, dup := seen[ep]; dup {
			continue
		}
		if bw, ok := bMap[ep]; ok {
			w := c.Weight
			if rng.IntN(2) == 1 {
				w = bw
			}
			child.Connections = append(child.Connections, GeneConnection{From: c.From, To: c.To, Weight: w})
			seen[ep] = struct{}{}
		} else if rng.Float64() < crossoverKeepEdgeProbA {
			child.Connections = append(child.Connections, c)
			seen[ep] = struct{}{}
		}
	}

	for _, c := range b.Connections {
		if !validEdge(c.From, c.To) {
			continue
		}
		ep := edgePair{c.From, c.To}
		if _, dup := seen[ep]; dup {
			continue
		}
		if rng.Float64() < crossoverKeepEdgeProbB {
			child.Connections = append(child.Connections, c)
			seen[ep] = struct{}{}
		}
	}

	// Ensure child inherits at least one valid connection if stochastic thinning emptied it.
	if len(child.Connections) == 0 {
		for _, c := range a.Connections {
			if validEdge(c.From, c.To) {
				child.Connections = append(child.Connections, c)
			}
		}
	}

	return child
}

// Validate checks that all neuron counts, biases, connections, and diet weights are valid.
func (g Genome) Validate(numInputs, numOutputs int, allowRecurrent bool) error {
	minNeurons := numInputs + numOutputs
	if g.NeuronCount < minNeurons {
		return fmt.Errorf("neuron count %d is less than inputs+outputs (%d)", g.NeuronCount, minNeurons)
	}
	if len(g.Biases) > 0 && len(g.Biases) != g.NeuronCount {
		return fmt.Errorf("biases length %d does not match neuron count %d", len(g.Biases), g.NeuronCount)
	}
	for i, c := range g.Connections {
		if c.From < 0 || c.From >= g.NeuronCount {
			return fmt.Errorf("connection %d has out-of-range From %d (neurons=%d)", i, c.From, g.NeuronCount)
		}
		if c.To < numInputs || c.To >= g.NeuronCount {
			return fmt.Errorf("connection %d has invalid To %d (must be in [%d, %d))", i, c.To, numInputs, g.NeuronCount)
		}
		if !allowRecurrent && !isFeedForward(c.From, c.To, numInputs, numOutputs) {
			return fmt.Errorf("connection %d (%d -> %d) is recurrent while recurrence is disabled", i, c.From, c.To)
		}
	}
	if isInvalidNonNeg(g.Herbivory) || isInvalidNonNeg(g.Carrion) || isInvalidNonNeg(g.Carnivory) {
		return fmt.Errorf("invalid diet values (H=%v C=%v P=%v)", g.Herbivory, g.Carrion, g.Carnivory)
	}
	dietSum := g.Herbivory + g.Carrion + g.Carnivory
	if math.Abs(dietSum-1.0) > dietValidateTol {
		return fmt.Errorf("diet simplex sum %v != 1.0 (H=%v C=%v P=%v)", dietSum, g.Herbivory, g.Carrion, g.Carnivory)
	}
	return nil
}

// Mutate applies stochastic weight, bias, trait, diet, and structural mutations in place.
func (g *Genome) Mutate(rng *rand.Rand, numInputs, numOutputs, maxNeurons int, allowRecurrent bool) {
	rate := g.MutationRate
	if rate <= 0 {
		return
	}
	minNeurons := numInputs + numOutputs
	if maxNeurons < minNeurons {
		maxNeurons = minNeurons
	}

	g.ensureBiasLength()
	g.mutateWeightsAndBiases(rng, numInputs, rate)
	g.mutateTraits(rng, rate)
	g.mutateDiet(rng, rate)
	g.mutateStructure(rng, numInputs, numOutputs, minNeurons, maxNeurons, allowRecurrent, rate)
}

func (g *Genome) ensureBiasLength() {
	if len(g.Biases) < g.NeuronCount {
		grown := make([]float64, g.NeuronCount)
		copy(grown, g.Biases)
		g.Biases = grown
	} else if len(g.Biases) > g.NeuronCount {
		g.Biases = g.Biases[:g.NeuronCount]
	}
}

func (g *Genome) mutateWeightsAndBiases(rng *rand.Rand, numInputs int, rate float64) {
	for i := range g.Connections {
		if rng.Float64() < rate*weightMutateRateScale {
			if rng.Float64() < weightResetChance {
				g.Connections[i].Weight = randRange(rng, -weightResetRange, weightResetRange)
			} else {
				g.Connections[i].Weight = clamp(g.Connections[i].Weight+rng.NormFloat64()*weightMutateStdDev, minWeight, maxWeight)
			}
		}
	}
	for i := numInputs; i < g.NeuronCount; i++ {
		if rng.Float64() < rate*biasMutateRateScale {
			if rng.Float64() < biasResetChance {
				g.Biases[i] = randRange(rng, -biasResetRange, biasResetRange)
			} else {
				g.Biases[i] = clamp(g.Biases[i]+rng.NormFloat64()*biasMutateStdDev, minBias, maxBias)
			}
		}
	}
}

func (g *Genome) mutateTraits(rng *rand.Rand, rate float64) {
	if rng.Float64() < rate {
		g.Metabolism = clamp(g.Metabolism+rng.NormFloat64()*metabolismStdDev, minMetabolism, maxMetabolism)
	}
	if rng.Float64() < rate {
		g.ReproductionThreshold = clamp(g.ReproductionThreshold+rng.NormFloat64()*reproThresholdStdDev, minReproThreshold, maxReproThreshold)
	}
	if rng.Float64() < rate*mutationRateScale {
		g.MutationRate = clamp(g.MutationRate+rng.NormFloat64()*mutationRateStdDev, minMutationRate, maxMutationRate)
	}
	if rng.Float64() < rate {
		g.LearningRate = clamp(g.LearningRate+rng.NormFloat64()*learningRateStdDev, minLearningRate, maxLearningRate)
	}
	if rng.Float64() < rate {
		g.ForgetRate = clamp(g.ForgetRate+rng.NormFloat64()*forgetRateStdDev, minForgetRate, maxForgetRate)
	}
	if rng.Float64() < rate*visionAngleRateScale {
		g.VisionAngle = clamp(g.VisionAngle+rng.NormFloat64()*visionAngleStdDev, minVisionAngle, maxVisionAngle)
	}
	if rng.Float64() < rate*bodySizeRateScale {
		g.BodySize = clamp(g.BodySize+rng.NormFloat64()*bodySizeStdDev, minBodySize, maxBodySize)
	}
	if rng.Float64() < rate*scentProfileRateScale {
		g.ScentProfile = clamp(g.ScentProfile+rng.NormFloat64()*scentProfileStdDev, 0, 1)
	}
}

// mutateDiet shifts two diet axes in opposite directions so H+C+P stays normalized on the simplex.
func (g *Genome) mutateDiet(rng *rand.Rand, rate float64) {
	if rng.Float64() >= rate*dietMutateRateScale {
		return
	}
	step := rng.NormFloat64() * dietSmallStepStdDev
	if rng.Float64() < dietLargeJumpChance {
		step = rng.NormFloat64() * dietLargeStepStdDev // rare larger regulatory / gut-enzyme jump
	}
	axes := [3]*float64{&g.Herbivory, &g.Carrion, &g.Carnivory}
	from := rng.IntN(len(axes))
	to := (from + 1 + rng.IntN(len(axes)-1)) % len(axes)
	if step < 0 {
		from, to = to, from
		step = -step
	}
	if step > *axes[from] {
		step = *axes[from]
	}
	*axes[from] -= step
	*axes[to] += step
	g.NormalizeDiet()
}

func (g *Genome) mutateStructure(rng *rand.Rand, numInputs, numOutputs, minNeurons, maxNeurons int, allowRecurrent bool, rate float64) {
	if rng.Float64() < rate*addConnectionRateScale {
		g.addRandomConnection(rng, numInputs, numOutputs, allowRecurrent)
	}
	if len(g.Connections) > minConnectionsToPrune && rng.Float64() < rate*removeConnectionRateScale {
		idx := rng.IntN(len(g.Connections))
		g.Connections = append(g.Connections[:idx], g.Connections[idx+1:]...)
	}
	if g.NeuronCount < maxNeurons && len(g.Connections) > 0 && rng.Float64() < rate*addHiddenRateScale {
		g.addHiddenNeuron(rng, numInputs, numOutputs, allowRecurrent)
	}
	if g.NeuronCount > minNeurons && rng.Float64() < rate*removeHiddenRateScale {
		g.removeHiddenNeuron(rng)
	}
}

func (g *Genome) addRandomConnection(rng *rand.Rand, numInputs, numOutputs int, allowRecurrent bool) {
	for attempt := 0; attempt < addConnectionMaxAttempts; attempt++ {
		from := rng.IntN(g.NeuronCount)
		to := numInputs + rng.IntN(g.NeuronCount-numInputs)
		if !allowRecurrent && !isFeedForward(from, to, numInputs, numOutputs) {
			continue
		}
		if g.hasConnection(from, to) {
			continue
		}
		g.Connections = append(g.Connections, GeneConnection{
			From:   from,
			To:     to,
			Weight: randRange(rng, -newConnectionWeightRange, newConnectionWeightRange),
		})
		return
	}
}

func (g *Genome) addHiddenNeuron(rng *rand.Rand, numInputs, numOutputs int, allowRecurrent bool) {
	idx := rng.IntN(len(g.Connections))
	old := g.Connections[idx]

	newNeuron := g.NeuronCount
	if !allowRecurrent && (!isFeedForward(old.From, newNeuron, numInputs, numOutputs) || !isFeedForward(newNeuron, old.To, numInputs, numOutputs)) {
		return
	}

	// Keep the original edge intact as a residual/skip connection so new hidden neurons
	// start harmless instead of disrupting an already working reflex path.
	g.NeuronCount++
	g.Biases = append(g.Biases, randRange(rng, -newHiddenBiasRange, newHiddenBiasRange))
	g.Connections = append(g.Connections,
		GeneConnection{From: old.From, To: newNeuron, Weight: randRange(rng, -newHiddenWeightRange, newHiddenWeightRange)},
		GeneConnection{From: newNeuron, To: old.To, Weight: randRange(rng, -newHiddenWeightRange, newHiddenWeightRange)},
	)
}

func (g *Genome) removeHiddenNeuron(rng *rand.Rand) {
	removed := g.NeuronCount - 1
	degree := 0
	for _, c := range g.Connections {
		if c.From == removed || c.To == removed {
			degree++
		}
	}
	// Protect well-integrated mature neurons unless a rare deletion occurs.
	if degree > matureNeuronDegreeLimit && rng.Float64() >= matureNeuronPruneChance {
		return
	}

	g.NeuronCount--
	if len(g.Biases) > g.NeuronCount {
		g.Biases = g.Biases[:g.NeuronCount]
	}
	kept := g.Connections[:0]
	for _, c := range g.Connections {
		if c.From != removed && c.To != removed {
			kept = append(kept, c)
		}
	}
	g.Connections = kept
}

func (g Genome) hasConnection(from, to int) bool {
	for _, c := range g.Connections {
		if c.From == from && c.To == to {
			return true
		}
	}
	return false
}

// isFeedForward checks strict acyclic layering:
// Input -> Hidden, Input -> Output, Hidden -> Output, or Hidden_i -> Hidden_j with i < j.
func isFeedForward(from, to, numInputs, numOutputs int) bool {
	hiddenStart := numInputs + numOutputs
	fromIsInput := from < numInputs
	fromIsOutput := from >= numInputs && from < hiddenStart
	toIsOutput := to >= numInputs && to < hiddenStart
	toIsHidden := to >= hiddenStart

	if fromIsOutput {
		return false
	}
	if fromIsInput {
		return to >= numInputs
	}
	if toIsOutput {
		return true
	}
	return toIsHidden && from < to
}

func randRange(rng *rand.Rand, lo, hi float64) float64 {
	return lo + rng.Float64()*(hi-lo)
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
