package brain

import (
	"fmt"
	"math"

	"github.com/tdinucci/primordial/internal/genetics"
)

const (
	minPlasticityReward      = -1.0
	maxPlasticityReward      = 1.0
	synapticHomeostasisScale = 0.05 // Smooth biological synaptic saturation (replaces hard weight clamp)
	eligibilityDecay         = 0.90 // Per-tick trace retention (~6.6t half-life, ~15-20t delayed-credit window)
	eligibilityGain          = 0.20 // Per-tick pre*post injection (naturally bounded in [-2, +2])
)

// Connection is a directed weighted synapse between two neuron indices.
type Connection struct {
	From   int
	To     int
	Weight float64
}

// Brain is the live discrete-time recurrent neural network instantiated from an organism's Genome.
//
// Execution semantics (synchronous discrete-time RNN):
//   - Neurons [0 .. numInputs-1] receive the current tick's sensory inputs.
//   - Neurons [numInputs .. numInputs+numOutputs-1] are motor outputs.
//   - Neurons [numInputs+numOutputs .. len(Biases)-1] are hidden neurons.
//   - On each Step, sensory synapses (From < numInputs) read current-tick State so direct
//     reflexes react immediately, while internal synapses (From >= numInputs) read
//     PreviousState (tick t-1), giving natural 1-tick synaptic delay and working memory
//     without any cycle detection or topological sorting.
type Brain struct {
	Biases            []float64
	Connections       []Connection
	BaseWeights       []float64 // Inherited genome weights (never mutated by lifetime learning)
	Traces            []float64 // Per-synapse fading eligibility traces for delayed-reward credit assignment
	State             []float64
	PreviousState     []float64
	LearningRate      float64
	ForgetRate        float64
	PlasticityEnabled bool

	numInputs  int
	numOutputs int
	inOffsets  []int // Compressed Sparse Row (CSR) offsets into inConns (len = len(Biases)+1)
	inConns    []int // Indices into Connections grouped by target neuron
}

// NewFromGenome builds a fresh Brain with zeroed State, PreviousState, and learned deltas.
func NewFromGenome(g genetics.Genome, numInputs, numOutputs int) *Brain {
	conns := make([]Connection, len(g.Connections))
	baseW := make([]float64, len(g.Connections))
	for i, c := range g.Connections {
		conns[i] = Connection{
			From:   c.From,
			To:     c.To,
			Weight: c.Weight,
		}
		baseW[i] = c.Weight
	}
	biases := make([]float64, g.NeuronCount)
	for i := numInputs; i < g.NeuronCount && i < len(g.Biases); i++ {
		biases[i] = g.Biases[i]
	}

	inOffsets, inConns := buildIncomingCSR(conns, g.NeuronCount, numInputs)

	return &Brain{
		Biases:        biases,
		Connections:   conns,
		BaseWeights:   baseW,
		Traces:        make([]float64, len(conns)),
		State:         make([]float64, g.NeuronCount),
		PreviousState: make([]float64, g.NeuronCount),
		LearningRate:  g.LearningRate,
		ForgetRate:    g.ForgetRate,
		numInputs:     numInputs,
		numOutputs:    numOutputs,
		inOffsets:     inOffsets,
		inConns:       inConns,
	}
}

// buildIncomingCSR indexes Connections by target neuron using a Compressed Sparse Row (CSR)
// layout: all incoming connection indices are packed into one flat slice (`indices`), and
// `offsets` gives each neuron's slice bounds (`indices[offsets[n]:offsets[n+1]]`) to keep
// per-tick brain evaluation cache-friendly and allocation-free.
func buildIncomingCSR(conns []Connection, neuronCount, numInputs int) (offsets, indices []int) {
	offsets = make([]int, neuronCount+1)
	for _, c := range conns {
		if c.To >= numInputs && c.To < neuronCount {
			offsets[c.To+1]++
		}
	}
	for i := 1; i <= neuronCount; i++ {
		offsets[i] += offsets[i-1]
	}
	indices = make([]int, offsets[neuronCount])
	cursor := make([]int, neuronCount)
	copy(cursor, offsets[:neuronCount])
	for ci, c := range conns {
		if c.To >= numInputs && c.To < neuronCount {
			indices[cursor[c.To]] = ci
			cursor[c.To]++
		}
	}
	return offsets, indices
}

