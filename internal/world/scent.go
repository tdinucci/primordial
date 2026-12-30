package world

import "math"

// Four non-overlapping physical chemical plumes in the world.
// The organism's brain only sees unnamed Chem A..D receptor intensities on its left and right antennae;
// evolution and learning must discover what each volatile predicts.
//
// Two passive cuticular odor channels (ChemCuticle1 & ChemCuticle2) weighted by a genome's
// ScentProfile p in [0, 1] (C = amount*(1-p), D = amount*p) separate proximity/density (sum C+D)
// from lineage identity (ratio C:D) — just like RGB separates brightness from color.
const (
	ChemPlant    = 0 // Chem A: living plant foliage volatiles
	ChemDecay    = 1 // Chem B: rotting carcass decay volatiles
	ChemCuticle1 = 2 // Chem C: passive body odor 1 (weighted by 1 - ScentProfile)
	ChemCuticle2 = 3 // Chem D: passive body odor 2 (weighted by ScentProfile)
	NumChemicals = 4
)

const (
	// Scent grid resolution (toroidal flat slice sized to match the 520x320 widescreen aspect).
	ScentCols = 104
	ScentRows = 64

	scentDecayFloor       = 0.002
	scentDecayRate        = 0.968
	scentDiffusionRate    = 0.10  // 4-neighbor toroidal plume diffusion per tick so scents form trackable gradients
	decayPlumeDecayRate   = 0.985 // Volatile carrion odor lingers and travels farther downwind than subtle plant/cuticle scents
	decayPlumeDiffuseRate = 0.18
	antennaAngleRad       = 0.65 // Left/right antenna spread from heading (~37 deg each side)
	antennaReach          = 9.0  // Sampling distance ahead-left / ahead-right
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

// DecayChemicals diffuses and evaporates all chemical plumes smoothly across the toroidal grid.
func (w *World) DecayChemicals() {
	const n = ScentCols * ScentRows
	if len(w.scentScratch) != n {
		w.scentScratch = make([]float32, n)
	}
	const floor = float32(scentDecayFloor)
	for c := 0; c < NumChemicals; c++ {
		src := w.Chemicals[c]
		if len(src) != n {
			continue
		}
		decay := scentDecayRate
		diff := scentDiffusionRate
		if c == ChemDecay {
			decay = decayPlumeDecayRate
			diff = decayPlumeDiffuseRate
		}
		selfWeight := float32((1.0 - diff) * decay)
		neighborWeight := float32((diff * 0.25) * decay)
		dst := w.scentScratch
		for row := 0; row < ScentRows; row++ {
			rowOff := row * ScentCols
			upOff := ((row + ScentRows - 1) % ScentRows) * ScentCols
			downOff := ((row + 1) % ScentRows) * ScentCols
			for col := 0; col < ScentCols; col++ {
				left := col - 1
				if left < 0 {
					left = ScentCols - 1
				}
				right := col + 1
				if right == ScentCols {
					right = 0
				}
				idx := rowOff + col
				v := src[idx]*selfWeight +
					(src[rowOff+left]+src[rowOff+right]+src[upOff+col]+src[downOff+col])*neighborWeight
				if v <= floor {
					dst[idx] = 0
				} else {
					dst[idx] = v
				}
			}
		}
		w.Chemicals[c], w.scentScratch = dst, src
	}
}

// SenseAntennae samples raw chemical concentrations [0, 1] at the organism's left and right antenna tips.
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

// ChemicalAt returns the raw concentration [0, 1] of one chemical channel at (x, y).
func (w *World) ChemicalAt(chem int, x, y float64) float64 {
	if chem < 0 || chem >= NumChemicals {
		return 0
	}
	grid := w.Chemicals[chem]
	if len(grid) != ScentCols*ScentRows {
		return 0
	}
	return float64(grid[w.scentCell(x, y)])
}
