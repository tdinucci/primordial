package genetics

import (
	"math/rand/v2"
	"testing"
)

// Verifies structural invariants (valid indices, no edges into inputs, recurrence bounds) across heavy mutation.
func TestMutationInvariants(t *testing.T) {
	const (
		numInputs  = 24
		numOutputs = 4
		maxNeurons = 64
	)
	for _, allowRecurrent := range []bool{false, true} {
		name := "feedforward"
		if allowRecurrent {
			name = "recurrent"
		}
		t.Run(name, func(t *testing.T) {
			rng := rand.New(rand.NewPCG(12345, 67890))
			a := NewInitial(1, numInputs, numOutputs, 28, allowRecurrent, 0.2, 0.24, 130, rng)
			b := NewInitial(2, numInputs, numOutputs, 28, allowRecurrent, 0.2, 0.24, 130, rng)

			for step := 0; step < 300; step++ {
				a.Mutate(rng, numInputs, numOutputs, maxNeurons, allowRecurrent)
				b.Mutate(rng, numInputs, numOutputs, maxNeurons, allowRecurrent)
				child := Crossover(a, b, uint64(step+3), numInputs, numOutputs, allowRecurrent, rng)
				child.Mutate(rng, numInputs, numOutputs, maxNeurons, allowRecurrent)
				if err := child.Validate(numInputs, numOutputs, allowRecurrent); err != nil {
					t.Fatalf("step %d produced invalid crossover/mutated genome: %v", step, err)
				}
				a = child
			}
		})
	}
}
