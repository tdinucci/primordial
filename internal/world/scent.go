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

// RebuildObstacleCache precomputes capsule unit axes and the solid-obstacle scent mask
// so chemical diffusion flows around rock walls instead of leaking through them.
func (w *World) RebuildObstacleCache() {
	for i := range w.Obstacles {
		w.Obstacles[i].axisX = math.Cos(w.Obstacles[i].Angle)
		w.Obstacles[i].axisY = math.Sin(w.Obstacles[i].Angle)
	}
	const n = ScentCols * ScentRows
	if len(w.solidScent) != n {
		w.solidScent = make([]bool, n)
	} else {
		clear(w.solidScent)
	}
	if len(w.Obstacles) == 0 || w.Width <= 0 || w.Height <= 0 {
		return
	}
	cellW := w.Width / float64(ScentCols)
	cellH := w.Height / float64(ScentRows)
	for row := 0; row < ScentRows; row++ {
		cy := (float64(row) + 0.5) * cellH
		rowOff := row * ScentCols
		for col := 0; col < ScentCols; col++ {
			cx := (float64(col) + 0.5) * cellW
			if w.InObstacle(cx, cy) {
				w.solidScent[rowOff+col] = true
			}
		}
	}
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
	if len(w.solidScent) == len(grid) && w.solidScent[idx] {
		return
	}
	grid[idx] = float32(math.Min(1.0, float64(grid[idx])+amount))
}

// DecayChemicals diffuses and evaporates all chemical plumes smoothly across the toroidal grid.
// Solid obstacle cells act as impermeable reflecting walls so scents flow around ridges rather than through them.
func (w *World) DecayChemicals() {
	const n = ScentCols * ScentRows
	if len(w.scentScratch) != n {
		w.scentScratch = make([]float32, n)
	}
	solid := w.solidScent
	hasSolid := len(solid) == n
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
				idx := rowOff + col
				if hasSolid && solid[idx] {
					dst[idx] = 0
					continue
				}
				left := col - 1
				if left < 0 {
					left = ScentCols - 1
				}
				right := col + 1
				if right == ScentCols {
					right = 0
				}
				selfVal := src[idx]
				lIdx := rowOff + left
				rIdx := rowOff + right
				uIdx := upOff + col
				dIdx := downOff + col
				lVal, rVal, uVal, dVal := src[lIdx], src[rIdx], src[uIdx], src[dIdx]
				if hasSolid {
					if solid[lIdx] {
						lVal = selfVal
					}
					if solid[rIdx] {
						rVal = selfVal
					}
					if solid[uIdx] {
						uVal = selfVal
					}
					if solid[dIdx] {
						dVal = selfVal
					}
				}
				v := selfVal*selfWeight + (lVal+rVal+uVal+dVal)*neighborWeight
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
// If a solid rock wall lies between the organism's head and an antenna tip, that antenna falls back
// to sampling the organism's own head cell so smell cannot pass through solid rock walls.
func (w *World) SenseAntennae(x, y, heading float64) (left, right [NumChemicals]float64) {
	n := ScentCols * ScentRows
	lx, ly := w.Wrap(x+math.Cos(heading-antennaAngleRad)*antennaReach, y+math.Sin(heading-antennaAngleRad)*antennaReach)
	rx, ry := w.Wrap(x+math.Cos(heading+antennaAngleRad)*antennaReach, y+math.Sin(heading+antennaAngleRad)*antennaReach)
	if w.ObstacleBlocksSegment(x, y, lx, ly) {
		lx, ly = x, y
	}
	if w.ObstacleBlocksSegment(x, y, rx, ry) {
		rx, ry = x, y
	}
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
