package genetics

import (
	"math/rand/v2"
	"testing"
)

// Verifies structural invariants (valid indices, no edges into inputs, recurrence bounds) across heavy mutation.
func TestMutationInvariants(t *testing.T) {
	const (
		numInputs  = 23
		numOutputs = 3
	)
	for _, allowRecurrent := range []bool{false, true} {
		name := "feedforward"
		if allowRecurrent {
			name = "recurrent"
		}
		t.Run(name, func(t *testing.T) {
			rng := rand.New(rand.NewPCG(12345, 67890))
			g := NewInitial(1, numInputs, numOutputs, numInputs+numOutputs, allowRecurrent, 0.2, 0.24, 130, rng)

			for step := 0; step < 300; step++ {
				child := g.Clone(uint64(step + 2))
				child.Mutate(rng, numInputs, numOutputs, allowRecurrent)
				if err := child.Validate(numInputs, numOutputs, allowRecurrent); err != nil {
					t.Fatalf("step %d produced invalid mutated genome: %v", step, err)
				}
				before := child.NeuronCount
				child.PruneDeadHidden(numInputs, numOutputs)
				if child.NeuronCount != before {
					t.Fatalf("step %d left %d dead hidden neurons unpruned", step, before-child.NeuronCount)
				}
				g = child
			}
		})
	}
}

// Verifies developmental pruning removes floating/dead-end/isolated-loop hidden neurons
// while preserving multi-hop chains, recurrent memory loops, and bias-driven pacemaker neurons.
func TestPruneDeadHidden(t *testing.T) {
	const (
		numInputs   = 2
		numOutputs  = 2
		hiddenStart = numInputs + numOutputs // 4
	)
	g := Genome{
		ID:          1,
		NeuronCount: 10,
		Biases:      []float64{0, 0, 0.1, 0.2, 1.1, 1.2, 1.3, 1.4, 1.5, 1.6},
		Herbivory:   1.0,
		Connections: []GeneConnection{
			{From: 0, To: 5, Weight: 0.5},  // dead-end
			{From: 0, To: 6, Weight: 1.0},  // keep: 0 -> 4
			{From: 7, To: 7, Weight: 0.9},  // isolated loop
			{From: 6, To: 8, Weight: 2.0},  // keep: 4 -> 5
			{From: 8, To: 8, Weight: 0.7},  // keep: 5 -> 5
			{From: 8, To: 2, Weight: -1.5}, // keep: 5 -> 2
			{From: 9, To: 3, Weight: 0.8},  // keep: 6 -> 3
		},
	}

	g.PruneDeadHidden(numInputs, numOutputs)

	if g.NeuronCount != hiddenStart+3 {
		t.Fatalf("expected 7 neurons (3 surviving hidden), got %d", g.NeuronCount)
	}
	wantBiases := []float64{0, 0, 0.1, 0.2, 1.3, 1.5, 1.6}
	if len(g.Biases) != len(wantBiases) {
		t.Fatalf("expected %d biases, got %d", len(wantBiases), len(g.Biases))
	}
	for i, wb := range wantBiases {
		if g.Biases[i] != wb {
			t.Fatalf("bias[%d] = %v, want %v", i, g.Biases[i], wb)
		}
	}
	if err := g.Validate(numInputs, numOutputs, true); err != nil {
		t.Fatalf("pruned genome failed validation: %v", err)
	}
	if len(g.Connections) != 5 {
		t.Fatalf("expected 5 surviving connections, got %d: %+v", len(g.Connections), g.Connections)
	}
	// Reject output -> other neuron synapses (prevents motor outputs acting as free interneurons),
	// while permitting motor self-loops when recurrence is enabled.
	outToOther := Genome{
		ID:          2,
		NeuronCount: 6,
		Herbivory:   1.0,
		Connections: []GeneConnection{{From: 3, To: 2, Weight: 0.5}}, // output 3 -> output 2
	}
	if err := outToOther.Validate(2, 2, true); err == nil {
		t.Fatal("expected output -> other neuron synapse to fail validation")
	}
	outSelf := Genome{
		ID:          3,
		NeuronCount: 6,
		Herbivory:   1.0,
		Connections: []GeneConnection{{From: 3, To: 3, Weight: 0.5}}, // output 3 -> output 3
	}
	if err := outSelf.Validate(2, 2, true); err != nil {
		t.Fatalf("expected output self-loop to pass validation when recurrent, got: %v", err)
	}
	if err := outSelf.Validate(2, 2, false); err == nil {
		t.Fatal("expected output self-loop to fail validation when feedforward-only")
	}
}

