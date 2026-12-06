package crs

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"path"
	"sort"
	"strings"
	"sync"
)

// VerticalGrid is a geoid / vertical undulation grid (PROJ vgridshift / GTG).
// Grid samples are the geoid undulation N (metres), matching PROJ egm08-style
// grids used with +inv +proj=vgridshift: H = h − N, h = H + N.
type VerticalGrid string

func (vg VerticalGrid) String() string {
	return fmt.Sprintf("%s grid=%s", vg.Type(), string(vg))
}

func (vg VerticalGrid) Type() string {
	return "vertical_grid"
}

func (vg VerticalGrid) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Type string `json:"type"`
		Grid string `json:"grid"`
	}{vg.Type(), string(vg)})
}

// ToTarget implements [Operation]: orthometric → ellipsoidal (h = H + N).
func (vg VerticalGrid) ToTarget(source, target Spheroid, lon, lat, h float64) (float64, float64, float64, error) {
	grid, err := loadVerticalGrid(string(vg))
	if err != nil {
		return 0, 0, 0, err
	}
	n, err := grid.Undulation(lon, lat)
	if err != nil {
		return 0, 0, 0, err
	}
	return lon, lat, h + n, nil
}

// FromTarget implements [Operation]: ellipsoidal → orthometric (H = h − N).
func (vg VerticalGrid) FromTarget(source, target Spheroid, lon0, lat0, h0 float64) (float64, float64, float64, error) {
	grid, err := loadVerticalGrid(string(vg))
	if err != nil {
		return 0, 0, 0, err
	}
	n, err := grid.Undulation(lon0, lat0)
	if err != nil {
		return 0, 0, 0, err
	}
	return lon0, lat0, h0 - n, nil
}

// gridFrame is the georeferencing of a regular lon/lat grid with row 0 at the
// north edge.
type gridFrame struct {
	LonUL   float64 // degrees east at pixel (0,0) center
	LatUL   float64 // degrees north at pixel (0,0) center
	DLon    float64 // degrees per column (east positive)
	DLat    float64 // degrees per row magnitude (southward in TIFF)
	Columns int
	Rows    int
}

// gridCell is a bilinear interpolation cell. idx holds the sample indices of
// the corners (col, row), (col+1, row), (col, row+1) and (col+1, row+1); dx
// and dy are the fractions towards col+1 and row+1.
type gridCell struct {
	idx    [4]int
	dx, dy float64
}

// cell locates (lon, lat). The longitude is also tried shifted by ±360°, so
// grids stored as 0..360° serve -180..180° input. A grid that spans the full
// circle interpolates across its seam.
func (f gridFrame) cell(lon, lat float64) (gridCell, bool) {
	if f.Columns < 2 || f.Rows < 2 || f.DLon <= 0 || f.DLat <= 0 {
		return gridCell{}, false
	}

	row, dy, ok := interpolateIndex((f.LatUL-lat)/f.DLat, f.Rows)
	if !ok {
		return gridCell{}, false
	}

	col0, col1, dx := -1, -1, 0.0

	if math.Abs(float64(f.Columns)*f.DLon-360) < f.DLon*1e-6 {
		colF := math.Mod((lon-f.LonUL)/f.DLon, float64(f.Columns))
		if colF < 0 {
			colF += float64(f.Columns)
		}
		col0 = min(int(colF), f.Columns-1)
		col1 = (col0 + 1) % f.Columns
		dx = colF - float64(col0)
	} else {
		for _, l := range [...]float64{lon, lon - 360, lon + 360} {
			if c, frac, ok := interpolateIndex((l-f.LonUL)/f.DLon, f.Columns); ok {
				col0, col1, dx = c, c+1, frac
				break
			}
		}
	}

	if col0 < 0 {
		return gridCell{}, false
	}

	r0, r1 := row*f.Columns, (row+1)*f.Columns

	return gridCell{idx: [4]int{r0 + col0, r0 + col1, r1 + col0, r1 + col1}, dx: dx, dy: dy}, true
}

// interpolate returns the bilinear value of band in c. It fails when a corner
// is NoData.
func (c gridCell) interpolate(band []float32) (float64, bool) {
	v00 := float64(band[c.idx[0]])
	v10 := float64(band[c.idx[1]])
	v01 := float64(band[c.idx[2]])
	v11 := float64(band[c.idx[3]])

	if math.IsNaN(v00) || math.IsNaN(v10) || math.IsNaN(v01) || math.IsNaN(v11) {
		return 0, false
	}

	return (1-c.dx)*(1-c.dy)*v00 + c.dx*(1-c.dy)*v10 + (1-c.dx)*c.dy*v01 + c.dx*c.dy*v11, true
}

