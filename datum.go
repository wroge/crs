package crs

import (
	"embed"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
)

var (
	// WGS84 matches datum/wgs84.txt and spheroid/wgs84.txt.
	// LoadDatum reads those files; this value is the same record for callers
	// that use the variable directly.
	WGS84 = Datum{
		Name: "wgs84",
		EPSG: 6326,
		Spheroid: Spheroid{
			Name: "wgs84",
			EPSG: 7030,
			A:    6378137,
			Fi:   298.257223563,
		},
	}
)

//go:embed datum/*.txt
var datumDir embed.FS

var datumStore sync.Map

func RegisterDatum(d Datum) {
	d.Name = strings.ToLower(d.Name)
	datumStore.Store(d.Name, d)
	resetReverseIndex()
}

func LoadDatum(name string) (d Datum, err error) {
	name = strings.ToLower(name)

	v, ok := datumStore.Load(name)
	if ok {
		return v.(Datum), nil
	}

	defer func() {
		if err == nil {
			datumStore.Store(name, d)
		}
	}()

	file, err := datumDir.Open(fmt.Sprintf("datum/%s.txt", name))
	if err != nil {
		return d, fmt.Errorf("datum not found: %s", name)
	}

	data, err := io.ReadAll(file)
	if err != nil {
		return d, err
	}

	d, err = parseDatum(string(data))
	if err != nil {
		return d, err
	}

	d.Name = name

	return d.withPrimeMeridian().withWGS84Link(), nil
}

func stripComment(line string) string {
	if i := strings.Index(line, "#"); i >= 0 {
		line = line[:i]
	}

	return strings.TrimSpace(line)
}

func asParts(txt string) parts {
	txt = flattenDSL(txt)
	var pp []part

	for _, f := range splitQuoted(txt) {
		key, value, ok := strings.Cut(f, "=")
		if ok {
			pp = append(pp, part{
				key:   strings.Trim(key, "-+"),
				value: value,
			})

			continue
		}

		key, value, ok = strings.Cut(f, ":")
		if ok {
			pp = append(pp, part{
				key:   strings.Trim(key, "-+"),
				value: value,
			})

			continue
		}

		pp = append(pp, part{
			key: strings.Trim(key, "-+"),
		})
	}

	return pp
}

type parts []part

func (pp parts) getPart(find ...string) part {
	for _, part := range pp {
		if slices.Contains(find, part.key) {
			return part
		}
	}

	return part{}
}

func (pp parts) asTransformation() (Transformation, error) {
	var t Transformation

	t.Accuracy, _ = pp.getPart("accuracy").asFloat()
	if code, ok := pp.getPart("epsg").asInt(); ok {
		t.EPSG = code
	}
	if v, ok := pp.getPart("ballpark").asString(); ok {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return Transformation{}, fmt.Errorf("ballpark=%s: %w", v, err)
		}
		t.Ballpark = b
	}
	if name, ok := pp.getPart("name").asString(); ok {
		t.Name = name
	}
	if frame, ok := pp.getPart("frame").asString(); ok {
		t.Frame = strings.ToLower(frame)
	}

	bbox, ok := pp.getPart("bbox").asBoundingBox()
	if ok {
		t.BoundingBox = bbox
	} else {
		t.BoundingBox = World
	}

	targetName, ok := pp.getPart("target").asString()
	if !ok {
		targetName = "wgs84"
	}

	target, err := LoadDatum(targetName)
	if err != nil {
		if _, serr := LoadSpheroid(targetName); serr == nil {
			return Transformation{}, fmt.Errorf("target %q is a spheroid, not a datum", targetName)
		}
		return Transformation{}, err
	}

	if target.Name == "" {
		return Transformation{}, UnsupportedError{
			Err: errors.New("no target"),
		}
	}
	t.Target = &target

	op, err := pp.asOperation()
	if err != nil {
		if errors.As(err, &UnsupportedError{}) {
			return t, nil
		}

		return Transformation{}, err
	}

	t.Operation = op

	return t, nil
}

type part struct {
	key   string
	value string
	err   error
}

