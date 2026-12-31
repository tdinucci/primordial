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

	initVisionAngleMin = 70.0 * math.Pi / 180.0  // 70° per-eye cone
	initVisionAngleMax = 120.0 * math.Pi / 180.0 // 120° per-eye cone
	initEyeAngleMin    = 20.0 * math.Pi / 180.0  // 20° outward (binocular overlap)
	initEyeAngleMax    = 80.0 * math.Pi / 180.0  // 80° outward (lateral, frontal blind spot if > cone/2)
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
	bodySizeDistanceWeight   = 0.5
	visionFOVDistanceWeight  = 0.4
	eyeAngleDistanceWeight   = 0.4
	armorDistanceWeight      = 0.4
	jawPowerDistanceWeight   = 0.35
	insulationDistanceWeight = 0.35
	smellGainDistanceWeight  = 0.30

	// Synapse weight and neuron bias mutation parameters (unbounded; tanh naturally saturates).
	// Per-synapse and per-neuron rates scale inversely with brain size (1/L budget) above a small
	// reference size so deeper recurrent networks are not penalized by mutational meltdown.
	weightMutateRateScale   = 3.0  // Max per-synapse multiplier for tiny brains (<= 16 synapses)
	weightMutateBudgetScale = 48.0 // Expected weight mutations per birth = rate * 48 (~0.96 at rate=0.02)
	weightResetChance       = 0.03
	weightResetRange        = 2.0
	weightMutateStdDev      = 0.30

	biasMutateRateScale   = 2.5  // Max per-neuron multiplier for tiny brains (<= 4 non-input neurons)
	biasMutateBudgetScale = 12.0 // Expected bias mutations per birth = rate * 12 (~0.24 at rate=0.02)
	biasResetChance       = 0.03
	biasResetRange        = 1.5
	biasMutateStdDev      = 0.20

	// Life, morphology, and plasticity trait mutation step sizes.
	// Positive physical quantities evolve multiplicatively (log-normal) with no artificial ceilings.
	minPositiveTrait = 1e-4

	metabolismLogStdDev     = 0.08
	reproThresholdLogStdDev = 0.04

	mutationRateScale   = 0.5
	mutationRateLogStd  = 0.15
	dnaCopyNoiseFloor   = 1e-4
	maxMutationRateProb = 1.0

	// Plasticity rates mutate log-normally above tiny biological floors (like MutationRate)
	// so evolution can scale learning smoothly across orders of magnitude without getting
	// permanently trapped at a hard 0 absorbing boundary.
	learningRateLogStd = 0.15
	minLearningRate    = 1e-4
	maxLearningRate    = 0.25
	forgetRateLogStd   = 0.15
	minForgetRate      = 1e-5
	maxForgetRate      = 0.50

	visionAngleRateScale = 2.0
	visionAngleStdDev    = 0.22
	eyeAngleRateScale    = 2.0
	eyeAngleStdDev       = 0.22

	// MaxVisionAngle is the physical angular ceiling for a single eye's cone of vision (140°).
	MaxVisionAngle = 140.0 * math.Pi / 180.0
	// MaxEyeAngle is the maximum outward eye-axis angle from straight ahead (125°).
	MaxEyeAngle = 125.0 * math.Pi / 180.0
	// MaxSmellGain is the physical ceiling on antenna chemoreception sensitivity (2.0x baseline).
	MaxSmellGain     = 2.0
	DefaultSmellGain = 1.0

	bodySizeRateScale = 1.5
	bodySizeLogStdDev = 0.06

	armorRateScale = 1.5
	armorStdDev    = 0.06
	initArmorMin   = 0.02
	initArmorMax   = 0.14

	jawPowerRateScale = 1.5
	jawPowerStdDev    = 0.06
	initJawPowerMin   = 0.00
	initJawPowerMax   = 0.05

	insulationRateScale = 1.5
	insulationStdDev    = 0.06
	initInsulationMin   = 0.02
	initInsulationMax   = 0.14

	smellGainRateScale = 1.5
	smellGainStdDev    = 0.10
	initSmellGainMin   = 0.80
	initSmellGainMax   = 1.20

	scentProfileRateScale = 2.0
	scentProfileStdDev    = 0.08
	initScentProfileMin   = 0.15
	initScentProfileMax   = 0.85

	colorRateScale = 2.0
	colorStdDev    = 0.08
	initColorMin   = 0.15
	initColorMax   = 0.85

	// Diet simplex mutation parameters.
	dietMutateRateScale = 8.0
	dietLargeJumpChance = 0.15
	dietSmallStepStdDev = 0.10
	dietLargeStepStdDev = 0.24

	// Structural brain mutation parameters: balanced add vs. size-proportional loss.
	// removeHiddenBaseScale (0.35) is gentler than addHiddenRateScale (0.80) because deleting
	// a hidden unit's single outgoing edge also removes it via PruneDeadHidden; the linear
	// per-neuron term (+0.05*H) plus super-linear brain upkeep still prevents runaway bloat.
	addConnectionRateScale     = 1.0
	removeConnBaseScale        = 0.70
	removeConnPerEdgeScale     = 0.015
	minConnectionsToPrune      = 2
	addHiddenRateScale         = 0.80
	removeHiddenBaseScale      = 0.35
	removeHiddenPerNeuronScale = 0.05
	addConnectionMaxAttempts   = 16
	newConnectionWeightRange   = 1.5
	newHiddenBiasRange         = 0.25
	newHiddenWeightRange       = 0.65
	newHiddenExtraInWeight     = 0.20 // Gentle 2nd input / self-loop weight so new hidden units start as harmless integrators
	unwiredInputExploreProb    = 0.25 // Share of new-edge mutations probing currently unwired sensory inputs
	internalEdgeExploreProb    = 0.25 // Share of new-edge mutations wiring hidden/recurrent interneurons so loops can re-form
	bilateralPairProb          = 0.45 // Bilaterian developmental symmetry: paired L/R sensors often sprout mirrored synapses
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
	VisionAngle           float64          `json:"vision_angle"`         // Per-eye cone width in radians [0, MaxVisionAngle] (0 = blind)
	EyeAngle              float64          `json:"eye_angle"`            // Outward eye-axis angle from straight ahead [0, MaxEyeAngle]
	BodySize              float64          `json:"body_size"`            // Relative body size (>0, bounded naturally by allometry)
	Armor                 float64          `json:"armor,omitempty"`      // Continuous carapace/shell investment [0, 1]
	JawPower              float64          `json:"jaw_power,omitempty"`  // Physical jaw/mandible weapon investment [0, 1] (decoupled from diet)
	Insulation            float64          `json:"insulation,omitempty"` // Thermal coat/blubber investment [0, 1] (cold shield vs. summer heat burden)
	SmellGain             float64          `json:"smell_gain,omitempty"` // Antenna chemoreception sensitivity [0, MaxSmellGain] (0 = anosmic)
	ScentProfile          float64          `json:"scent_profile"`        // Passive body odor blend in [0, 1] across Chem C (1-p) and Chem D (p)
	ColorR                float64          `json:"color_r"`              // Evolvable cuticle red reflectance [0, 1]
	ColorG                float64          `json:"color_g"`              // Evolvable cuticle green reflectance [0, 1]
	ColorB                float64          `json:"color_b"`              // Evolvable cuticle blue reflectance [0, 1]
	Herbivory             float64          `json:"herbivory"`            // Plant digestion affinity (H+C+P = 1)
	Carrion               float64          `json:"carrion"`              // Corpse digestion affinity (H+C+P = 1)
	Carnivory             float64          `json:"carnivory"`            // Live predation & bite affinity (H+C+P = 1)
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
		EyeAngle:              randRange(rng, initEyeAngleMin, initEyeAngleMax),
		BodySize:              randRange(rng, initBodySizeMin, initBodySizeMax),
		Armor:                 randRange(rng, initArmorMin, initArmorMax),
		JawPower:              randRange(rng, initJawPowerMin, initJawPowerMax),
		Insulation:            randRange(rng, initInsulationMin, initInsulationMax),
		SmellGain:             randRange(rng, initSmellGainMin, initSmellGainMax),
		ScentProfile:          randRange(rng, initScentProfileMin, initScentProfileMax),
		ColorR:                randRange(rng, initColorMin, initColorMax),
		ColorG:                randRange(rng, initColorMin, initColorMax),
		ColorB:                randRange(rng, initColorMin, initColorMax),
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
	// Apply bilaterian symmetry when wiring paired L/R sensors so primordial brains contain
	// natural stereo steering variation across all visual and chemical channels.
	for out := outStart; out < hiddenStart; out++ {
		connected := false
		for in := 0; in < numInputs; in++ {
			if rng.Float64() < initInputToOutputProb {
				w := randRange(rng, -initWeightRange, initWeightRange)
				if g.tryAppendConnection(in, out, w, numInputs, numOutputs, allowRecurrent) {
					connected = true
					g.maybeAppendBilateralMirror(rng, in, out, w, numInputs, numOutputs, allowRecurrent)
				}
			}
		}
		if !connected && numInputs > 0 {
			in := rng.IntN(numInputs)
			w := randRange(rng, -initWeightRange, initWeightRange)
			g.tryAppendConnection(in, out, w, numInputs, numOutputs, allowRecurrent)
		}
	}

	g.PruneDeadHidden(numInputs, numOutputs)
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