// interpolateValid is interpolate over the corners with data, with the
// weights renormalised, as PROJ does for vertical grids. It fails only when
// all four corners are NoData.
func (c gridCell) interpolateValid(band []float32) (float64, bool) {
	weights := [4]float64{(1 - c.dx) * (1 - c.dy), c.dx * (1 - c.dy), (1 - c.dx) * c.dy, c.dx * c.dy}

	var sum, total float64
	for i, idx := range c.idx {
		v := float64(band[idx])
		if math.IsNaN(v) {
			continue
		}
		sum += v * weights[i]
		total += weights[i]
	}

	if total == 0 {
		return 0, false
	}

	return sum / total, true
}

// finestFirst orders grids from the smallest to the largest cell area.
func finestFirst[G any](grids []G, frame func(G) gridFrame) {
	sort.SliceStable(grids, func(i, j int) bool {
		a, b := frame(grids[i]), frame(grids[j])
		return a.DLon*a.DLat < b.DLon*b.DLat
	})
}

type verticalGridData struct {
	gridFrame
	File   string
	Values []float32 // row-major, TIFF order (row 0 = north)
	// Subgrids holds further TIFF directories, finest first.
	Subgrids []*verticalGridData
}

var verticalGridStore sync.Map

func loadVerticalGrid(name string) (grid *verticalGridData, err error) {
	name = gridFilename(name)

	if v, ok := verticalGridStore.Load(name); ok {
		return v.(*verticalGridData), nil
	}

	defer func() {
		if err == nil {
			grid.File = name
			verticalGridStore.Store(name, grid)
		}
	}()

	r, err := openGridReader(name)
	if err != nil {
		return nil, UnsupportedError{
			Err: fmt.Errorf("grid: %s", name),
		}
	}
	defer r.Close() //nolint:errcheck

	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	return parseVerticalGrid(name, data)
}

// selectableOperation reports whether a datum edge can be chosen.
// EPSG still names legacy .grd vertical grids. Those files are not on the
// grid CDN and are not GeoTIFF or GTX, so the next operation is used.
func selectableOperation(op Operation) bool {
	vg, ok := op.(VerticalGrid)
	if !ok {
		return true
	}
	return strings.ToLower(path.Ext(gridFilename(string(vg)))) != ".grd"
}

func parseVerticalGrid(name string, data []byte) (*verticalGridData, error) {
	if looksLikeTIFF(data) {
		return parseVerticalGridTIFF(bytes.NewReader(data))
	}

	switch strings.ToLower(path.Ext(name)) {
	case ".gtx", ".grd":
		return parseVerticalGridGTX(data)
	case ".tif", ".tiff":
		return nil, fmt.Errorf("crs: %s is not a TIFF vertical grid", name)
	default:
		return nil, fmt.Errorf("crs: unsupported vertical grid extension %q", path.Ext(name))
	}
}

