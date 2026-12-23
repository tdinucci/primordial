package world

import "math"

const (
	// Scent grid resolution (toroidal flat slice sized to match the 520x320 widescreen aspect).
	ScentCols = 104
	ScentRows = 64

	scentDecayFloor        = 0.012
	scentDecayFactor       = 0.968
	scentSideProbeAngleRad = 0.65
	scentSideProbeDist     = 9.0
	scentForwardProbeDist  = 11.0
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

// DepositScent adds a diet-weighted movement/odor deposit across the H/C/P scent channels (capped at 1.0).
func (w *World) DepositScent(x, y, amount, herb, carr, carn float64) {
	n := ScentCols * ScentRows
	if amount <= 0 || len(w.ScentHerb) != n || len(w.ScentCarr) != n || len(w.ScentCarn) != n {
		return
	}
	idx := w.scentCell(x, y)
	add := func(grid []float32, weight float64) {
		if weight <= 0 {
			return
		}
		grid[idx] = float32(math.Min(1.0, float64(grid[idx])+amount*weight))
	}
	add(w.ScentHerb, herb)
	add(w.ScentCarr, carr)
	add(w.ScentCarn, carn)
}

// DecayScent evaporates all three diet-specific scent channels smoothly so recent trails stay clear.
func (w *World) DecayScent() {
	decay := func(grid []float32) {
		for i, v := range grid {
			if v <= scentDecayFloor {
				grid[i] = 0
			} else {
				grid[i] = v * scentDecayFactor
			}
		}
	}
	decay(w.ScentHerb)
	decay(w.ScentCarr)
	decay(w.ScentCarn)
}

// SenseScent samples the H/C/P toroidal scent channels ahead-left, ahead-right, and straight ahead.
func (w *World) SenseScent(x, y, heading float64) (hLR, hFwd, cLR, cFwd, pLR, pFwd float64) {
	n := ScentCols * ScentRows
	if len(w.ScentHerb) != n || len(w.ScentCarr) != n || len(w.ScentCarn) != n {
		return 0, 0, 0, 0, 0, 0
	}
	lx, ly := w.Wrap(x+math.Cos(heading-scentSideProbeAngleRad)*scentSideProbeDist, y+math.Sin(heading-scentSideProbeAngleRad)*scentSideProbeDist)
	rx, ry := w.Wrap(x+math.Cos(heading+scentSideProbeAngleRad)*scentSideProbeDist, y+math.Sin(heading+scentSideProbeAngleRad)*scentSideProbeDist)
	fx, fy := w.Wrap(x+math.Cos(heading)*scentForwardProbeDist, y+math.Sin(heading)*scentForwardProbeDist)
	li := w.scentCell(lx, ly)
	ri := w.scentCell(rx, ry)
	fi := w.scentCell(fx, fy)
	hLR = float64(w.ScentHerb[ri] - w.ScentHerb[li])
	hFwd = float64(w.ScentHerb[fi])
	cLR = float64(w.ScentCarr[ri] - w.ScentCarr[li])
	cFwd = float64(w.ScentCarr[fi])
	pLR = float64(w.ScentCarn[ri] - w.ScentCarn[li])
	pFwd = float64(w.ScentCarn[fi])
	return
}