// DistanceBreakdown decomposes GenomeDistance into its exact weighted components.
type DistanceBreakdown struct {
	Diet       float64
	Size       float64
	Vision     float64
	Eye        float64
	Armor      float64
	JawPower   float64
	Insulation float64
	SmellGain  float64
	Total      float64
}

// DistanceBreakdown returns the weighted ecological and morphological divergence components
// matching GenomeDistance.
func (g Genome) DistanceBreakdown(other Genome) DistanceBreakdown {
	dietDist := g.DietDistance(other)
	sa, sb := g.BodySize, other.BodySize
	if sa <= 0 {
		sa = 1.0
	}
	if sb <= 0 {
		sb = 1.0
	}
	sizeScore := math.Abs(math.Log(sa/sb)) * bodySizeDistanceWeight
	visionScore := (math.Abs(g.VisionAngle-other.VisionAngle) / MaxVisionAngle) * visionFOVDistanceWeight
	eyeScore := (math.Abs(g.EyeAngle-other.EyeAngle) / MaxEyeAngle) * eyeAngleDistanceWeight
	armorScore := math.Abs(g.Armor-other.Armor) * armorDistanceWeight
	jawScore := math.Abs(g.JawPower-other.JawPower) * jawPowerDistanceWeight
	insScore := math.Abs(g.Insulation-other.Insulation) * insulationDistanceWeight
	smellScore := (math.Abs(g.SmellGain-other.SmellGain) / MaxSmellGain) * smellGainDistanceWeight
	return DistanceBreakdown{
		Diet:       dietDist,
		Size:       sizeScore,
		Vision:     visionScore,
		Eye:        eyeScore,
		Armor:      armorScore,
		JawPower:   jawScore,
		Insulation: insScore,
		SmellGain:  smellScore,
		Total:      dietDist + sizeScore + visionScore + eyeScore + armorScore + jawScore + insScore + smellScore,
	}
}

