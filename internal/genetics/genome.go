package genetics

import (
	"fmt"
	"math"
	"math/rand/v2"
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
	Connections           []GeneConnection `json:"connections"`
	LearningRate          float64          `json:"learning_rate"`
	ForgetRate            float64          `json:"forget_rate"`
	Metabolism            float64          `json:"metabolism"`
	MutationRate          float64          `json:"mutation_rate"`
	ReproductionThreshold float64          `json:"reproduction_threshold"`
	VisionAngle           float64          `json:"vision_angle"` // Full cone of vision in radians [0.35, 2*pi]
	BodySize              float64          `json:"body_size"`    // Relative adult body size [0.75, 1.45]
	Herbivory             float64          `json:"herbivory"`    // Plant digestion affinity (H+C+P = 1)
	Carrion               float64          `json:"carrion"`      // Corpse digestion & night scent affinity (H+C+P = 1)
	Carnivory             float64          `json:"carnivory"`    // Live predation & bite affinity (H+C+P = 1)
}

// NewInitial creates a starter genome with random weights and sparse initial connectivity.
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

	g := Genome{
		ID:                    id,
		NeuronCount:           neuronCount,
		Connections:           make([]GeneConnection, 0, numInputs*2+numOutputs*2),
		LearningRate:          0.01,
		ForgetRate:            0.001,
		Metabolism:            metabolism,
		MutationRate:          mutationRate,
		ReproductionThreshold: reproThreshold,
		VisionAngle:           randRange(rng, math.Pi*0.55, math.Pi*1.45),
		BodySize:              randRange(rng, 0.90, 1.12),
		Herbivory:             0.78,
		Carrion:               0.12,
		Carnivory:             0.10,
	}
	g.NormalizeDiet()

	outStart := numInputs
	hiddenStart := numInputs + numOutputs

	// Connect inputs -> hidden and hidden -> outputs.
	for h := hiddenStart; h < neuronCount; h++ {
		connected := false
		for in := 0; in < numInputs; in++ {
			if rng.Float64() < 0.35 {
				g.Connections = append(g.Connections, GeneConnection{From: in, To: h, Weight: randRange(rng, -1, 1)})
				connected = true
			}
		}
		if !connected && numInputs > 0 {
			g.Connections = append(g.Connections, GeneConnection{From: rng.IntN(numInputs), To: h, Weight: randRange(rng, -1, 1)})
		}
		if allowRecurrent && rng.Float64() < 0.35 {
			g.Connections = append(g.Connections, GeneConnection{From: h, To: h, Weight: randRange(rng, -0.5, 0.5)})
		}
		for out := outStart; out < hiddenStart; out++ {
			if rng.Float64() < 0.70 {
				g.Connections = append(g.Connections, GeneConnection{From: h, To: out, Weight: randRange(rng, -1, 1)})
			}
		}
	}

	// Ensure every output has some direct sensory drive so starter populations move and forage.
	for out := outStart; out < hiddenStart; out++ {
		connected := false
		for in := 0; in < numInputs; in++ {
			if rng.Float64() < 0.28 {
				g.Connections = append(g.Connections, GeneConnection{From: in, To: out, Weight: randRange(rng, -1, 1)})
				connected = true
			}
		}
		if !connected && numInputs > 0 {
			g.Connections = append(g.Connections, GeneConnection{From: rng.IntN(numInputs), To: out, Weight: randRange(rng, -1, 1)})
		}
	}

	return g
}

// NormalizeDiet ensures Herbivory, Carrion, and Carnivory are non-negative, finite, and sum to 1.
func (g *Genome) NormalizeDiet() {
	if math.IsNaN(g.Herbivory) || math.IsInf(g.Herbivory, 0) || g.Herbivory < 0 {
		g.Herbivory = 0
	}
	if math.IsNaN(g.Carrion) || math.IsInf(g.Carrion, 0) || g.Carrion < 0 {
		g.Carrion = 0
	}
	if math.IsNaN(g.Carnivory) || math.IsInf(g.Carnivory, 0) || g.Carnivory < 0 {
		g.Carnivory = 0
	}
	sum := g.Herbivory + g.Carrion + g.Carnivory
	if sum <= 1e-9 {
		g.Herbivory = 0.78
		g.Carrion = 0.12
		g.Carnivory = 0.10
		return
	}
	if math.Abs(sum-1.0) <= 1e-12 {
		return
	}
	inv := 1.0 / sum
	g.Herbivory *= inv
	g.Carrion *= inv
	g.Carnivory *= inv
}

// DietDistance returns the L1 distance in [0, 2] between two genomes' diet simplex vectors.
func (g Genome) DietDistance(other Genome) float64 {
	return math.Abs(g.Herbivory-other.Herbivory) +
		math.Abs(g.Carrion-other.Carrion) +
		math.Abs(g.Carnivory-other.Carnivory)
}

