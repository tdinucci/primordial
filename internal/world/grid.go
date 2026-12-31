package world

import "math"

const defaultGridCellSize = 14.0

// SpatialGrid partitions 2D toroidal space into uniform cells for fast neighbor queries.
type SpatialGrid struct {
	width    float64
	height   float64
	cellW    float64
	cellH    float64
	invCellW float64
	invCellH float64
	cols     int
	rows     int
	cells    [][]int
}

// NewSpatialGrid constructs a reusable spatial hash grid for a world of (width, height).
func NewSpatialGrid(width, height, cellSize float64) *SpatialGrid {
	if cellSize <= 0 {
		cellSize = defaultGridCellSize
	}
	cols := max(1, int(math.Floor(width/cellSize)))
	rows := max(1, int(math.Floor(height/cellSize)))
	cellW := width / float64(cols)
	cellH := height / float64(rows)
	return &SpatialGrid{
		width:    width,
		height:   height,
		cellW:    cellW,
		cellH:    cellH,
		invCellW: 1.0 / cellW,
		invCellH: 1.0 / cellH,
		cols:     cols,
		rows:     rows,
		cells:    make([][]int, cols*rows),
	}
}

// Clear empties all cells while keeping backing slice capacity.
func (g *SpatialGrid) Clear() {
	for i := range g.cells {
		g.cells[i] = g.cells[i][:0]
	}
}

// Insert adds item index idx at world coordinate (x, y).
func (g *SpatialGrid) Insert(idx int, x, y float64) {
	c := g.rowOf(y)*g.cols + g.colOf(x)
	g.cells[c] = append(g.cells[c], idx)
}

func (g *SpatialGrid) colOf(x float64) int {
	cx := int(math.Floor(x * g.invCellW))
	if cx >= 0 && cx < g.cols {
		return cx
	}
	cx %= g.cols
	if cx < 0 {
		cx += g.cols
	}
	return cx
}

func (g *SpatialGrid) rowOf(y float64) int {
	cy := int(math.Floor(y * g.invCellH))
	if cy >= 0 && cy < g.rows {
		return cy
	}
	cy %= g.rows
	if cy < 0 {
		cy += g.rows
	}
	return cy
}

// VisitRange invokes fn for each item index in cells overlapping radius around (x, y).
// Each overlapping cell is visited at most once even on small toroidal worlds.
func (g *SpatialGrid) VisitRange(x, y, radius float64, fn func(idx int)) {
	rX := int(math.Ceil(radius * g.invCellW))
	rY := int(math.Ceil(radius * g.invCellH))
	cx := g.colOf(x)
	cy := g.rowOf(y)

	fullX := 2*rX+1 >= g.cols
	fullY := 2*rY+1 >= g.rows
	if fullX && fullY {
		for _, bucket := range g.cells {
			for _, idx := range bucket {
				fn(idx)
			}
		}
		return
	}

	var startRow, rowCount int
	if fullY {
		startRow, rowCount = 0, g.rows
	} else {
		startRow = cy - rY
		if startRow < 0 {
			startRow = (startRow%g.rows + g.rows) % g.rows
		}
		rowCount = 2*rY + 1
	}

	var startCol, colCount int
	if fullX {
		startCol, colCount = 0, g.cols
	} else {
		startCol = cx - rX
		if startCol < 0 {
			startCol = (startCol%g.cols + g.cols) % g.cols
		}
		colCount = 2*rX + 1
	}

	ry := startRow
	for ny := 0; ny < rowCount; ny++ {
		rowOff := ry * g.cols
		rx := startCol
		for nx := 0; nx < colCount; nx++ {
			for _, idx := range g.cells[rowOff+rx] {
				fn(idx)
			}
			rx++
			if rx == g.cols {
				rx = 0
			}
		}
		ry++
		if ry == g.rows {
			ry = 0
		}
	}
}
