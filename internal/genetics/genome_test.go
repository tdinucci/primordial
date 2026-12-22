package genetics

import (
	"math/rand/v2"
	"testing"
)

// Verifies structural invariants (valid indices, no edges into inputs, recurrence bounds) across heavy mutation.
func TestMutationInvariants(t *testing.T) {
	const (
		numInputs  = 8
		numOutputs = 2
		maxNeurons = 32
	)
	for _, allowRecurrent := range []bool{false, true} {
		name := "feedforward"
		if allowRecurrent {
			name = "recurrent"
		}
		t.Run(name, func(t *testing.T) {
			rng := rand.New(rand.NewPCG(12345, 67890))
			g := NewInitial(1, numInputs, numOutputs, 12, allowRecurrent, 0.2, 0.28, 130, rng)

			for step := 0; step < 500; step++ {
				g.Mutate(rng, numInputs, numOutputs, maxNeurons, allowRecurrent)
				if err := g.Validate(numInputs, numOutputs, allowRecurrent); err != nil {
					t.Fatalf("step %d produced invalid genome: %v", step, err)
				}
			}
		})
	}
}