func (p part) asString() (string, bool) {
	if p.err != nil || p.value == "" {
		return "", false
	}

	return unquoteToken(p.value), true
}

func (p part) asFloat() (float64, bool) {
	if p.err != nil || p.value == "" {
		return 0, false
	}

	v, err := strconv.ParseFloat(p.value, 64)
	if err != nil {
		return 0, false
	}

	return v, true
}

func (p part) asInt() (int, bool) {
	if p.err != nil || p.value == "" {
		return 0, false
	}

	v, err := strconv.Atoi(p.value)
	if err != nil {
		return 0, false
	}

	return v, true
}

func (pp parts) float(key string) (float64, bool) {
	return pp.getPart(key).asFloat()
}

func (pp parts) floatOrZero(key string) float64 {
	v, _ := pp.float(key)
	return v
}

func (pp parts) hasInverse() bool {
	for _, p := range pp {
		if p.key == "inverse" {
			return true
		}
	}
	return false
}

func (pp parts) asOperation() (Operation, error) {
	opName, ok := pp.getPart("operation").asString()
	if !ok {
		return nil, nil
	}

	var op Operation

	switch opName {
	case "position_vector":
		op = PositionVector{
			Tx: pp.floatOrZero("tx"), Ty: pp.floatOrZero("ty"), Tz: pp.floatOrZero("tz"),
			Rx: pp.floatOrZero("rx"), Ry: pp.floatOrZero("ry"), Rz: pp.floatOrZero("rz"),
			Ds: pp.floatOrZero("ds"),
		}
	case "coordinate_frame":
		op = PositionVector{
			Tx: pp.floatOrZero("tx"), Ty: pp.floatOrZero("ty"), Tz: pp.floatOrZero("tz"),
			Rx: -pp.floatOrZero("rx"), Ry: -pp.floatOrZero("ry"), Rz: -pp.floatOrZero("rz"),
			Ds: pp.floatOrZero("ds"),
		}
	case "horizontal_grid":
		grid, ok := pp.getPart("grid").asString()
		if !ok {
			return nil, fmt.Errorf("horizontal_grid missing grid=")
		}
		op = HorizontalGrid(grid)
	case "vertical_grid":
		grid, ok := pp.getPart("grid").asString()
		if !ok {
			return nil, fmt.Errorf("vertical_grid missing grid=")
		}
		op = VerticalGrid(grid)
	case "vertical_offset":
		op = VerticalOffset{Dh: pp.floatOrZero("dh")}
	case "vertical_offset_and_slope":
		op = VerticalOffsetAndSlope{
			Lat0:     pp.floatOrZero("lat0"),
			Lon0:     pp.floatOrZero("lon0"),
			Dh:       pp.floatOrZero("dh"),
			SlopeLat: pp.floatOrZero("slope_lat"),
			SlopeLon: pp.floatOrZero("slope_lon"),
		}
	case "geocentric_translations":
		op = PositionVector{
			Tx: pp.floatOrZero("tx"), Ty: pp.floatOrZero("ty"), Tz: pp.floatOrZero("tz"),
		}
	case "identity":
		op = Identity{}
	case "longitude_rotation":
		op = LongitudeRotation{Lon: pp.floatOrZero("lon")}
	case "geographic_offset":
		op = GeographicOffset{
			Lat: pp.floatOrZero("lat"),
			Lon: pp.floatOrZero("lon"),
		}
	case "geographic_3d_offset":
		op = Geographic3dOffset{
			Lat: pp.floatOrZero("lat"),
			Lon: pp.floatOrZero("lon"),
			H:   pp.floatOrZero("h"),
		}
	case "molodensky_badekas":
		op = MolodenskyBadekas{
			Tx: pp.floatOrZero("tx"), Ty: pp.floatOrZero("ty"), Tz: pp.floatOrZero("tz"),
			Rx: -pp.floatOrZero("rx"), Ry: -pp.floatOrZero("ry"), Rz: -pp.floatOrZero("rz"),
			Ds: pp.floatOrZero("ds"),
			Px: pp.floatOrZero("px"), Py: pp.floatOrZero("py"), Pz: pp.floatOrZero("pz"),
		}
	case "molodensky_badekas_pv", "molodensky_badekas_pv_geocentric":
		op = MolodenskyBadekas{
			Tx: pp.floatOrZero("tx"), Ty: pp.floatOrZero("ty"), Tz: pp.floatOrZero("tz"),
			Rx: pp.floatOrZero("rx"), Ry: pp.floatOrZero("ry"), Rz: pp.floatOrZero("rz"),
			Ds: pp.floatOrZero("ds"),
			Px: pp.floatOrZero("px"), Py: pp.floatOrZero("py"), Pz: pp.floatOrZero("pz"),
		}
	case "time_specific_position_vector":
		op = TimeSpecificPositionVector{
			Tx: pp.floatOrZero("tx"), Ty: pp.floatOrZero("ty"), Tz: pp.floatOrZero("tz"),
			Rx: pp.floatOrZero("rx"), Ry: pp.floatOrZero("ry"), Rz: pp.floatOrZero("rz"),
			Ds:                  pp.floatOrZero("ds"),
			TransformationEpoch: pp.floatOrZero("epoch"),
		}
	case "time_specific_coordinate_frame":
		op = TimeSpecificPositionVector{
			Tx: pp.floatOrZero("tx"), Ty: pp.floatOrZero("ty"), Tz: pp.floatOrZero("tz"),
			Rx: -pp.floatOrZero("rx"), Ry: -pp.floatOrZero("ry"), Rz: -pp.floatOrZero("rz"),
			Ds:                  pp.floatOrZero("ds"),
			TransformationEpoch: pp.floatOrZero("epoch"),
		}
	case "time_dependent_position_vector":
		op = TimeDependentPositionVector{
			Tx: pp.floatOrZero("tx"), Ty: pp.floatOrZero("ty"), Tz: pp.floatOrZero("tz"),
			Rx: pp.floatOrZero("rx"), Ry: pp.floatOrZero("ry"), Rz: pp.floatOrZero("rz"),
			Ds:             pp.floatOrZero("ds"),
			TxRate:         pp.floatOrZero("dtx"),
			TyRate:         pp.floatOrZero("dty"),
			TzRate:         pp.floatOrZero("dtz"),
			RxRate:         pp.floatOrZero("drx"),
			RyRate:         pp.floatOrZero("dry"),
			RzRate:         pp.floatOrZero("drz"),
			DsRate:         pp.floatOrZero("dds"),
			ReferenceEpoch: pp.floatOrZero("epoch"),
		}
	case "time_dependent_coordinate_frame":
		op = TimeDependentPositionVector{
			Tx: pp.floatOrZero("tx"), Ty: pp.floatOrZero("ty"), Tz: pp.floatOrZero("tz"),
			Rx: -pp.floatOrZero("rx"), Ry: -pp.floatOrZero("ry"), Rz: -pp.floatOrZero("rz"),
			Ds:             pp.floatOrZero("ds"),
			TxRate:         pp.floatOrZero("dtx"),
			TyRate:         pp.floatOrZero("dty"),
			TzRate:         pp.floatOrZero("dtz"),
			RxRate:         -pp.floatOrZero("drx"),
			RyRate:         -pp.floatOrZero("dry"),
			RzRate:         -pp.floatOrZero("drz"),
			DsRate:         pp.floatOrZero("dds"),
			ReferenceEpoch: pp.floatOrZero("epoch"),
		}
	case "coordinate_frame_full_matrix":
		op = CoordinateFrameFullMatrix{
			Tx: pp.floatOrZero("tx"), Ty: pp.floatOrZero("ty"), Tz: pp.floatOrZero("tz"),
			Rx: -pp.floatOrZero("rx"), Ry: -pp.floatOrZero("ry"), Rz: -pp.floatOrZero("rz"),
			Ds: pp.floatOrZero("ds"),
		}
	case "velocity_grid":
		grid, ok := pp.getPart("grid").asString()
		if !ok {
			return nil, fmt.Errorf("velocity_grid missing grid=")
		}
		op = VelocityGrid{
			Grid:  grid,
			Dt:    pp.floatOrZero("dt"),
			Epoch: pp.floatOrZero("epoch"),
		}
	default:
		return nil, UnsupportedError{
			Err: fmt.Errorf("invalid operation: %s", opName),
		}
	}

	if pp.hasInverse() {
		return Inverse{
			Operation: op,
		}, nil
	}

	return op, nil
}

