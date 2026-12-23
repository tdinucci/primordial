package world

import "math"

const defaultGridCellSize = 14.0

// SpatialGrid partitions 2D toroidal space into uniform cells for fast neighbor queries.
type SpatialGrid struct {
	width  float64
	height float64
	cellW  float64
	cellH  float64
	cols   int
	rows   int
	cells  [][]int
}

// NewSpatialGrid constructs a reusable spatial hash grid for a world of (width, height).
func NewSpatialGrid(width, height, cellSize float64) *SpatialGrid {
	if cellSize <= 0 {
		cellSize = defaultGridCellSize
	}
	cols := max(1, int(math.Floor(width/cellSize)))
	rows := max(1, int(math.Floor(height/cellSize)))
	return &SpatialGrid{
		width:  width,
		height: height,
		cellW:  width / float64(cols),
		cellH:  height / float64(rows),
		cols:   cols,
		rows:   rows,
		cells:  make([][]int, cols*rows),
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
	cx := int(math.Floor(x/g.cellW)) % g.cols
	if cx < 0 {
		cx += g.cols
	}
	return cx
}

func (g *SpatialGrid) rowOf(y float64) int {
	cy := int(math.Floor(y/g.cellH)) % g.rows
	if cy < 0 {
		cy += g.rows
	}
	return cy
}

// VisitRange invokes fn for each item index in cells overlapping radius around (x, y).
// Each overlapping cell is visited at most once even on small toroidal worlds.
func (g *SpatialGrid) VisitRange(x, y, radius float64, fn func(idx int)) {
	rX := int(math.Ceil(radius / g.cellW))
	rY := int(math.Ceil(radius / g.cellH))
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

	minDY, maxDY := -rY, rY
	if fullY {
		minDY, maxDY = 0, g.rows-1
	}
	minDX, maxDX := -rX, rX
	if fullX {
		minDX, maxDX = 0, g.cols-1
	}

	for dy := minDY; dy <= maxDY; dy++ {
		ry := (cy + dy) % g.rows
		if ry < 0 {
			ry += g.rows
		}
		rowOff := ry * g.cols
		for dx := minDX; dx <= maxDX; dx++ {
			rx := (cx + dx) % g.cols
			if rx < 0 {
				rx += g.cols
			}
			for _, idx := range g.cells[rowOff+rx] {
				fn(idx)
			}
		}
	}
}
