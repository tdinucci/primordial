package brain

import (
	"math"
	"testing"

	"github.com/tdinucci/primordial/internal/genetics"
)

// Verifies synchronous discrete-time RNN semantics:
// sensory synapses read current-tick inputs immediately, while internal synapses
// propagate with a clean 1-tick synaptic delay per hop and ResetState clears memory.
func TestSynchronousStepAndRecurrentMemory(t *testing.T) {
	// Layout: 0=input, 1=output, 2=hidden.
	// 0 -> 2 (sensory, w=1.0), 2 -> 2 (self-loop, w=0.5), 2 -> 1 (internal, w=1.0).
	g := genetics.Genome{
		ID:          1,
		NeuronCount: 3,
		Connections: []genetics.GeneConnection{
			{From: 0, To: 2, Weight: 1.0},
			{From: 2, To: 2, Weight: 0.5},
			{From: 2, To: 1, Weight: 1.0},
		},
	}

	b := NewFromGenome(g, 1, 1)
	if got := b.NumRecurrent(); got != 1 {
		t.Fatalf("expected 1 recurrent synapse (self-loop), got %d", got)
	}

	// Tick 0: hidden reads current input (1.0), output reads PreviousState[hidden] (0.0).
	out0 := b.Step([]float64{1.0})[0]
	h0 := math.Tanh(1.0)
	if math.Abs(out0) > 1e-12 || math.Abs(b.State[2]-h0) > 1e-12 {
		t.Fatalf("tick 0: out=%.12f hidden=%.12f, want out=0 hidden=%.12f", out0, b.State[2], h0)
	}

	// Tick 1: input drops to 0; output reads h0, hidden retains tanh(0.5*h0) via self-loop.
	out1 := b.Step([]float64{0.0})[0]
	wantH1 := math.Tanh(0.5 * h0)
	wantOut1 := math.Tanh(h0)
	if math.Abs(out1-wantOut1) > 1e-12 || math.Abs(b.State[2]-wantH1) > 1e-12 {
		t.Fatalf("tick 1: out=%.12f hidden=%.12f, want out=%.12f hidden=%.12f", out1, b.State[2], wantOut1, wantH1)
	}

	// ResetState clears working memory.
	b.ResetState()
	if got := b.Step([]float64{0.0})[0]; math.Abs(got) > 1e-12 {
		t.Fatalf("after ResetState = %.12f, want 0", got)
	}
}

// Verifies direct sensory -> motor reflexes respond on the same tick with zero lag.
func TestDirectReflexImmediate(t *testing.T) {
	g := genetics.Genome{
		ID:          1,
		NeuronCount: 2,
		Connections: []genetics.GeneConnection{{From: 0, To: 1, Weight: 1.5}},
	}
	b := NewFromGenome(g, 1, 1)
	out := b.Step([]float64{0.8})[0]
	want := math.Tanh(1.5 * 0.8)
	if math.Abs(out-want) > 1e-12 {
		t.Fatalf("direct reflex output = %.12f, want %.12f", out, want)
	}
}

// Verifies reward-modulated Hebbian plasticity changes live weights without altering BaseWeights,
// and ForgetRate pulls weights back toward the inherited baseline.
func TestHebbianPlasticity(t *testing.T) {
	g := genetics.Genome{
		ID:           1,
		NeuronCount:  2,
		LearningRate: 0.1,
		ForgetRate:   0.2,
		Connections:  []genetics.GeneConnection{{From: 0, To: 1, Weight: 0.5}},
	}
	b := NewFromGenome(g, 1, 1)
	b.PlasticityEnabled = true

	b.Step([]float64{1.0})
	b.ApplyPlasticity(1.0)
	if b.Connections[0].Weight <= b.BaseWeights[0] {
		t.Fatalf("expected positive reward to strengthen synapse: got %.6f <= %.6f", b.Connections[0].Weight, b.BaseWeights[0])
	}
	if b.BaseWeights[0] != 0.5 {
		t.Fatalf("BaseWeights mutated: got %.6f, want 0.5", b.BaseWeights[0])
	}
	afterLearn := b.Connections[0].Weight
	b.ApplyPlasticity(0.0)
	if b.Connections[0].Weight >= afterLearn {
		t.Fatalf("expected ForgetRate decay toward baseline: got %.6f >= %.6f", b.Connections[0].Weight, afterLearn)
	}
}

// Verifies per-synapse eligibility traces credit recently active synapses when a delayed reward arrives
// several ticks after the stimulus/action has already ended.
func TestEligibilityTraceDelayedReward(t *testing.T) {
	g := genetics.Genome{
		ID:           1,
		NeuronCount:  2,
		LearningRate: 0.1,
		ForgetRate:   0.0,
		Connections:  []genetics.GeneConnection{{From: 0, To: 1, Weight: 0.5}},
	}
	b := NewFromGenome(g, 1, 1)
	b.PlasticityEnabled = true

	// Stimulus & motor response fire for 3 ticks with neutral reward.
	for i := 0; i < 3; i++ {
		b.Step([]float64{1.0})
		b.ApplyPlasticity(0.0)
	}
	if b.Connections[0].Weight != 0.5 {
		t.Fatalf("expected neutral reward not to shift weight, got %.6f", b.Connections[0].Weight)
	}

	// Input goes silent for 8 ticks while approaching the target.
	for i := 0; i < 8; i++ {
		b.Step([]float64{0.0})
		b.ApplyPlasticity(0.0)
	}

	// Reward arrives on tick 9 while pre=0 and post=0: trace should still reinforce the synapse!
	b.Step([]float64{0.0})
	b.ApplyPlasticity(1.0)
	if b.Connections[0].Weight <= 0.505 {
		t.Fatalf("expected delayed reward to strengthen previously active synapse via eligibility trace, got %.6f", b.Connections[0].Weight)
	}
}

// Verifies evolvable neuron biases from Genome drive neuron activation even with zero sensory input.
func TestNeuronBiases(t *testing.T) {
	g := genetics.Genome{
		ID:          1,
		NeuronCount: 2,
		Biases:      []float64{0.0, -1.2},
	}
	b := NewFromGenome(g, 1, 1)
	out := b.Step([]float64{0.0})[0]
	want := math.Tanh(-1.2)
	if math.Abs(out-want) > 1e-12 {
		t.Fatalf("expected biased output %.12f, got %.12f", want, out)
	}
}