func (p part) asBoundingBox() (BoundingBox, bool) {
	var (
		b   BoundingBox
		err error
	)

	if p.err != nil || p.value == "" {
		return b, false
	}

	for i, v := range strings.Split(p.value, ",") {
		if p.value == "" {
			continue
		}

		switch i {
		case 0:
			b.MinLon, err = strconv.ParseFloat(v, 64)
			if err != nil {
				return b, false
			}
		case 1:
			b.MinLat, err = strconv.ParseFloat(v, 64)
			if err != nil {
				return b, false
			}
		case 2:
			b.MaxLon, err = strconv.ParseFloat(v, 64)
			if err != nil {
				return b, false
			}
		case 3:
			b.MaxLat, err = strconv.ParseFloat(v, 64)
			if err != nil {
				return b, false
			}
		}
	}

	return b, true
}

type Datum struct {
	Name string `json:"name"`
	// EPSG is the datum code, for example 6314 for DHDN.
	// In the datum file it is the epsg token on the header, after the spheroid name:
	// spheroid=bessel1841 epsg=6314. That token is not the ellipsoid code.
	// Zero means the record has no code.
	EPSG int `json:"epsg,omitempty"`
	// PrimeMeridian is degrees east of Greenwich. Zero is Greenwich.
	// Coordinates of this datum are counted from it. A longitude_rotation
	// to the Greenwich sibling uses this value. A rotation that publishes a
	// different meridian keeps its own offset.
	PrimeMeridian   float64          `json:"prime_meridian,omitempty"`
	Spheroid        Spheroid         `json:"spheroid"`
	Transformations []Transformation `json:"transformations"`

	// coordinateEpoch is set by AtEpoch / TransformAt. When hasCoordinateEpoch
	// is false (plain Transform), time-specific Helmerts are excluded from paths.
	coordinateEpoch    float64
	hasCoordinateEpoch bool
	// restricted is set when Restrict removed every transformation. The datum
	// keeps its spheroid for projection and for display. A transformation from
	// it is an error, not a search of the published operations.
	restricted bool
}

