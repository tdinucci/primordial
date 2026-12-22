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
	}

	outStart := numInputs
	hiddenStart := numInputs + numOutputs

	// Connect inputs -> hidden and hidden -> outputs.
	for h := hiddenStart; h < neuronCount; h++ {
		connected := false
		for in := 0; in < numInputs; in++ {
			if rng.Float64() < 0.45 {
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
			if rng.Float64() < 0.75 {
				g.Connections = append(g.Connections, GeneConnection{From: h, To: out, Weight: randRange(rng, -1, 1)})
			}
		}
	}

	// Ensure every output has direct sensory drive so initial populations can forage.
	for out := outStart; out < hiddenStart; out++ {
		connected := false
		for in := 0; in < numInputs; in++ {
			if rng.Float64() < 0.35 {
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

// Clone returns an independent deep copy of the genome with a new ID.
func (g Genome) Clone(newID uint64) Genome {
	conns := make([]GeneConnection, len(g.Connections))
	copy(conns, g.Connections)
	g.ID = newID
	g.Connections = conns
	return g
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

	// 2. Mutate life and plasticity traits.
	if rng.Float64() < rate {
		g.Metabolism = clamp(g.Metabolism+rng.NormFloat64()*0.02, 0.15, 0.8)
	}
	if rng.Float64() < rate {
		g.ReproductionThreshold = clamp(g.ReproductionThreshold+rng.NormFloat64()*5.0, 90, 190)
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
	// from is hidden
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
