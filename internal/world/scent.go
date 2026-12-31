package world

import (
	"math"
	"runtime"
	"sync"
)

// Five non-overlapping physical chemical plumes in the world.
// The organism's brain only sees unnamed Chem A..E receptor intensities on its left and right antennae;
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
	ChemEarth    = 4 // Chem E: damp subterranean earth/mineral burrow volatiles
	NumChemicals = 5
)

const (
	// Scent grid resolution (toroidal flat slice sized to match the 520x320 widescreen aspect).
	ScentCols = 104
	ScentRows = 64

	scentDecayFloor       = 0.002
	scentDecayRate        = 0.968
	scentDiffusionRate    = 0.10  // 4-neighbor toroidal plume diffusion per tick so scents form trackable gradients
	decayPlumeDecayRate   = 0.990 // Volatile carrion odor lingers and travels much farther downwind than subtle plant/cuticle scents
	decayPlumeDiffuseRate = 0.20
	earthPlumeDecayRate   = 0.960 // Localized earthy cave/burrow halo (~15u outside rim, strong inside) without flooding open terrain
	earthPlumeDiffuseRate = 0.18
	burrowScentDeposit    = 0.055 // Per-tick subterranean earth volatile emission inside burrows
	burrowScentRimFloor   = 0.50  // Rim cells emit 50% of deep-interior emission so small burrows still form a crisp halo
	antennaAngleRad       = 0.65  // Left/right antenna spread from heading (~37 deg each side)
	antennaReach          = 9.0   // Sampling distance ahead-left / ahead-right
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
	w.rebuildZoneIndex()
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
	solid := w.solidScent
	hasSolid := len(solid) == n

	diffuseChannel := func(c int) {
		src := w.Chemicals[c]
		if len(src) != n {
			return
		}
		if len(w.scentScratch[c]) != n {
			w.scentScratch[c] = make([]float32, n)
		}
		decay := scentDecayRate
		diff := scentDiffusionRate
		switch c {
		case ChemDecay:
			decay = decayPlumeDecayRate
			diff = decayPlumeDiffuseRate
		case ChemEarth:
			decay = earthPlumeDecayRate
			diff = earthPlumeDiffuseRate
		}
		selfWeight := float32((1.0 - diff) * decay)
		neighborWeight := float32((diff * 0.25) * decay)
		const floor = float32(scentDecayFloor)
		dst := w.scentScratch[c]

		for row := 0; row < ScentRows; row++ {
			rowOff := row * ScentCols
			upRow := row - 1
			if upRow < 0 {
				upRow = ScentRows - 1
			}
			downRow := row + 1
			if downRow == ScentRows {
				downRow = 0
			}
			upOff := upRow * ScentCols
			downOff := downRow * ScentCols

			if !hasSolid {
				// Boundary col 0
				v0 := src[rowOff]*selfWeight + (src[rowOff+ScentCols-1]+src[rowOff+1]+src[upOff]+src[downOff])*neighborWeight
				if v0 <= floor {
					dst[rowOff] = 0
				} else {
					dst[rowOff] = v0
				}
				// Interior cols 1 .. ScentCols-2 (no wrap branches)
				for col := 1; col < ScentCols-1; col++ {
					idx := rowOff + col
					v := src[idx]*selfWeight + (src[idx-1]+src[idx+1]+src[upOff+col]+src[downOff+col])*neighborWeight
					if v <= floor {
						dst[idx] = 0
					} else {
						dst[idx] = v
					}
				}
				// Boundary col ScentCols-1
				last := rowOff + ScentCols - 1
				vLast := src[last]*selfWeight + (src[last-1]+src[rowOff]+src[upOff+ScentCols-1]+src[downOff+ScentCols-1])*neighborWeight
				if vLast <= floor {
					dst[last] = 0
				} else {
					dst[last] = vLast
				}
				continue
			}

			for col := 0; col < ScentCols; col++ {
				idx := rowOff + col
				if solid[idx] {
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
				v := selfVal*selfWeight + (lVal+rVal+uVal+dVal)*neighborWeight
				if v <= floor {
					dst[idx] = 0
				} else {
					dst[idx] = v
				}
			}
		}
		w.Chemicals[c], w.scentScratch[c] = dst, src
	}

	if runtime.GOMAXPROCS(0) > 1 {
		var wg sync.WaitGroup
		wg.Add(NumChemicals - 1)
		for c := 1; c < NumChemicals; c++ {
			go func(ch int) {
				defer wg.Done()
				diffuseChannel(ch)
			}(c)
		}
		diffuseChannel(0)
		wg.Wait()
		return
	}

	for c := 0; c < NumChemicals; c++ {
		diffuseChannel(c)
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

// EmitBurrowScent deposits damp subterranean earth volatiles (ChemEarth) across burrow/cave interiors
// so organisms can locate entrances in low light and distinguish sheltered interiors from open night.
func (w *World) EmitBurrowScent() {
	if len(w.SafeZones) == 0 || w.Width <= 0 || w.Height <= 0 {
		return
	}
	const n = ScentCols * ScentRows
	grid := w.Chemicals[ChemEarth]
	if len(grid) != n {
		return
	}
	solid := w.solidScent
	hasSolid := len(solid) == n
	cellW := w.Width / float64(ScentCols)
	cellH := w.Height / float64(ScentRows)

	for _, z := range w.SafeZones {
		bound := z.BoundingRadius()
		if bound <= geomEpsilon {
			continue
		}
		minCol := int(math.Floor((z.X - bound) / cellW))
		maxCol := int(math.Floor((z.X + bound) / cellW))
		minRow := int(math.Floor((z.Y - bound) / cellH))
		maxRow := int(math.Floor((z.Y + bound) / cellH))
		if maxCol-minCol >= ScentCols {
			minCol, maxCol = 0, ScentCols-1
		}
		if maxRow-minRow >= ScentRows {
			minRow, maxRow = 0, ScentRows-1
		}
		deposited := false
		for row := minRow; row <= maxRow; row++ {
			wr := ((row % ScentRows) + ScentRows) % ScentRows
			cy := (float64(wr) + 0.5) * cellH
			rowOff := wr * ScentCols
			for col := minCol; col <= maxCol; col++ {
				wc := ((col % ScentCols) + ScentCols) % ScentCols
				idx := rowOff + wc
				if hasSolid && solid[idx] {
					continue
				}
				cx := (float64(wc) + 0.5) * cellW
				dx, dy := w.Delta(z.X, z.Y, cx, cy)
				depth := z.Depth(dx, dy)
				if depth <= 0 {
					continue
				}
				amt := burrowScentDeposit * (burrowScentRimFloor + (1.0-burrowScentRimFloor)*depth)
				grid[idx] = float32(math.Min(1.0, float64(grid[idx])+amt))
				deposited = true
			}
		}
		if !deposited {
			idx := w.scentCell(z.X, z.Y)
			if !(hasSolid && solid[idx]) {
				grid[idx] = float32(math.Min(1.0, float64(grid[idx])+burrowScentDeposit))
			}
		}
	}
}
