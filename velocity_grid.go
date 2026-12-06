package crs

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"path"
	"strings"
	"sync"
)

// VelocityGrid is PROJ +proj=deformation with a fixed timespan dt (years).
// Grid bands are east/north/up velocities in mm/year (GTG TYPE=VELOCITY).
// When Epoch != 0, Datum.AtEpoch sets Dt = epoch - Epoch.
type VelocityGrid struct {
	Grid  string  `json:"grid"`
	Dt    float64 `json:"dt"`
	Epoch float64 `json:"epoch"`
}

func (v VelocityGrid) String() string {
	return build(v.Type()).addAll(
		"grid", v.Grid,
		"dt", v.Dt,
		"epoch", v.Epoch,
	).String()
}

func (v VelocityGrid) Type() string {
	return "velocity_grid"
}

func (v VelocityGrid) MarshalJSON() ([]byte, error) {
	type plain VelocityGrid
	return json.Marshal(struct {
		Type string `json:"type"`
		plain
	}{v.Type(), plain(v)})
}

// ToTarget implements [Operation]: apply +dt · V in geocentric space.
func (v VelocityGrid) ToTarget(source, target Spheroid, lon, lat, h float64) (float64, float64, float64, error) {
	return v.apply(source, target, lon, lat, h, v.Dt)
}

// FromTarget implements [Operation]: apply −dt · V.
func (v VelocityGrid) FromTarget(source, target Spheroid, lon0, lat0, h0 float64) (float64, float64, float64, error) {
	return v.apply(source, target, lon0, lat0, h0, -v.Dt)
}

func (v VelocityGrid) apply(source, target Spheroid, lon, lat, h, dt float64) (float64, float64, float64, error) {
	if dt == 0 {
		return lon, lat, h, nil
	}
	grid, err := loadVelocityGrid(v.Grid)
	if err != nil {
		return 0, 0, 0, err
	}
	e, n, u, err := grid.Velocity(lon, lat) // mm/year
	if err != nil {
		return 0, 0, 0, err
	}
	// mm/year → m/year
	e *= 0.001
	n *= 0.001
	u *= 0.001

	phi := radian(lat)
	lam := radian(lon)
	sinPhi, cosPhi := math.Sincos(phi)
	sinLam, cosLam := math.Sincos(lam)

	vx := (-sinPhi*cosLam*n - sinLam*e + cosPhi*cosLam*u) * dt
	vy := (-sinPhi*sinLam*n + cosLam*e + cosPhi*sinLam*u) * dt
	vz := (cosPhi*n + sinPhi*u) * dt

	x, y, z := source.GeographicToGeocentric(lon, lat, h)
	lon1, lat1, h1 := target.GeocentricToGeographic(x+vx, y+vy, z+vz)
	return lon1, lat1, h1, nil
}

type velocityGridData struct {
	gridFrame
	File  string
	East  []float32
	North []float32
	Up    []float32
	// Subgrids holds further TIFF directories, finest first.
	Subgrids []*velocityGridData
}

var velocityGridStore sync.Map

func loadVelocityGrid(name string) (grid *velocityGridData, err error) {
	name = gridFilename(name)

	if v, ok := velocityGridStore.Load(name); ok {
		return v.(*velocityGridData), nil
	}

	defer func() {
		if err == nil {
			grid.File = name
			velocityGridStore.Store(name, grid)
		}
	}()

	r, err := openGridReader(name)
	if err != nil {
		return nil, UnsupportedError{
			Err: fmt.Errorf("velocity grid: %s", name),
		}
	}

	defer r.Close() //nolint:errcheck

	switch strings.ToLower(path.Ext(name)) {
	case ".tif":
		return parseVelocityGridTIFF(r)
	default:
		return nil, fmt.Errorf("crs: unsupported velocity grid extension %q", path.Ext(name))
	}
}

