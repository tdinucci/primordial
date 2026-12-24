package world

import "math"

// Five non-overlapping physical chemical plumes in the world.
// The insect's brain only sees unnamed Chem A..E receptor intensities on its left and right antennae;
// it must evolve or learn what each volatile predicts.
//
// Why two insect cuticular channels (ChemCuticle1 & ChemCuticle2)?
// A single channel confounds distance/crowd size with identity (0.2 could be a strong scent far
// away or a weak scent up close). With two channels weighted by a genome's ScentProfile p in [0, 1]
// (D = amount*(1-p), E = amount*p), the sum (D + E) encodes distance/density while the ratio (D : E)
// encodes lineage identity at any distance — just like RGB separates brightness from color.
const (
	ChemPlant    = 0 // Chem A: living plant foliage volatiles
	ChemDecay    = 1 // Chem B: rotting carcass decay volatiles
	ChemHazard   = 2 // Chem C: active hazard toxic/thermal fumes
	ChemCuticle1 = 3 // Chem D: insect cuticular volatile 1 (weighted by 1 - ScentProfile)
	ChemCuticle2 = 4 // Chem E: insect cuticular volatile 2 (weighted by ScentProfile)
	NumChemicals = 5
)

const (
	// Scent grid resolution (toroidal flat slice sized to match the 520x320 widescreen aspect).
	ScentCols = 104
	ScentRows = 64

	scentDecayFloor = 0.012
	scentDecayRate  = 0.968
	antennaAngleRad = 0.65 // Left/right antenna spread from heading (~37 deg each side)
	antennaReach    = 9.0  // Sampling distance ahead-left / ahead-right
)

func (w *World) scentCell(x, y float64) int {
	cx := int(math.Floor((x/w.Width)*float64(ScentCols))) % ScentCols
	if cx < 0 {
		cx += ScentCols
	}
	cy := int(math.Floor((y/w.Height)*float64(ScentRows))) % ScentRows
	if cy < 0 {
		cy += ScentRows
	}
	return cy*ScentCols + cx
}

// DepositChemical adds amount to one chemical plume grid at (x, y), capped at 1.0.
func (w *World) DepositChemical(chem int, x, y, amount float64) {
	if chem < 0 || chem >= NumChemicals || amount <= 0 {
		return
	}
	grid := w.Chemicals[chem]
	if len(grid) != ScentCols*ScentRows {
		return
	}
	idx := w.scentCell(x, y)
	grid[idx] = float32(math.Min(1.0, float64(grid[idx])+amount))
}

// DecayChemicals evaporates all chemical plumes smoothly each tick.
func (w *World) DecayChemicals() {
	for c := 0; c < NumChemicals; c++ {
		grid := w.Chemicals[c]
		for i, v := range grid {
			if v <= scentDecayFloor {
				grid[i] = 0
			} else {
				grid[i] = v * scentDecayRate
			}
		}
	}
}

// SenseAntennae samples raw chemical concentrations [0, 1] at the insect's left and right antenna tips.
func (w *World) SenseAntennae(x, y, heading float64) (left, right [NumChemicals]float64) {
	n := ScentCols * ScentRows
	lx, ly := w.Wrap(x+math.Cos(heading-antennaAngleRad)*antennaReach, y+math.Sin(heading-antennaAngleRad)*antennaReach)
	rx, ry := w.Wrap(x+math.Cos(heading+antennaAngleRad)*antennaReach, y+math.Sin(heading+antennaAngleRad)*antennaReach)
	li := w.scentCell(lx, ly)
	ri := w.scentCell(rx, ry)

	for c := 0; c < NumChemicals; c++ {
		grid := w.Chemicals[c]
		if len(grid) != n {
			continue
		}
		left[c] = float64(grid[li])
		right[c] = float64(grid[ri])
	}
	return left, right
}
