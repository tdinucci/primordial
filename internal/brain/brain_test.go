package brain

import (
	"math"
	"testing"

	"github.com/tdinucci/primordial/internal/genetics"
)

// Verifies synchronous one-step-delayed recurrent semantics and ResetState.
func TestRecurrentSemantics(t *testing.T) {
	// Layout: 0=input, 1=output, 2=hidden.
	// 0 -> 2 (w=1.0), 2 -> 2 (self-loop, w=0.5), 2 -> 1 (w=1.0)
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

	// Tick 0: input drives hidden(2) = tanh(1.0); output(1) reads PreviousState[2] = 0.
	out0 := b.Step([]float64{1.0})[0]
	h0 := math.Tanh(1.0)
	if math.Abs(out0) > 1e-12 || math.Abs(b.State[2]-h0) > 1e-12 {
		t.Fatalf("tick 0: out=%.12f hidden=%.12f, want out=0 hidden=%.12f", out0, b.State[2], h0)
	}

	// Tick 1: input drops to 0; output reads PreviousState[2]=h0 => tanh(h0); hidden retains tanh(0.5*h0).
	out1 := b.Step([]float64{0.0})[0]
	wantOut1 := math.Tanh(h0)
	wantH1 := math.Tanh(0.5 * h0)
	if math.Abs(out1-wantOut1) > 1e-12 || math.Abs(b.State[2]-wantH1) > 1e-12 {
		t.Fatalf("tick 1: out=%.12f hidden=%.12f, want out=%.12f hidden=%.12f", out1, b.State[2], wantOut1, wantH1)
	}

	// ResetState clears working memory.
	b.ResetState()
	if got := b.Step([]float64{0.0})[0]; math.Abs(got) > 1e-12 {
		t.Fatalf("after ResetState = %.12f, want 0", got)
	}
}