// Verifies combined genome distance separates distant morphs/diets cleanly.
func TestGenomeDistance(t *testing.T) {
	base := Genome{Herbivory: 0.40, Carrion: 0.10, Carnivory: 0.50, BodySize: 1.0, VisionAngle: 1.4, EyeAngle: 0.4}
	closePred := Genome{Herbivory: 0.25, Carrion: 0.10, Carnivory: 0.65, BodySize: 1.02, VisionAngle: 1.45, EyeAngle: 0.42}
	farHerb := Genome{Herbivory: 0.85, Carrion: 0.10, Carnivory: 0.05, BodySize: 1.0, VisionAngle: 1.4, EyeAngle: 0.4}
	giantWideFOV := Genome{Herbivory: 0.40, Carrion: 0.10, Carnivory: 0.50, BodySize: 1.45, VisionAngle: 2.3, EyeAngle: 1.9}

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

// Verifies positive traits, weights, and biases evolve freely without artificial clamps
// while preserving genuine physical/mathematical invariants.
func TestUnboundedTraitMutation(t *testing.T) {
	rng := rand.New(rand.NewPCG(99, 123))
	g := NewInitial(1, 23, 3, 26, true, 0.25, 0.24, 130, rng)
	g.BodySize = 2.1
	g.Metabolism = 1.2
	g.ReproductionThreshold = 400.0
	g.Connections[0].Weight = 6.5
	g.Biases[23] = -4.2

	for step := 0; step < 100; step++ {
		g.Mutate(rng, 23, 3, true)
		if err := g.Validate(23, 3, true); err != nil {
			t.Fatalf("step %d invalid genome: %v", step, err)
		}
		if g.BodySize <= 0 || g.Metabolism <= 0 || g.ReproductionThreshold <= 0 {
			t.Fatalf("step %d produced non-positive physical trait: size=%v metab=%v repro=%v",
				step, g.BodySize, g.Metabolism, g.ReproductionThreshold)
		}
		if g.VisionAngle < 0 || g.VisionAngle > MaxVisionAngle {
			t.Fatalf("step %d VisionAngle out of [0, MaxVisionAngle]: %v", step, g.VisionAngle)
		}
		if g.EyeAngle < 0 || g.EyeAngle > MaxEyeAngle {
			t.Fatalf("step %d EyeAngle out of [0, MaxEyeAngle]: %v", step, g.EyeAngle)
		}
		if g.MutationRate < dnaCopyNoiseFloor || g.MutationRate > 1.0 {
			t.Fatalf("step %d MutationRate out of [noiseFloor, 1]: %v", step, g.MutationRate)
		}
		if g.ForgetRate < minForgetRate || g.ForgetRate > maxForgetRate || g.LearningRate < minLearningRate || g.LearningRate > maxLearningRate || g.ScentProfile < 0 || g.ScentProfile > 1.0 || g.Armor < 0 || g.Armor > 1.0 ||
			g.ColorR < 0 || g.ColorR > 1.0 || g.ColorG < 0 || g.ColorG > 1.0 || g.ColorB < 0 || g.ColorB > 1.0 {
			t.Fatalf("step %d invalid plasticity/scent/armor/color rates: lr=%v fr=%v scent=%v armor=%v rgb=(%v,%v,%v)",
				step, g.LearningRate, g.ForgetRate, g.ScentProfile, g.Armor, g.ColorR, g.ColorG, g.ColorB)
		}
	}
}

// Verifies addHiddenNeuron attaches a gentle secondary input or self-loop so new hidden units
// start as genuine signal integrators rather than redundant 1-in/1-out pass-through bypasses.
func TestAddHiddenNeuronCreatesIntegrator(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 11))
	g := NewInitial(1, 23, 3, 26, true, 0.05, 0.03, 320, rng)
	beforeNeurons := g.NeuronCount
	g.addHiddenNeuron(rng, 23, 3, true)
	if g.NeuronCount != beforeNeurons+1 {
		t.Fatalf("expected 1 new hidden neuron, got %d -> %d", beforeNeurons, g.NeuronCount)
	}
	h := beforeNeurons
	inDeg, outDeg := 0, 0
	for _, c := range g.Connections {
		if c.To == h {
			inDeg++
		}
		if c.From == h {
			outDeg++
		}
	}
	if inDeg < 2 || outDeg < 1 {
		t.Fatalf("expected new hidden neuron to have inDeg >= 2 and outDeg >= 1, got in=%d out=%d", inDeg, outDeg)
	}
	if err := g.Validate(23, 3, true); err != nil {
		t.Fatalf("genome invalid after addHiddenNeuron: %v", err)
	}
}

// Verifies per-birth weight and bias mutation load stays bounded as brain size grows
// rather than scaling linearly with connection/neuron count.
func TestBrainMutationBudgetScalesWithSize(t *testing.T) {
	const (
		numInputs = 23
		rate      = 0.02
		trials    = 2000
	)
	makeGenome := func(hidden, conns int) Genome {
		neurons := numInputs + 3 + hidden
		biases := make([]float64, neurons)
		edges := make([]GeneConnection, conns)
		for i := range edges {
			edges[i] = GeneConnection{From: i % numInputs, To: numInputs + (i % (3 + hidden)), Weight: 0.5}
		}
		return Genome{
			ID:           1,
			NeuronCount:  neurons,
			Biases:       biases,
			Connections:  edges,
			MutationRate: rate,
			Herbivory:    1.0,
		}
	}

	measure := func(base Genome) (avgWeightMuts, avgBiasMuts float64) {
		rng := rand.New(rand.NewPCG(42, 99))
		wChanged, bChanged := 0, 0
		for i := 0; i < trials; i++ {
			c := base.Clone(uint64(i + 2))
			c.mutateWeightsAndBiases(rng, numInputs, rate)
			for j := range c.Connections {
				if c.Connections[j].Weight != base.Connections[j].Weight {
					wChanged++
				}
			}
			for j := numInputs; j < c.NeuronCount; j++ {
				if c.Biases[j] != base.Biases[j] {
					bChanged++
				}
			}
		}
		return float64(wChanged) / trials, float64(bChanged) / trials
	}

	smallW, smallB := measure(makeGenome(0, 20))
	largeW, largeB := measure(makeGenome(10, 60))

	wantW := rate * weightMutateBudgetScale
	if largeW < wantW*0.80 || largeW > wantW*1.20 {
		t.Fatalf("large brain expected ~%.2f weight muts/birth, got %.2f (small=%.2f)", wantW, largeW, smallW)
	}
	if largeW > smallW*1.25 {
		t.Fatalf("weight mutation load grew with brain size: small=%.2f large=%.2f", smallW, largeW)
	}
	wantB := rate * biasMutateBudgetScale
	if largeB < wantB*0.75 || largeB > wantB*1.25 {
		t.Fatalf("large brain expected ~%.2f bias muts/birth, got %.2f (small=%.2f)", wantB, largeB, smallB)
	}
}