func (d Datum) String() string {
	b := build("").add("spheroid", d.Spheroid.Name)
	if d.EPSG != 0 {
		b = b.add("epsg", strconv.Itoa(d.EPSG))
	}
	if pm := d.primeMeridianLongitude(); pm != 0 {
		b = b.add("pm", formatFloat(pm))
	}
	return b.add("", d.Transformations).String()
}

func (d Datum) Restrict(bbox ...BoundingBox) (Datum, error) {
	if len(bbox) == 0 {
		return d, nil
	}

	if len(d.Transformations) == 0 {
		return d, nil
	}

	// Clone so DeleteFunc cannot mutate the cached LoadDatum slice backing array.
	t := slices.DeleteFunc(slices.Clone(d.Transformations), func(t Transformation) bool {
		for _, b := range bbox {
			if !t.BoundingBox.Intersects(b) {
				return true
			}
		}

		return false
	})

	out := Datum{
		Name:               d.Name,
		EPSG:               d.EPSG,
		PrimeMeridian:      d.primeMeridianLongitude(),
		Spheroid:           d.Spheroid,
		coordinateEpoch:    d.coordinateEpoch,
		hasCoordinateEpoch: d.hasCoordinateEpoch,
	}
	if len(t) == 0 {
		out.restricted = true
	} else {
		out.Transformations = t
	}

	return out, nil
}

func (d Datum) closed() error {
	if !d.restricted || len(d.Transformations) > 0 {
		return nil
	}

	name := d.Name
	if name == "" {
		name = "datum"
	}

	return fmt.Errorf("%s: no transformation in the area of use", name)
}