// GenomeDistance returns a combined ecological and morphological divergence score
// weighting diet, relative body size (scale-invariant log ratio), and vision optics.
func (g Genome) GenomeDistance(other Genome) float64 {
	return g.DistanceBreakdown(other).Total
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
		if !isAllowedSynapse(c.From, c.To, numInputs, numOutputs, allowRecurrent) {
			if isOutputInterneuron(c.From, c.To, numInputs, numOutputs) {
				return fmt.Errorf("connection %d (%d -> %d) routes motor output to another neuron", i, c.From, c.To)
			}
			return fmt.Errorf("connection %d (%d -> %d) is recurrent while recurrence is disabled", i, c.From, c.To)
		}
	}
	if isInvalidNonNeg(g.Armor) || g.Armor > 1.0 {
		return fmt.Errorf("invalid armor value %v (must be in [0, 1])", g.Armor)
	}
	if isInvalidNonNeg(g.JawPower) || g.JawPower > 1.0 {
		return fmt.Errorf("invalid jaw_power value %v (must be in [0, 1])", g.JawPower)
	}
	if isInvalidNonNeg(g.Insulation) || g.Insulation > 1.0 {
		return fmt.Errorf("invalid insulation value %v (must be in [0, 1])", g.Insulation)
	}
	if isInvalidNonNeg(g.SmellGain) || g.SmellGain > MaxSmellGain {
		return fmt.Errorf("invalid smell_gain value %v (must be in [0, %v])", g.SmellGain, MaxSmellGain)
	}
	if isInvalidNonNeg(g.ColorR) || g.ColorR > 1.0 ||
		isInvalidNonNeg(g.ColorG) || g.ColorG > 1.0 ||
		isInvalidNonNeg(g.ColorB) || g.ColorB > 1.0 {
		return fmt.Errorf("invalid body color RGB (%v, %v, %v) (must be in [0, 1])", g.ColorR, g.ColorG, g.ColorB)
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
func (g *Genome) Mutate(rng *rand.Rand, numInputs, numOutputs int, allowRecurrent bool) {
	rate := g.MutationRate
	if rate <= 0 {
		return
	}
	minNeurons := numInputs + numOutputs

	g.ensureBiasLength()
	g.mutateWeightsAndBiases(rng, numInputs, rate)
	g.mutateTraits(rng, rate)
	g.mutateDiet(rng, rate)
	g.mutateStructure(rng, numInputs, numOutputs, minNeurons, allowRecurrent, rate)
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
	if nConns := len(g.Connections); nConns > 0 {
		weightProb := min(rate*weightMutateRateScale, rate*weightMutateBudgetScale/float64(nConns))
		for i := range g.Connections {
			if rng.Float64() < weightProb {
				if rng.Float64() < weightResetChance {
					g.Connections[i].Weight = randRange(rng, -weightResetRange, weightResetRange)
				} else {
					g.Connections[i].Weight += rng.NormFloat64() * weightMutateStdDev
				}
			}
		}
	}
	if nNonInput := g.NeuronCount - numInputs; nNonInput > 0 {
		biasProb := min(rate*biasMutateRateScale, rate*biasMutateBudgetScale/float64(nNonInput))
		for i := numInputs; i < g.NeuronCount; i++ {
			if rng.Float64() < biasProb {
				if rng.Float64() < biasResetChance {
					g.Biases[i] = randRange(rng, -biasResetRange, biasResetRange)
				} else {
					g.Biases[i] += rng.NormFloat64() * biasMutateStdDev
				}
			}
		}
	}
}

func (g *Genome) mutateTraits(rng *rand.Rand, rate float64) {
	if rng.Float64() < rate {
		g.Metabolism = math.Max(minPositiveTrait, g.Metabolism*math.Exp(rng.NormFloat64()*metabolismLogStdDev))
	}
	if rng.Float64() < rate {
		g.ReproductionThreshold = math.Max(minPositiveTrait, g.ReproductionThreshold*math.Exp(rng.NormFloat64()*reproThresholdLogStdDev))
	}
	if rng.Float64() < rate*mutationRateScale {
		g.MutationRate = clamp(g.MutationRate*math.Exp(rng.NormFloat64()*mutationRateLogStd), dnaCopyNoiseFloor, maxMutationRateProb)
	}
	if rng.Float64() < rate {
		lr := g.LearningRate
		if lr < minLearningRate {
			lr = minLearningRate
		}
		g.LearningRate = clamp(lr*math.Exp(rng.NormFloat64()*learningRateLogStd), minLearningRate, maxLearningRate)
	}
	if rng.Float64() < rate {
		fr := g.ForgetRate
		if fr < minForgetRate {
			fr = minForgetRate
		}
		g.ForgetRate = clamp(fr*math.Exp(rng.NormFloat64()*forgetRateLogStd), minForgetRate, maxForgetRate)
	}
	if rng.Float64() < rate*visionAngleRateScale {
		g.VisionAngle = clamp(g.VisionAngle+rng.NormFloat64()*visionAngleStdDev, 0, MaxVisionAngle)
	}
	if rng.Float64() < rate*eyeAngleRateScale {
		g.EyeAngle = clamp(g.EyeAngle+rng.NormFloat64()*eyeAngleStdDev, 0, MaxEyeAngle)
	}
	if rng.Float64() < rate*bodySizeRateScale {
		if g.BodySize <= 0 {
			g.BodySize = 1.0
		}
		g.BodySize = math.Max(minPositiveTrait, g.BodySize*math.Exp(rng.NormFloat64()*bodySizeLogStdDev))
	}
	if rng.Float64() < rate*armorRateScale {
		g.Armor = clamp(g.Armor+rng.NormFloat64()*armorStdDev, 0, 1)
	}
	if rng.Float64() < rate*jawPowerRateScale {
		g.JawPower = clamp(g.JawPower+rng.NormFloat64()*jawPowerStdDev, 0, 1)
	}
	if rng.Float64() < rate*insulationRateScale {
		g.Insulation = clamp(g.Insulation+rng.NormFloat64()*insulationStdDev, 0, 1)
	}
	if rng.Float64() < rate*smellGainRateScale {
		g.SmellGain = clamp(g.SmellGain+rng.NormFloat64()*smellGainStdDev, 0, MaxSmellGain)
	}
	if rng.Float64() < rate*scentProfileRateScale {
		g.ScentProfile = clamp(g.ScentProfile+rng.NormFloat64()*scentProfileStdDev, 0, 1)
	}
	if rng.Float64() < rate*colorRateScale {
		g.ColorR = clamp(g.ColorR+rng.NormFloat64()*colorStdDev, 0, 1)
	}
	if rng.Float64() < rate*colorRateScale {
		g.ColorG = clamp(g.ColorG+rng.NormFloat64()*colorStdDev, 0, 1)
	}
	if rng.Float64() < rate*colorRateScale {
		g.ColorB = clamp(g.ColorB+rng.NormFloat64()*colorStdDev, 0, 1)
	}
}

// mutateDiet shifts two diet axes in opposite directions so H+C+P stays normalized on the simplex.
func (g *Genome) mutateDiet(rng *rand.Rand, rate float64) {
	if rng.Float64() >= rate*dietMutateRateScale {
		return
	}
	step := rng.NormFloat64() * dietSmallStepStdDev
	if rng.Float64() < dietLargeJumpChance {
		step = rng.NormFloat64() * dietLargeStepStdDev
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

func (g *Genome) mutateStructure(rng *rand.Rand, numInputs, numOutputs, minNeurons int, allowRecurrent bool, rate float64) {
	if rng.Float64() < rate*addConnectionRateScale {
		g.addRandomConnection(rng, numInputs, numOutputs, allowRecurrent)
	}
	for remProb := rate * (removeConnBaseScale + removeConnPerEdgeScale*float64(len(g.Connections))); remProb > 0 && len(g.Connections) > minConnectionsToPrune; remProb -= 1.0 {
		if remProb >= 1.0 || rng.Float64() < remProb {
			idx := rng.IntN(len(g.Connections))
			g.Connections = append(g.Connections[:idx], g.Connections[idx+1:]...)
		}
	}
	if len(g.Connections) > 0 && rng.Float64() < rate*addHiddenRateScale {
		g.addHiddenNeuron(rng, numInputs, numOutputs, allowRecurrent)
	}
	numHidden := g.NeuronCount - minNeurons
	for remProb := rate * (removeHiddenBaseScale + removeHiddenPerNeuronScale*float64(numHidden)); remProb > 0 && g.NeuronCount > minNeurons; remProb -= 1.0 {
		if remProb >= 1.0 || rng.Float64() < remProb {
			g.removeHiddenNeuron(rng, numInputs, numOutputs)
		}
	}
	g.PruneDeadHidden(numInputs, numOutputs)
}

func (g *Genome) addRandomConnection(rng *rand.Rand, numInputs, numOutputs int, allowRecurrent bool) {
	roll := rng.Float64()

	// 1. Explore currently unwired sensory inputs (25%) so pruned channels (e.g. decay scent,
	//    pain, or blue vision) can re-emerge in a single mutation.
	if numInputs > 0 && roll < unwiredInputExploreProb {
		wired := make([]bool, numInputs)
		for _, c := range g.Connections {
			if c.From >= 0 && c.From < numInputs {
				wired[c.From] = true
			}
		}
		unwired := make([]int, 0, numInputs)
		for in := 0; in < numInputs; in++ {
			if !wired[in] {
				unwired = append(unwired, in)
			}
		}
		if len(unwired) > 0 {
			for attempt := 0; attempt < addConnectionMaxAttempts; attempt++ {
				from := unwired[rng.IntN(len(unwired))]
				to := numInputs + rng.IntN(g.NeuronCount-numInputs)
				w := randRange(rng, -newConnectionWeightRange, newConnectionWeightRange)
				if g.tryAppendConnection(from, to, w, numInputs, numOutputs, allowRecurrent) {
					g.maybeAppendBilateralMirror(rng, from, to, w, numInputs, numOutputs, allowRecurrent)
					return
				}
			}
		}
	}

	// 2. Wire internal/recurrent pathways (25%): without this bias, the large direct input->output
	//    space (23*3 = 69 pairs) drowns out hidden-to-hidden and recurrent self-loops once pruned.
	hiddenStart := numInputs + numOutputs
	hasHidden := g.NeuronCount > hiddenStart
	if roll >= unwiredInputExploreProb && roll < unwiredInputExploreProb+internalEdgeExploreProb && (hasHidden || allowRecurrent) {
		for attempt := 0; attempt < addConnectionMaxAttempts; attempt++ {
			var from, to int
			if hasHidden {
				// Pick either a hidden source (hidden->hidden/output/self) or a hidden target (any->hidden).
				if rng.Float64() < 0.5 {
					from = hiddenStart + rng.IntN(g.NeuronCount-hiddenStart)
					to = numInputs + rng.IntN(g.NeuronCount-numInputs)
				} else {
					from = rng.IntN(g.NeuronCount)
					to = hiddenStart + rng.IntN(g.NeuronCount-hiddenStart)
				}
			} else {
				// No hidden neurons yet, but recurrence is enabled: allow a motor output self-loop.
				out := numInputs + rng.IntN(numOutputs)
				from, to = out, out
			}
			if g.tryAppendConnection(from, to, randRange(rng, -newConnectionWeightRange, newConnectionWeightRange), numInputs, numOutputs, allowRecurrent) {
				return
			}
		}
	}

	// 3. Fallback (50%): uniform random valid synapse anywhere in the network.
	for attempt := 0; attempt < addConnectionMaxAttempts; attempt++ {
		from := rng.IntN(g.NeuronCount)
		to := numInputs + rng.IntN(g.NeuronCount-numInputs)
		w := randRange(rng, -newConnectionWeightRange, newConnectionWeightRange)
		if g.tryAppendConnection(from, to, w, numInputs, numOutputs, allowRecurrent) {
			g.maybeAppendBilateralMirror(rng, from, to, w, numInputs, numOutputs, allowRecurrent)
			return
		}
	}
}

func bilateralMirrorInput(from, numInputs int) (int, bool) {
	if numInputs != 28 || from < 0 || from >= numInputs {
		return -1, false
	}
	switch {
	case from < 12: // 3 RGB channels x 4 eye sectors (0<->3, 1<->2)
		base := (from / 4) * 4
		return base + (3 - (from - base)), true
	case from >= 12 && from < 22: // 5 paired L/R chemical antennae
		return from ^ 1, true
	case from >= 24 && from < 28: // Paired front/rear nociceptor quadrants
		return from ^ 1, true
	default:
		return -1, false
	}
}

func (g *Genome) maybeAppendBilateralMirror(rng *rand.Rand, from, to int, weight float64, numInputs, numOutputs int, allowRecurrent bool) {
	if rng.Float64() >= bilateralPairProb {
		return
	}
	mirrorFrom, ok := bilateralMirrorInput(from, numInputs)
	if !ok {
		return
	}
	mirrorW := weight
	// OutputTurn (numInputs+1) is antisymmetric under L/R reflection (left sensor turns left, right turns right).
	if to == numInputs+1 {
		mirrorW = -weight
	}
	g.tryAppendConnection(mirrorFrom, to, mirrorW, numInputs, numOutputs, allowRecurrent)
}

func (g *Genome) tryAppendConnection(from, to int, weight float64, numInputs, numOutputs int, allowRecurrent bool) bool {
	if !isAllowedSynapse(from, to, numInputs, numOutputs, allowRecurrent) || g.hasConnection(from, to) {
		return false
	}
	g.Connections = append(g.Connections, GeneConnection{
		From:   from,
		To:     to,
		Weight: weight,
	})
	return true
}

func (g *Genome) addHiddenNeuron(rng *rand.Rand, numInputs, numOutputs int, allowRecurrent bool) {
	idx := rng.IntN(len(g.Connections))
	old := g.Connections[idx]

	newNeuron := g.NeuronCount
	if !isAllowedSynapse(old.From, newNeuron, numInputs, numOutputs, allowRecurrent) ||
		!isAllowedSynapse(newNeuron, old.To, numInputs, numOutputs, allowRecurrent) {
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

	// Attach one gentle secondary incoming synapse (either another signal to combine or a
	// weak recurrent self-loop) so the new hidden neuron can act as a real integrator/memory
	// unit immediately rather than a redundant 1-in/1-out pass-through wire.
	if allowRecurrent && rng.Float64() < 0.35 {
		g.tryAppendConnection(newNeuron, newNeuron, randRange(rng, -newHiddenExtraInWeight, newHiddenExtraInWeight), numInputs, numOutputs, allowRecurrent)
		return
	}
	for attempt := 0; attempt < addConnectionMaxAttempts; attempt++ {
		extraFrom := rng.IntN(g.NeuronCount)
		if extraFrom == old.From {
			continue
		}
		if g.tryAppendConnection(extraFrom, newNeuron, randRange(rng, -newHiddenExtraInWeight, newHiddenExtraInWeight), numInputs, numOutputs, allowRecurrent) {
			return
		}
	}
}

func (g *Genome) removeHiddenNeuron(rng *rand.Rand, numInputs, numOutputs int) {
	hiddenStart := numInputs + numOutputs
	if g.NeuronCount <= hiddenStart {
		return
	}
	removed := hiddenStart + rng.IntN(g.NeuronCount-hiddenStart)

	g.NeuronCount--
	if len(g.Biases) > removed {
		g.Biases = append(g.Biases[:removed], g.Biases[removed+1:]...)
	}
	kept := g.Connections[:0]
	for _, c := range g.Connections {
		if c.From == removed || c.To == removed {
			continue
		}
		if c.From > removed {
			c.From--
		}
		if c.To > removed {
			c.To--
		}
		kept = append(kept, c)
	}
	g.Connections = kept
}

// PruneDeadHidden removes any hidden neuron without a directed path to at least one motor output
// and compacts surviving hidden neuron indices, biases, and synapses.
func (g *Genome) PruneDeadHidden(numInputs, numOutputs int) {
	hiddenStart := numInputs + numOutputs
	if g.NeuronCount <= hiddenStart {
		return
	}

	reachable := make([]bool, g.NeuronCount)
	for out := numInputs; out < hiddenStart; out++ {
		reachable[out] = true
	}

	changed := true
	for changed {
		changed = false
		for _, c := range g.Connections {
			if c.From >= 0 && c.From < g.NeuronCount && c.To >= 0 && c.To < g.NeuronCount &&
				reachable[c.To] && !reachable[c.From] {
				reachable[c.From] = true
				changed = true
			}
		}
	}

	remap := make([]int, g.NeuronCount)
	for i := 0; i < hiddenStart; i++ {
		remap[i] = i
	}
	nextIdx := hiddenStart
	for h := hiddenStart; h < g.NeuronCount; h++ {
		if reachable[h] {
			remap[h] = nextIdx
			nextIdx++
		} else {
			remap[h] = -1
		}
	}
	if nextIdx == g.NeuronCount {
		return
	}

	if len(g.Biases) > 0 {
		newBiases := make([]float64, nextIdx)
		for oldIdx, newIdx := range remap {
			if newIdx >= 0 && oldIdx < len(g.Biases) {
				newBiases[newIdx] = g.Biases[oldIdx]
			}
		}
		g.Biases = newBiases
	}

	kept := g.Connections[:0]
	for _, c := range g.Connections {
		nf := remap[c.From]
		nt := remap[c.To]
		if nf >= 0 && nt >= 0 {
			kept = append(kept, GeneConnection{From: nf, To: nt, Weight: c.Weight})
		}
	}
	g.Connections = kept
	g.NeuronCount = nextIdx
}

func (g Genome) hasConnection(from, to int) bool {
	for _, c := range g.Connections {
		if c.From == from && c.To == to {
			return true
		}
	}
	return false
}

// isOutputInterneuron reports whether a synapse routes a motor output neuron into a different
// neuron (motor outputs actuate muscles; non-self outgoing edges would act as free hidden units).
func isOutputInterneuron(from, to, numInputs, numOutputs int) bool {
	hiddenStart := numInputs + numOutputs
	return from >= numInputs && from < hiddenStart && to != from
}

// isAllowedSynapse enforces both motor-output terminality (no output -> other neuron edges,
// while permitting self-loops when recurrent) and feedforward acyclicity when recurrence is off.
func isAllowedSynapse(from, to, numInputs, numOutputs int, allowRecurrent bool) bool {
	if isOutputInterneuron(from, to, numInputs, numOutputs) {
		return false
	}
	if !allowRecurrent && !isFeedForward(from, to, numInputs, numOutputs) {
		return false
	}
	return true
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
	return max(lo, min(hi, v))
}
