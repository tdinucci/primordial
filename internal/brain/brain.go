package brain

import (
	"fmt"
	"math"

	"github.com/tdinucci/primordial/internal/genetics"
)

const (
	minPlasticityReward = -1.0
	maxPlasticityReward = 1.0
	minSynapseWeight    = -4.0
	maxSynapseWeight    = 4.0
)

// Neuron holds a single neuron's pre-activation value, bias, and output activation.
type Neuron struct {
	Value      float64
	Bias       float64
	Activation float64
}

// Connection is a directed weighted synapse between two neuron indices.
type Connection struct {
	From   int
	To     int
	Weight float64
}

// Brain is the live neural network instantiated from an organism's Genome.
//
// Execution semantics (synchronous one-step-delayed recurrence):
//   - Neurons [0 .. numInputs-1] receive the current tick's sensory inputs.
//   - Neurons [numInputs .. numInputs+numOutputs-1] are motor outputs.
//   - Neurons [numInputs+numOutputs .. len(Neurons)-1] are hidden neurons.
//   - On each Step, connections from input neurons read the current tick's State,
//     while connections from hidden/output neurons read PreviousState (tick t-1).
type Brain struct {
	Neurons           []Neuron
	Connections       []Connection
	BaseWeights       []float64 // Inherited genome weights (never mutated by lifetime learning)
	State             []float64
	PreviousState     []float64
	LearningRate      float64
	ForgetRate        float64
	PlasticityEnabled bool

	numInputs  int
	numOutputs int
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
	neurons := make([]Neuron, g.NeuronCount)
	for i := numInputs; i < g.NeuronCount && i < len(g.Biases); i++ {
		neurons[i].Bias = g.Biases[i]
	}
	return &Brain{
		Neurons:       neurons,
		Connections:   conns,
		BaseWeights:   baseW,
		State:         make([]float64, g.NeuronCount),
		PreviousState: make([]float64, g.NeuronCount),
		LearningRate:  g.LearningRate,
		ForgetRate:    g.ForgetRate,
		numInputs:     numInputs,
		numOutputs:    numOutputs,
	}
}

// Step advances the brain by one tick and returns a slice view of the output activations.
func (b *Brain) Step(inputs []float64) []float64 {
	copy(b.PreviousState, b.State)

	// Load sensory inputs.
	for i := 0; i < b.numInputs; i++ {
		v := 0.0
		if i < len(inputs) {
			v = inputs[i]
		}
		b.Neurons[i].Value = v
		b.Neurons[i].Activation = v
		b.State[i] = v
	}

	// Reset non-input pre-activation sums to bias.
	for i := b.numInputs; i < len(b.Neurons); i++ {
		b.Neurons[i].Value = b.Neurons[i].Bias
	}

	// Accumulate weighted signals.
	for _, c := range b.Connections {
		var src float64
		if c.From < b.numInputs {
			src = b.State[c.From]
		} else {
			src = b.PreviousState[c.From]
		}
		b.Neurons[c.To].Value += src * c.Weight
	}

	// Apply activation function to hidden and output neurons.
	for i := b.numInputs; i < len(b.Neurons); i++ {
		act := math.Tanh(b.Neurons[i].Value)
		b.Neurons[i].Activation = act
		b.State[i] = act
	}

	return b.State[b.numInputs : b.numInputs+b.numOutputs]
}

// ApplyPlasticity updates live synaptic weights using reward-modulated Hebbian learning
// with gentle decay back toward inherited BaseWeights (never altering the Genome).
func (b *Brain) ApplyPlasticity(reward float64) {
	if !b.PlasticityEnabled || (b.LearningRate <= 0 && b.ForgetRate <= 0) {
		return
	}
	reward = clamp(reward, minPlasticityReward, maxPlasticityReward)
	lr := b.LearningRate * reward
	fr := b.ForgetRate
	for i := range b.Connections {
		c := &b.Connections[i]
		pre := b.presynapticActivation(c.From)
		post := b.State[c.To]
		dw := lr*pre*post - fr*(c.Weight-b.BaseWeights[i])
		c.Weight = clamp(c.Weight+dw, minSynapseWeight, maxSynapseWeight)
	}
}

func (b *Brain) presynapticActivation(neuronIdx int) float64 {
	if neuronIdx < b.numInputs {
		return b.State[neuronIdx]
	}
	return b.PreviousState[neuronIdx]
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

// ResetState zeros all live and previous neuron activations.
func (b *Brain) ResetState() {
	clear(b.State)
	clear(b.PreviousState)
	for i := range b.Neurons {
		b.Neurons[i].Value = 0
		b.Neurons[i].Activation = 0
	}
}

// SetState restores saved neuron state (e.g. when loading a snapshot).
func (b *Brain) SetState(state []float64) error {
	if len(state) != len(b.State) {
		return fmt.Errorf("state length %d does not match neuron count %d", len(state), len(b.State))
	}
	copy(b.State, state)
	copy(b.PreviousState, state)
	for i, v := range state {
		b.Neurons[i].Activation = v
	}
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

// NumHidden returns the number of hidden neurons.
func (b *Brain) NumHidden() int {
	h := len(b.Neurons) - b.numInputs - b.numOutputs
	if h < 0 {
		return 0
	}
	return h
}

// NumRecurrent returns the number of recurrent synapses (reading PreviousState from a non-input neuron).
func (b *Brain) NumRecurrent() int {
	count := 0
	for _, c := range b.Connections {
		if c.From >= b.numInputs {
			count++
		}
	}
	return count
}