// AtEpoch returns a copy of d with time-dependent operations evaluated at epoch
// (decimal year). TimeDependentPositionVector becomes PositionVector; VelocityGrid
// with a non-zero Epoch gets Dt = epoch - Epoch. Time-specific Helmerts that do
// not match epoch are dropped from the in-memory list (pathfinding also gates them).
func (d Datum) AtEpoch(epoch float64) Datum {
	out := Datum{
		Name:               d.Name,
		EPSG:               d.EPSG,
		PrimeMeridian:      d.primeMeridianLongitude(),
		Spheroid:           d.Spheroid,
		coordinateEpoch:    epoch,
		hasCoordinateEpoch: true,
		restricted:         d.restricted,
	}

	if len(d.Transformations) == 0 {
		return out
	}

	ts := make([]Transformation, 0, len(d.Transformations))
	for _, t := range d.Transformations {
		op := operationAtEpoch(t.Operation, epoch)
		if !timeSpecificAllowed(op, true, epoch) {
			continue
		}

		t.Operation = op
		ts = append(ts, t)
	}

	out.Transformations = ts

	return out
}

func operationAtEpoch(op Operation, epoch float64) Operation {
	switch o := op.(type) {
	case TimeDependentPositionVector:
		return o.at(epoch)
	case Inverse:
		return Inverse{Operation: operationAtEpoch(o.Operation, epoch)}
	case VelocityGrid:
		if o.Epoch != 0 {
			o.Dt = epoch - o.Epoch
		}

		return o
	default:
		return op
	}
}

// minPrimeMeridian skips a longitude_rotation that is a datum shift rather than
// a prime meridian. Tokyo 1892 to Korean 1985 is 10″. Every prime meridian
// here is at least 2°.
const minPrimeMeridian = 0.1

// sameMeridian is one arcsecond. The two Paris longitudes differ by 0.075″,
// so both are this meridian. The Ferro meridian and the MGI 1901 convention
// differ by 14″, so that rotation keeps its published offset.
const sameMeridian = 1.0 / 3600

// primeMeridianLongitude is degrees east of Greenwich for this datum's prime
// meridian. EPSG areas of use are Greenwich-oriented; use lon+primeMeridianLongitude()
// for Contains. A datum file that does not say pm= takes the value from its
// longitude_rotation, once, so Restrict can drop that operation and keep the meridian.
func (d Datum) primeMeridianLongitude() float64 {
	if d.PrimeMeridian != 0 {
		return d.PrimeMeridian
	}

	return primeMeridianOf(d.Transformations)
}

func (d Datum) withPrimeMeridian() Datum {
	if d.PrimeMeridian == 0 {
		d.PrimeMeridian = primeMeridianOf(d.Transformations)
	}

	return d
}

// withMeridian copies t so a longitude_rotation to the Greenwich sibling uses
// the datum meridian. The published offset stays on the stored operation.
func (d Datum) withMeridian(t Transformation) Transformation {
	lr, ok := t.Operation.(LongitudeRotation)
	if !ok {
		return t
	}

	pm := d.primeMeridianLongitude()
	if pm == 0 || math.Abs(lr.Lon-pm) >= sameMeridian {
		return t
	}

	lr.Lon = pm
	t.Operation = lr

	return t
}

// withWGS84Link gives a datum that publishes no operation an explicit ballpark
// link to WGS 84. An empty list is then only what Restrict leaves behind, not a
// silent hub. The prime meridian stays on the datum.
func (d Datum) withWGS84Link() Datum {
	if len(d.Transformations) > 0 || strings.EqualFold(d.Name, "wgs84") {
		return d
	}

	wgs := WGS84
	d.Transformations = []Transformation{{
		Accuracy:    999,
		Ballpark:    true,
		BoundingBox: World,
		Target:      &wgs,
		Operation:   Identity{},
	}}

	return d
}

func primeMeridianOf(ts []Transformation) float64 {
	for _, t := range ts {
		lr, ok := t.Operation.(LongitudeRotation)
		if !ok || math.Abs(lr.Lon) < minPrimeMeridian {
			continue
		}

		return lr.Lon
	}

	return 0
}