func looksLikeTIFF(data []byte) bool {
	if len(data) < 8 {
		return false
	}
	var order binary.ByteOrder
	switch string(data[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return false
	}
	return order.Uint16(data[2:4]) == 42
}

// parseVerticalGridGTX reads a NOAA GTX geoid grid (big-endian).
// Row 0 of the file is the southern edge. The returned grid uses the same
// north-first layout as a GeoTIFF vertical grid.
func parseVerticalGridGTX(data []byte) (*verticalGridData, error) {
	if len(data) < 40 {
		return nil, fmt.Errorf("gtx: short header")
	}

	yOrigin := math.Float64frombits(binary.BigEndian.Uint64(data[0:8]))
	xOrigin := math.Float64frombits(binary.BigEndian.Uint64(data[8:16]))
	yStep := math.Float64frombits(binary.BigEndian.Uint64(data[16:24]))
	xStep := math.Float64frombits(binary.BigEndian.Uint64(data[24:32]))
	rows := int(int32(binary.BigEndian.Uint32(data[32:36])))
	cols := int(int32(binary.BigEndian.Uint32(data[36:40])))

	if cols <= 0 || rows <= 0 || xStep <= 0 || yStep <= 0 ||
		xOrigin < -360 || xOrigin > 360 || yOrigin < -90 || yOrigin > 90 {
		return nil, fmt.Errorf("gtx: invalid header")
	}
	if xOrigin >= 180 {
		xOrigin -= 360
	}

	if cols > (len(data)-40)/4/rows {
		return nil, fmt.Errorf("gtx: truncated grid")
	}
	n := rows * cols

	values := make([]float32, n)
	for row := range rows {
		src := (rows - 1 - row) * cols
		dst := row * cols
		for col := range cols {
			off := 40 + (src+col)*4
			v := math.Float32frombits(binary.BigEndian.Uint32(data[off : off+4]))
			if gtxNodata(v) {
				v = float32(math.NaN())
			}
			values[dst+col] = v
		}
	}

	return &verticalGridData{
		gridFrame: gridFrame{
			LonUL:   xOrigin,
			LatUL:   yOrigin + float64(rows-1)*yStep,
			DLon:    xStep,
			DLat:    yStep,
			Columns: cols,
			Rows:    rows,
		},
		Values: values,
	}, nil
}

func gtxNodata(v float32) bool {
	return v > 1000 || v < -1000 || v == float32(-88.88880)
}

// Undulation returns geoid undulation N in metres at (lon, lat) degrees. The
// finest grid that covers the point with valid samples is used.
func (g *verticalGridData) Undulation(lon, lat float64) (float64, error) {
	for _, sg := range g.Subgrids {
		if n, ok := sg.undulation(lon, lat); ok {
			return n, nil
		}
	}

	if n, ok := g.undulation(lon, lat); ok {
		return n, nil
	}

	return 0, UnsupportedError{
		Err: errors.New("cannot interpolate grid"),
	}
}

func (g *verticalGridData) undulation(lon, lat float64) (float64, bool) {
	if len(g.Values) != g.Columns*g.Rows {
		return 0, false
	}

	c, ok := g.cell(lon, lat)
	if !ok {
		return 0, false
	}

	return c.interpolateValid(g.Values)
}

// parseVerticalGridTIFF reads a PROJ vertical/geoid GeoTIFF (GTG).
func parseVerticalGridTIFF(r io.Reader) (*verticalGridData, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}

	p := &tifParser{data: data}
	if err := p.readHeader(); err != nil {
		return nil, err
	}

	var grids []*verticalGridData

	for ifdOff := p.firstIFD; ifdOff != 0; {
		g, next, err := p.readVerticalIFD(ifdOff)
		if err != nil {
			return nil, err
		}
		if g != nil {
			grids = append(grids, g)
		}
		ifdOff = next
	}

	if len(grids) == 0 {
		return nil, fmt.Errorf("tiff: no vertical grid directories")
	}

	finestFirst(grids, func(g *verticalGridData) gridFrame { return g.gridFrame })

	root := grids[len(grids)-1]
	root.Subgrids = grids[:len(grids)-1]

	return root, nil
}

func (p *tifParser) readVerticalIFD(off uint32) (*verticalGridData, uint32, error) {
	tags, next, err := p.readTags(off)
	if err != nil {
		return nil, 0, err
	}

	meta := parseGDALMetadata(p.tagString(tags, 42112))
	switch typ := meta.get("TYPE"); typ {
	case "", "VERTICAL_OFFSET_GEOGRAPHIC_TO_VERTICAL", "VERTICAL_OFFSET_VERTICAL_TO_VERTICAL":
		// ok
	case "HORIZONTAL_OFFSET":
		return nil, next, nil // skip horizontal IFDs in mixed files
	default:
		return nil, next, fmt.Errorf("tiff: unsupported vertical TYPE %q", typ)
	}

	switch unit := meta.sample(0, "UNITTYPE"); unit {
	case "", "metre":
	default:
		return nil, next, fmt.Errorf("tiff: unsupported vertical unit %q", unit)
	}

	ras, err := p.readRaster(tags, meta)
	if err != nil {
		return nil, next, err
	}

	return &verticalGridData{
		gridFrame: gridFrame{
			LonUL:   ras.lonUL,
			LatUL:   ras.latUL,
			DLon:    ras.dLon,
			DLat:    ras.dLat,
			Columns: ras.width,
			Rows:    ras.height,
		},
		Values: ras.bands[0],
	}, next, nil
}