// Velocity returns east/north/up in mm/year at (lon, lat) degrees. The finest
// grid that covers the point with valid samples is used.
func (g *velocityGridData) Velocity(lon, lat float64) (east, north, up float64, err error) {
	for _, sg := range g.Subgrids {
		if east, north, up, ok := sg.velocity(lon, lat); ok {
			return east, north, up, nil
		}
	}

	if east, north, up, ok := g.velocity(lon, lat); ok {
		return east, north, up, nil
	}

	return 0, 0, 0, UnsupportedError{
		Err: errors.New("cannot interpolate grid"),
	}
}

func (g *velocityGridData) velocity(lon, lat float64) (east, north, up float64, ok bool) {
	n := g.Columns * g.Rows
	if len(g.East) != n || len(g.North) != n || len(g.Up) != n {
		return 0, 0, 0, false
	}

	c, ok := g.cell(lon, lat)
	if !ok {
		return 0, 0, 0, false
	}

	if east, ok = c.interpolate(g.East); !ok {
		return 0, 0, 0, false
	}

	if north, ok = c.interpolate(g.North); !ok {
		return 0, 0, 0, false
	}

	if up, ok = c.interpolate(g.Up); !ok {
		return 0, 0, 0, false
	}

	return east, north, up, true
}

func parseVelocityGridTIFF(r io.Reader) (*velocityGridData, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}

	p := &tifParser{data: data}
	if err := p.readHeader(); err != nil {
		return nil, err
	}

	var grids []*velocityGridData
	for ifdOff := p.firstIFD; ifdOff != 0; {
		g, next, err := p.readVelocityIFD(ifdOff)
		if err != nil {
			return nil, err
		}
		if g != nil {
			grids = append(grids, g)
		}
		ifdOff = next
	}

	if len(grids) == 0 {
		return nil, UnsupportedError{
			Err: errors.New("no velocity grid directories"),
		}
	}

	finestFirst(grids, func(g *velocityGridData) gridFrame { return g.gridFrame })

	root := grids[len(grids)-1]
	root.Subgrids = grids[:len(grids)-1]

	return root, nil
}

func (p *tifParser) readVelocityIFD(off uint32) (*velocityGridData, uint32, error) {
	tags, next, err := p.readTags(off)
	if err != nil {
		return nil, 0, err
	}

	meta := parseGDALMetadata(p.tagString(tags, 42112))

	switch typ := meta.get("TYPE"); typ {
	case "VELOCITY", "VELOCITY_CARTOGRAPHIC":
		// ok
	case "", "HORIZONTAL_OFFSET", "VERTICAL_OFFSET_GEOGRAPHIC_TO_VERTICAL", "VERTICAL_OFFSET_VERTICAL_TO_VERTICAL":
		return nil, next, nil // skip non-velocity IFDs
	default:
		return nil, next, fmt.Errorf("tiff: unsupported velocity TYPE %q", typ)
	}

	ras, err := p.readRaster(tags, meta)
	if err != nil {
		return nil, next, err
	}

	idx := [3]int{
		meta.band("east_velocity", 0),
		meta.band("north_velocity", 1),
		meta.band("up_velocity", 2),
	}

	var bands [3][]float32
	for i, b := range idx {
		if b >= len(ras.bands) {
			return nil, next, fmt.Errorf("tiff: velocity grid needs 3 samples, got %d", len(ras.bands))
		}

		switch unit := meta.sample(b, "UNITTYPE"); unit {
		case "", "millimetres per year":
		default:
			return nil, next, fmt.Errorf("tiff: unsupported velocity unit %q", unit)
		}

		bands[i] = ras.bands[b]
	}

	return &velocityGridData{
		gridFrame: gridFrame{
			LonUL:   ras.lonUL,
			LatUL:   ras.latUL,
			DLon:    ras.dLon,
			DLat:    ras.dLat,
			Columns: ras.width,
			Rows:    ras.height,
		},
		East:  bands[0],
		North: bands[1],
		Up:    bands[2],
	}, next, nil
}