// Clone returns an independent deep copy of the genome with a new ID.
func (g Genome) Clone(newID uint64) Genome {
	conns := make([]GeneConnection, len(g.Connections))
	copy(conns, g.Connections)
	g.ID = newID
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
	blend := rng.Float64()*0.5 + 0.25 // [0.25, 0.75]

	child := Genome{
		ID:                    newID,
		NeuronCount:           neuronCount,
		Connections:           make([]GeneConnection, 0, max(len(a.Connections), len(b.Connections))),
		LearningRate:          pick(a.LearningRate, b.LearningRate),
		ForgetRate:            pick(a.ForgetRate, b.ForgetRate),
		Metabolism:            pick(a.Metabolism, b.Metabolism),
		MutationRate:          pick(a.MutationRate, b.MutationRate),
		ReproductionThreshold: pick(a.ReproductionThreshold, b.ReproductionThreshold),
		VisionAngle:           pick(a.VisionAngle, b.VisionAngle),
		BodySize:              pick(a.BodySize, b.BodySize),
		Herbivory:             a.Herbivory*blend + b.Herbivory*(1.0-blend),
		Carrion:               a.Carrion*blend + b.Carrion*(1.0-blend),
		Carnivory:             a.Carnivory*blend + b.Carnivory*(1.0-blend),
	}
	child.NormalizeDiet()

	// Map parent B's connections for deterministic lookup (never iterated).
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
		} else if rng.Float64() < 0.70 {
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
		if rng.Float64() < 0.50 {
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

// Validate checks that all neuron counts and connection indices are valid and obey recurrence rules.
func (g Genome) Validate(numInputs, numOutputs int, allowRecurrent bool) error {
	minNeurons := numInputs + numOutputs
	if g.NeuronCount < minNeurons {
		return fmt.Errorf("neuron count %d is less than inputs+outputs (%d)", g.NeuronCount, minNeurons)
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
	if g.Herbivory < 0 || g.Carrion < 0 || g.Carnivory < 0 || math.IsNaN(g.Herbivory) || math.IsNaN(g.Carrion) || math.IsNaN(g.Carnivory) {
		return fmt.Errorf("invalid diet values (H=%v C=%v P=%v)", g.Herbivory, g.Carrion, g.Carnivory)
	}
	dietSum := g.Herbivory + g.Carrion + g.Carnivory
	if math.Abs(dietSum-1.0) > 1e-4 {
		return fmt.Errorf("diet simplex sum %v != 1.0 (H=%v C=%v P=%v)", dietSum, g.Herbivory, g.Carrion, g.Carnivory)
	}
	return nil
}

// Mutate applies stochastic weight, trait, and structural mutations in place.
func (g *Genome) Mutate(rng *rand.Rand, numInputs, numOutputs, maxNeurons int, allowRecurrent bool) {
	rate := g.MutationRate
	if rate <= 0 {
		return
	}
	minNeurons := numInputs + numOutputs
	if maxNeurons < minNeurons {
		maxNeurons = minNeurons
	}

	// 1. Mutate connection weights.
	for i := range g.Connections {
		if rng.Float64() < rate*4.0 {
			if rng.Float64() < 0.1 {
				g.Connections[i].Weight = randRange(rng, -2, 2)
			} else {
				g.Connections[i].Weight = clamp(g.Connections[i].Weight+rng.NormFloat64()*0.3, -4, 4)
			}
		}
	}

	// 2. Mutate life, sensory, morphology, and plasticity traits.
	if rng.Float64() < rate {
		g.Metabolism = clamp(g.Metabolism+rng.NormFloat64()*0.02, 0.15, 0.8)
	}
	if rng.Float64() < rate {
		g.ReproductionThreshold = clamp(g.ReproductionThreshold+rng.NormFloat64()*5.0, 90, 220)
	}
	if rng.Float64() < rate*0.5 {
		g.MutationRate = clamp(g.MutationRate+rng.NormFloat64()*0.005, 0.002, 0.2)
	}
	if rng.Float64() < rate {
		g.LearningRate = clamp(g.LearningRate+rng.NormFloat64()*0.005, 0.0, 0.1)
	}
	if rng.Float64() < rate {
		g.ForgetRate = clamp(g.ForgetRate+rng.NormFloat64()*0.001, 0.0, 0.05)
	}
	if rng.Float64() < rate*2.0 {
		g.VisionAngle = clamp(g.VisionAngle+rng.NormFloat64()*0.28, 0.35, 2*math.Pi)
	}
	if rng.Float64() < rate*1.5 {
		g.BodySize = clamp(g.BodySize+rng.NormFloat64()*0.06, 0.75, 1.45)
	}
	// Mutate diet simplex along zero-sum pairs so evolution can drift smoothly between niches.
	if rng.Float64() < rate*8.0 {
		step := rng.NormFloat64() * 0.10
		if rng.Float64() < 0.15 {
			step = rng.NormFloat64() * 0.24 // rare larger regulatory / gut-enzyme jump
		}
		axes := [3]*float64{&g.Herbivory, &g.Carrion, &g.Carnivory}
		from := rng.IntN(3)
		to := (from + 1 + rng.IntN(2)) % 3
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

	// 3. Structural: add connection.
	if rng.Float64() < rate*1.5 {
		g.addRandomConnection(rng, numInputs, numOutputs, allowRecurrent)
	}

	// 4. Structural: remove connection.
	if len(g.Connections) > 2 && rng.Float64() < rate*0.75 {
		idx := rng.IntN(len(g.Connections))
		g.Connections = append(g.Connections[:idx], g.Connections[idx+1:]...)
	}

	// 5. Structural: add hidden neuron (split an existing connection).
	if g.NeuronCount < maxNeurons && len(g.Connections) > 0 && rng.Float64() < rate*0.8 {
		g.addHiddenNeuron(rng, numInputs, numOutputs, allowRecurrent)
	}

	// 6. Structural: remove last hidden neuron.
	if g.NeuronCount > minNeurons && rng.Float64() < rate*0.35 {
		g.removeHiddenNeuron()
	}
}

func (g *Genome) addRandomConnection(rng *rand.Rand, numInputs, numOutputs int, allowRecurrent bool) {
	for attempt := 0; attempt < 16; attempt++ {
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
			Weight: randRange(rng, -1.5, 1.5),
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

	g.NeuronCount++
	g.Connections[idx] = GeneConnection{From: old.From, To: newNeuron, Weight: 1.0}
	g.Connections = append(g.Connections, GeneConnection{From: newNeuron, To: old.To, Weight: old.Weight})
}

func (g *Genome) removeHiddenNeuron() {
	removed := g.NeuronCount - 1
	g.NeuronCount--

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