// Step advances the brain by one tick and returns a slice view of the output activations.
// Sensory inputs (From < numInputs) read current-tick State; internal synapses (From >= numInputs)
// read PreviousState (tick t-1).
func (b *Brain) Step(inputs []float64) []float64 {
	copy(b.PreviousState, b.State)

	// Load sensory inputs.
	for i := 0; i < b.numInputs; i++ {
		v := 0.0
		if i < len(inputs) {
			v = inputs[i]
		}
		b.State[i] = v
	}

	// Evaluate all output and hidden neurons synchronously.
	n := len(b.Biases)
	for idx := b.numInputs; idx < n; idx++ {
		sum := b.Biases[idx]
		start, end := b.inOffsets[idx], b.inOffsets[idx+1]
		for k := start; k < end; k++ {
			c := &b.Connections[b.inConns[k]]
			var src float64
			if c.From < b.numInputs {
				src = b.State[c.From]
			} else {
				src = b.PreviousState[c.From]
			}
			sum += src * c.Weight
		}
		b.State[idx] = math.Tanh(sum)
	}

	return b.State[b.numInputs : b.numInputs+b.numOutputs]
}

// ApplyPlasticity updates per-synapse eligibility traces and live synaptic weights using
// three-factor reward-modulated Hebbian learning with smooth homeostatic saturation and
// gentle decay back toward inherited BaseWeights (never altering the Genome).
func (b *Brain) ApplyPlasticity(reward float64) {
	if !b.PlasticityEnabled || (b.LearningRate <= 0 && b.ForgetRate <= 0) {
		return
	}
	if len(b.Traces) != len(b.Connections) {
		b.Traces = make([]float64, len(b.Connections))
	}
	reward = max(minPlasticityReward, min(maxPlasticityReward, reward))
	lr := b.LearningRate * reward
	fr := b.ForgetRate
	for i := range b.Connections {
		c := &b.Connections[i]
		var pre float64
		if c.From < b.numInputs {
			pre = b.State[c.From]
		} else {
			pre = b.PreviousState[c.From]
		}
		post := b.State[c.To]
		trace := eligibilityDecay*b.Traces[i] + eligibilityGain*(pre*post)
		b.Traces[i] = trace
		homeostasis := 1.0 / (1.0 + synapticHomeostasisScale*c.Weight*c.Weight)
		dw := lr*trace*homeostasis - fr*(c.Weight-b.BaseWeights[i])
		c.Weight += dw
	}
}

// MeanWeightDelta returns the average |weight - inheritedWeight| across all synapses.
func (b *Brain) MeanWeightDelta() float64 {
	if len(b.Connections) == 0 {
		return 0
	}
	sum := 0.0
	for i, c := range b.Connections {
		sum += math.Abs(c.Weight - b.BaseWeights[i])
	}
	return sum / float64(len(b.Connections))
}

// ResetState zeros all live and previous neuron activations and eligibility traces.
func (b *Brain) ResetState() {
	clear(b.State)
	clear(b.PreviousState)
	clear(b.Traces)
}

// SetTraces restores saved per-synapse eligibility traces (e.g. when loading a snapshot).
func (b *Brain) SetTraces(traces []float64) error {
	if len(traces) != len(b.Connections) {
		return fmt.Errorf("trace length %d does not match connection count %d", len(traces), len(b.Connections))
	}
	if len(b.Traces) != len(b.Connections) {
		b.Traces = make([]float64, len(b.Connections))
	}
	copy(b.Traces, traces)
	return nil
}

// SetState restores saved neuron state (e.g. when loading a snapshot).
func (b *Brain) SetState(state []float64) error {
	if len(state) != len(b.State) {
		return fmt.Errorf("state length %d does not match neuron count %d", len(state), len(b.State))
	}
	copy(b.State, state)
	copy(b.PreviousState, state)
	return nil
}

// SetWeights restores live learned connection weights (e.g. when loading a snapshot).
func (b *Brain) SetWeights(weights []float64) error {
	if len(weights) != len(b.Connections) {
		return fmt.Errorf("weight length %d does not match connection count %d", len(weights), len(b.Connections))
	}
	for i, w := range weights {
		b.Connections[i].Weight = w
	}
	return nil
}

// NumNeurons returns the total neuron count (inputs + outputs + hidden).
func (b *Brain) NumNeurons() int {
	return len(b.Biases)
}

// NumHidden returns the number of hidden neurons.
func (b *Brain) NumHidden() int {
	return max(0, len(b.Biases)-b.numInputs-b.numOutputs)
}

// NumRecurrent returns the number of feedback/self-loop synapses (self-loops,
// output feedback, and hidden-to-hidden back-edges).
func (b *Brain) NumRecurrent() int {
	hiddenStart := b.numInputs + b.numOutputs
	count := 0
	for _, c := range b.Connections {
		if c.From == c.To ||
			(c.From >= b.numInputs && c.From < hiddenStart) ||
			(c.From >= hiddenStart && c.To >= hiddenStart && c.From > c.To) {
			count++
		}
	}
	return count
}

// ActiveNeuralLoad returns the sum of |activation| across all hidden and output neurons
// on the current tick, used for activity-dependent metabolic firing cost.
func (b *Brain) ActiveNeuralLoad() float64 {
	sum := 0.0
	for i := b.numInputs; i < len(b.State); i++ {
		sum += math.Abs(b.State[i])
	}
	return sum
}
