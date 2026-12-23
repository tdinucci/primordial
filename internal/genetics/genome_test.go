package genetics

import (
	"math/rand/v2"
	"testing"
)

// Verifies structural invariants (valid indices, no edges into inputs, recurrence bounds) across heavy mutation.
func TestMutationInvariants(t *testing.T) {
	const (
		numInputs  = 31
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
			a := NewInitial(1, numInputs, numOutputs, 35, allowRecurrent, 0.2, 0.24, 130, rng)
			b := NewInitial(2, numInputs, numOutputs, 35, allowRecurrent, 0.2, 0.24, 130, rng)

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

// Verifies combined genome distance allows closely related O<->P pairs while separating distant morphs/diets.
func TestGenomeDistance(t *testing.T) {
	base := Genome{Herbivory: 0.40, Carrion: 0.10, Carnivory: 0.50, BodySize: 1.0, VisionAngle: 3.0}
	closePred := Genome{Herbivory: 0.25, Carrion: 0.10, Carnivory: 0.65, BodySize: 1.02, VisionAngle: 3.1}
	farHerb := Genome{Herbivory: 0.85, Carrion: 0.10, Carnivory: 0.05, BodySize: 1.0, VisionAngle: 3.0}
	giantWideFOV := Genome{Herbivory: 0.40, Carrion: 0.10, Carnivory: 0.50, BodySize: 1.45, VisionAngle: 5.8}

	if d := base.GenomeDistance(base); d != 0 {
		t.Fatalf("expected self distance 0, got %v", d)
	}
	if d := base.GenomeDistance(closePred); d > 0.36 {
		t.Fatalf("expected close omnivore<->predator distance <= 0.36, got %v", d)
	}
	if d := base.GenomeDistance(farHerb); d <= 0.36 {
		t.Fatalf("expected distant herbivore distance > 0.36, got %v", d)
	}
	if d := base.GenomeDistance(giantWideFOV); d <= 0.36 {
		t.Fatalf("expected giant wide-FOV distance > 0.36 even with identical diet, got %v", d)
	}
}
