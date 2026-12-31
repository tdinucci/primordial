package simulation

import (
	"path/filepath"
	"testing"

	"github.com/tdinucci/primordial/internal/experiment"
)

func TestMultiHopMigrationLineageHistoryAndCheckpoint(t *testing.T) {
	cfgA := experiment.DefaultConfig()
	cfgA.ExperimentID = "twilight-cavern"
	cfgA.Seed = 11
	cfgA.Population.InitialSize = 60

	cfgB := experiment.DefaultConfig()
	cfgB.ExperimentID = "desert-oases"
	cfgB.Seed = 22
	cfgB.Population.InitialSize = 40

	cfgC := experiment.DefaultConfig()
	cfgC.ExperimentID = "canyon-maze"
	cfgC.Seed = 33
	cfgC.Population.InitialSize = 40

	engA, err := New(cfgA)
	if err != nil {
		t.Fatalf("New A: %v", err)
	}
	engA.SetNodeName("pi0")

	engB, err := New(cfgB)
	if err != nil {
		t.Fatalf("New B: %v", err)
	}
	engB.SetNodeName("pi3")

	engC, err := New(cfgC)
	if err != nil {
		t.Fatalf("New C: %v", err)
	}
	engC.SetNodeName("pi1")

	for i := 0; i < 10; i++ {
		engA.Step()
		engB.Step()
		engC.Step()
	}

	// 1. Export from pi0 (twilight-cavern) -> import on pi3 (desert-oases) with move-on-ACK.
	popABefore := engA.Population()
	batch1, ids1 := engA.SelectMigrants(4, 20, 0.20)
	if len(batch1.Migrants) != 4 || len(ids1) != 4 {
		t.Fatalf("expected 4 migrants from pi0, got %d", len(batch1.Migrants))
	}
	if engA.Population() != popABefore {
		t.Fatalf("SelectMigrants should not remove organisms before CommitEmigration")
	}

	res1 := engB.ImportMigrants(batch1)
	if res1.Imported != 4 || len(res1.OrganismIDs) != 4 {
		t.Fatalf("expected 4 imported on pi3, got %+v", res1)
	}
	if removed := engA.CommitEmigration(ids1); removed != 4 || engA.Population() != popABefore-4 {
		t.Fatalf("expected CommitEmigration to remove 4, removed=%d pop=%d", removed, engA.Population())
	}

	// Verify arriving lineage remembers pi0 -> pi3.
	detail, ok := engB.InspectOrganism(res1.OrganismIDs[0])
	if !ok {
		t.Fatalf("InspectOrganism failed for imported organism")
	}
	if detail.LineageOrigin.Origin != "migrant" {
		t.Fatalf("expected origin=migrant, got %q", detail.LineageOrigin.Origin)
	}
	if len(detail.LineageOrigin.MigrationPath) != 2 ||
		detail.LineageOrigin.MigrationPath[0].Device != "pi0" ||
		detail.LineageOrigin.MigrationPath[0].Environment != "twilight-cavern" ||
		detail.LineageOrigin.MigrationPath[1].Device != "pi3" ||
		detail.LineageOrigin.MigrationPath[1].Environment != "desert-oases" {
		t.Fatalf("unexpected 2-hop migration path: %+v", detail.LineageOrigin.MigrationPath)
	}

	// 2. Simulate a lineage fork on pi3 descending from the migrant, and verify it inherits pi0 -> pi3.
	var migrantOrg = engB.organisms[len(engB.organisms)-1]
	migrantOrg.Energy = migrantOrg.MaxEnergy
	child := engB.spawnOffspring(migrantOrg)
	// Force a major diet shift to trigger a fork.
	child.Genome.Herbivory, child.Genome.Carrion, child.Genome.Carnivory = 0.0, 0.0, 1.0
	engB.maybeForkLineage(child)
	forkFounder, ok := engB.lineageFounders[child.LineageID]
	if !ok || forkFounder.Origin != "fork" {
		t.Fatalf("expected forked lineage founder, got %+v", forkFounder)
	}
	if len(forkFounder.MigrationPath) != 2 || forkFounder.MigrationPath[0].Device != "pi0" || forkFounder.MigrationPath[1].Device != "pi3" {
		t.Fatalf("expected forked descendant to inherit migration path pi0->pi3, got %+v", forkFounder.MigrationPath)
	}

	// 3. Migrate that descendant from pi3 -> pi1 (canyon-maze) and check 3-hop trail: pi0 -> pi3 -> pi1.
	engB.organisms = append(engB.organisms[:0], child)
	engB.Step()
	batch2, _ := engB.SelectMigrants(1, 1, 1.0)
	res2 := engC.ImportMigrants(batch2)
	if res2.Imported != 1 {
		t.Fatalf("expected 1 imported on pi1, got %+v", res2)
	}
	detailC, ok := engC.InspectOrganism(res2.OrganismIDs[0])
	if !ok {
		t.Fatalf("InspectOrganism on pi1 failed")
	}
	if len(detailC.LineageOrigin.MigrationPath) != 3 ||
		detailC.LineageOrigin.MigrationPath[0].Device != "pi0" ||
		detailC.LineageOrigin.MigrationPath[1].Device != "pi3" ||
		detailC.LineageOrigin.MigrationPath[2].Device != "pi1" {
		t.Fatalf("expected 3-hop path pi0->pi3->pi1, got %+v", detailC.LineageOrigin.MigrationPath)
	}

	// 4. Verify Save/Load preserves MigrationPath identically.
	ckpt := filepath.Join(t.TempDir(), "state.json.gz")
	if err := engC.Save(ckpt); err != nil {
		t.Fatalf("Save: %v", err)
	}
	engC2, err := New(cfgC)
	if err != nil {
		t.Fatalf("New C2: %v", err)
	}
	if err := engC2.Load(ckpt); err != nil {
		t.Fatalf("Load: %v", err)
	}
	detailC2, ok := engC2.InspectOrganism(res2.OrganismIDs[0])
	if !ok || len(detailC2.LineageOrigin.MigrationPath) != 3 ||
		detailC2.LineageOrigin.MigrationPath[0].Device != "pi0" ||
		detailC2.LineageOrigin.MigrationPath[2].Device != "pi1" {
		t.Fatalf("MigrationPath lost across Save/Load: %+v", detailC2.LineageOrigin.MigrationPath)
	}
}