func (d Datum) ToWGS84(lon, lat, h float64) (float64, float64, float64, error) {
	return d.toWGS84Visited(lon, lat, h, nil)
}

func (d Datum) toWGS84Visited(lon, lat, h float64, visited map[string]bool) (float64, float64, float64, error) {
	if err := d.closed(); err != nil {
		return 0, 0, 0, err
	}

	if len(d.Transformations) == 0 {
		return lon, lat, h, nil
	}

	if visited == nil {
		visited = make(map[string]bool)
	}

	if visited[d.Name] {
		return 0, 0, 0, UnsupportedError{
			Err: errors.New("datum transformation cycle"),
		}
	}

	visited[d.Name] = true

	defer delete(visited, d.Name)

	glon := lon + d.primeMeridianLongitude()
	var lastErr error
	for _, t := range d.Transformations {
		if !timeSpecificAllowed(t.Operation, d.hasCoordinateEpoch, d.coordinateEpoch) {
			continue
		}

		t = d.withMeridian(t)
		lon0, lat0, h0, err := t.toWGS84Visited(d.Spheroid, lon, lat, h, visited, glon)
		if err != nil {
			lastErr = err
			continue
		}

		return lon0, lat0, h0, nil
	}

	if lastErr != nil {
		return 0, 0, 0, lastErr
	}

	return 0, 0, 0, UnsupportedError{
		Err: errors.New("no valid transformation found"),
	}
}

func (d Datum) FromWGS84(lon0, lat0, h0 float64) (float64, float64, float64, error) {
	return d.fromWGS84Visited(lon0, lat0, h0, nil)
}

func (d Datum) fromWGS84Visited(lon0, lat0, h0 float64, visited map[string]bool) (float64, float64, float64, error) {
	if err := d.closed(); err != nil {
		return 0, 0, 0, err
	}

	if len(d.Transformations) == 0 {
		return lon0, lat0, h0, nil
	}

	if visited == nil {
		visited = make(map[string]bool)
	}

	if visited[d.Name] {
		return 0, 0, 0, UnsupportedError{
			Err: errors.New("datum transformation cycle"),
		}
	}

	visited[d.Name] = true

	defer delete(visited, d.Name)

	var lastErr error
	for _, t := range d.Transformations {
		if !timeSpecificAllowed(t.Operation, d.hasCoordinateEpoch, d.coordinateEpoch) {
			continue
		}

		t = d.withMeridian(t)
		lon, lat, h, err := t.fromWGS84Visited(d.Spheroid, lon0, lat0, h0, visited)
		if err != nil {
			lastErr = err
			continue
		}

		return lon, lat, h, nil
	}

	if lastErr != nil {
		return 0, 0, 0, lastErr
	}

	return 0, 0, 0, UnsupportedError{
		Err: errors.New("no valid transformation found"),
	}
}

func (d Datum) TransformTo(target Datum, lon, lat, h float64) (float64, float64, float64, error) {
	lon, lat, h, _, err := d.TransformToWithAccuracy(target, lon, lat, h)

	return lon, lat, h, err
}

// TransformToWithAccuracy is TransformTo that also reports the accuracy of the
// datum path applied to this point.
func (d Datum) TransformToWithAccuracy(target Datum, lon, lat, h float64) (float64, float64, float64, Accuracy, error) {
	return d.transformTo(target, lon, lat, h)
}

func (d Datum) transformTo(target Datum, lon, lat, h float64) (float64, float64, float64, Accuracy, error) {
	if d.Name == target.Name {
		return lon, lat, h, Accuracy{}, nil
	}
	if err := d.closed(); err != nil {
		return 0, 0, 0, Accuracy{}, err
	}
	if err := target.closed(); err != nil {
		return 0, 0, 0, Accuracy{}, err
	}

	ctx := pathContext{hasEpoch: d.hasCoordinateEpoch || target.hasCoordinateEpoch, epoch: d.coordinateEpoch}
	if target.hasCoordinateEpoch {
		ctx.epoch = target.coordinateEpoch
	}

	return transformPath(d, target, lon, lat, h, ctx)
}
