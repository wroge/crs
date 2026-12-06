package crs

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
)

// TestDatumPaths locks the operation chosen for the grid and vertical cases
// in the PROJ goldens. A later change of accuracy or bbox must show up here
// before it quietly swaps a grid.
func TestDatumPaths(t *testing.T) {
	cases := []struct {
		name            string
		from, to        int
		lon, lat, epoch float64
		want            string
	}{
		{
			name: "horizontal_grid",
			from: 4326, to: 27200,
			lon: 173.70813241, lat: -42.06287211,
			want: "wgs84 -> nzgd49 (inverse horizontal_grid grid=nz_linz_nzgd2kgrid0005.tif)",
		},
		{
			name: "vertical_grid",
			from: 4979, to: 9518,
			lon: -21.0815164, lat: -22.06923813,
			want: "wgs84 -> wgs84_egm2008geoid (inverse vertical_grid grid=Und_min1x1_egm2008_isw=82_WGS84_TideFree)",
		},
		{
			name: "vertical_offset",
			from: 9723, to: 9724,
			lon: 13.63490925, lat: 37.5206217,
			want: "etrs89_genoa1942 -> etrs89_catania1965 (inverse vertical_offset dh=-0.141)",
		},
		{
			name: "velocity_grid",
			from: 9067, to: 4669,
			lon: 21.83319205, lat: 55.66216944, epoch: 2010,
			want: "etrf2000 -> etrs89 (identity) | etrs89 -> etrf2014 (inverse identity) | etrf2014 -> nkg_etrf14 (velocity_grid grid=eur_nkg_nkgrf17vel.tif epoch=2000) | nkg_etrf14 -> lks94 (position_vector tx=0.36749 ty=0.14351 tz=-0.18472)",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := datumHops(c.from, c.to, c.lon, c.lat, c.epoch)
			if err != nil {
				t.Fatal(err)
			}
			if c.want == "" {
				t.Fatalf("lock this path:\n%s", got)
			}
			if got != c.want {
				t.Fatalf("path changed\n got %s\nwant %s", got, c.want)
			}
		})
	}
}

func datumHops(fromCode, toCode int, lon, lat, epoch float64) (string, error) {
	from, err := Load(fromCode)
	if err != nil {
		return "", err
	}
	to, err := Load(toCode)
	if err != nil {
		return "", err
	}
	hasEpoch := epoch != 0
	path, err := findBestPath(from.Datum, to.Datum, lon, lat, nil, pathContext{hasEpoch: hasEpoch, epoch: epoch})
	if err != nil {
		return "", err
	}
	if len(path) < 2 {
		return strings.Join(path, " = "), nil
	}

	var parts []string
	for i := 0; i < len(path)-1; i++ {
		cands := edgesBetween(path[i], path[i+1], lon, lat, nil, pathContext{hasEpoch: hasEpoch, epoch: epoch})
		if len(cands) == 0 {
			parts = append(parts, path[i]+" = "+path[i+1])
			continue
		}
		e := cands[0]
		op := "?"
		owner, err := LoadDatum(e.key.owner)
		if err == nil && e.key.index >= 0 && e.key.index < len(owner.Transformations) {
			op = fmt.Sprint(owner.Transformations[e.key.index].Operation)
			if e.inverse {
				op = "inverse " + op
			}
		}
		parts = append(parts, path[i]+" -> "+path[i+1]+" ("+op+")")
	}
	return strings.Join(parts, " | "), nil
}

// TestDatumStringRoundTrip parses Datum.String back. A grid operation that
// does not survive is dropped as unsupported without an error.
func TestDatumStringRoundTrip(t *testing.T) {
	for _, name := range []string{"dhdn", "nzgd49", "wgs84_egm2008geoid", "luref", "ocotepeque1935", "saba", "rt38stockholm", "db_ref_gntrans2016"} {
		t.Run(name, func(t *testing.T) {
			d, err := LoadDatum(name)
			if err != nil {
				t.Fatal(err)
			}
			got, err := parseDatum(d.String())
			if err != nil {
				t.Fatal(err)
			}
			if got.EPSG != d.EPSG || got.Spheroid.EPSG != d.Spheroid.EPSG {
				t.Fatalf("codes datum %d/%d spheroid %d/%d", got.EPSG, d.EPSG, got.Spheroid.EPSG, d.Spheroid.EPSG)
			}
			if len(got.Transformations) != len(d.Transformations) {
				t.Fatalf("parsed %d operations, want %d:\n%s", len(got.Transformations), len(d.Transformations), d)
			}
			for i, tr := range got.Transformations {
				if fmt.Sprint(tr.Operation) != fmt.Sprint(d.Transformations[i].Operation) {
					t.Errorf("operation %d: got %v, want %v", i, tr.Operation, d.Transformations[i].Operation)
				}
				if tr.Ballpark != d.Transformations[i].Ballpark {
					t.Errorf("operation %d: ballpark %v, want %v", i, tr.Ballpark, d.Transformations[i].Ballpark)
				}
				if tr.Frame != d.Transformations[i].Frame {
					t.Errorf("operation %d: frame %q, want %q", i, tr.Frame, d.Transformations[i].Frame)
				}
				if tr.EPSG != d.Transformations[i].EPSG || tr.Name != d.Transformations[i].Name {
					t.Errorf("operation %d: identity %d %q, want %d %q", i, tr.EPSG, tr.Name, d.Transformations[i].EPSG, d.Transformations[i].Name)
				}
			}
		})
	}
}

func TestVerticalDatumIsNoSteppingStone(t *testing.T) {
	// CGVD28 has geoid operations to NAD83(CSRS), v3 and v4. Without the rule
	// the cheapest NAD83(CSRS)v3 to NAD27 path in Quebec ran through it.
	path := func(from, to string) []string {
		t.Helper()
		f, err := LoadDatum(from)
		if err != nil {
			t.Fatal(err)
		}
		g, err := LoadDatum(to)
		if err != nil {
			t.Fatal(err)
		}
		nodes, err := findBestPath(f, g, -77.1, 50.945, nil, pathContext{})
		if err != nil {
			t.Fatal(err)
		}
		return nodes
	}

	nodes := path("nad83csrsv3", "nad27")
	for _, n := range nodes[1 : len(nodes)-1] {
		if isVerticalDatum(n) {
			t.Fatalf("path %v steps through vertical datum %s", nodes, n)
		}
	}

	// A vertical end point still reaches its frame.
	nodes = path("wgs84", "nad83csrs_canadiangeodeticverticaldatumof2013cgg2013")
	if !slices.Contains(nodes, "nad83csrs") {
		t.Fatalf("path %v does not reach nad83csrs", nodes)
	}
}

func TestRestrictMissReturnsError(t *testing.T) {
	outside := BoundingBox{MinLon: 10, MinLat: 50, MaxLon: 11, MaxLat: 51}
	for _, name := range []string{"bd72", "ntfparis"} {
		d, err := LoadDatum(name)
		if err != nil {
			t.Fatal(err)
		}
		outsideDatum, err := d.Restrict(outside)
		if err != nil {
			t.Fatal(err)
		}
		if len(outsideDatum.Transformations) != 0 {
			t.Fatalf("%s: kept %d operations", name, len(outsideDatum.Transformations))
		}
		if _, _, _, err := outsideDatum.TransformTo(WGS84, 0, 0, 0); err == nil {
			t.Fatalf("%s: transform used a datum with no transformation in the area", name)
		}
	}

	ntf, err := LoadDatum("ntfparis")
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(ntf.PrimeMeridian-2.3372291699999908) > 1e-12 {
		t.Fatalf("prime meridian %v", ntf.PrimeMeridian)
	}
	outsideDatum, err := ntf.Restrict(outside)
	if err != nil {
		t.Fatal(err)
	}
	if outsideDatum.PrimeMeridian != ntf.PrimeMeridian {
		t.Fatalf("Restrict dropped the prime meridian: %v", outsideDatum.PrimeMeridian)
	}
	// Paris longitude -7° is Greenwich about -4.66°, still inside the NTF area.
	if _, _, _, err := ntf.TransformTo(WGS84, -7, 49, 0); err != nil {
		t.Fatal(err)
	}
}

func TestPrimeMeridianOnDatum(t *testing.T) {
	ntf, err := LoadDatum("ntfparis")
	if err != nil {
		t.Fatal(err)
	}
	published := ntf.Transformations[1].Operation.(LongitudeRotation).Lon
	if math.Abs(published-2.33720833333333) > 1e-12 {
		t.Fatalf("published Paris offset %v", published)
	}
	used := ntf.withMeridian(ntf.Transformations[1]).Operation.(LongitudeRotation).Lon
	if used != ntf.PrimeMeridian {
		t.Fatalf("sibling rotation used %v, datum meridian %v", used, ntf.PrimeMeridian)
	}

	mgi, err := LoadDatum("mgiferro")
	if err != nil {
		t.Fatal(err)
	}
	var mgi1901 Transformation
	for _, tr := range mgi.Transformations {
		if tr.Name == "MGI (Ferro) to MGI 1901 (1)" {
			mgi1901 = tr
		}
	}
	if mgi1901.Name != "MGI (Ferro) to MGI 1901 (1)" {
		t.Fatal("missing MGI 1901 rotation")
	}
	published1901 := mgi1901.Operation.(LongitudeRotation).Lon
	used1901 := mgi.withMeridian(mgi1901).Operation.(LongitudeRotation).Lon
	if used1901 != published1901 {
		t.Fatalf("MGI 1901 rotation used %v, published %v", used1901, published1901)
	}

	tokyo, err := LoadDatum("tokyo1892")
	if err != nil {
		t.Fatal(err)
	}
	if tokyo.PrimeMeridian != 0 {
		t.Fatalf("Tokyo 1892 prime meridian %v", tokyo.PrimeMeridian)
	}
}

func TestCompoundDatumUsesHorizontalMeridian(t *testing.T) {
	horiz, err := LoadDatum("ntfparis")
	if err != nil {
		t.Fatal(err)
	}
	comp, err := LoadDatum("ntfparis_nivellementgeneraldelafrance-ign69")
	if err != nil {
		t.Fatal(err)
	}
	if comp.PrimeMeridian != horiz.PrimeMeridian {
		t.Fatalf("compound meridian %v, horizontal %v", comp.PrimeMeridian, horiz.PrimeMeridian)
	}

	vert, err := LoadDatum("nivellementgeneraldelafrance-ign69")
	if err != nil {
		t.Fatal(err)
	}
	if vert.PrimeMeridian != 0 {
		t.Fatalf("vertical datum meridian %v", vert.PrimeMeridian)
	}

	green, err := LoadDatum("etrs89_ostend")
	if err != nil {
		t.Fatal(err)
	}
	if green.PrimeMeridian != 0 {
		t.Fatalf("Greenwich compound meridian %v", green.PrimeMeridian)
	}

	// EPSG:7400 is NTF (Paris) + NGF-IGN69, longitudes in grads from Paris.
	// Greenwich −4.5° lies in the area of use; counted from Paris it is west of −4.87°.
	crs7400, err := Load(7400)
	if err != nil {
		t.Fatal(err)
	}
	fn, err := crs7400.TransformTo(crs7400)
	if err != nil {
		t.Fatal(err)
	}
	parisDeg := -4.5 - horiz.PrimeMeridian
	if _, _, _, err := fn(parisDeg/0.9, 48.0/0.9, 100); err != nil {
		t.Fatal(err)
	}
}

func TestWGSLikeDatumHasLink(t *testing.T) {
	d, err := LoadDatum("xian1980")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Transformations) != 1 || !d.Transformations[0].Ballpark {
		t.Fatalf("link %+v", d.Transformations)
	}
	if _, ok := d.Transformations[0].Operation.(Identity); !ok {
		t.Fatalf("operation %T", d.Transformations[0].Operation)
	}
	if d.Transformations[0].Target == nil || d.Transformations[0].Target.Name != "wgs84" {
		t.Fatalf("target %+v", d.Transformations[0].Target)
	}

	// The link covers the world, so a regional box still selects it.
	got, err := d.Restrict(BoundingBox{MinLon: 10, MinLat: 50, MaxLon: 11, MaxLat: 51})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Transformations) != 1 {
		t.Fatalf("kept %d", len(got.Transformations))
	}
}

func TestHorizontalShiftReportsHeightAccuracy(t *testing.T) {
	// An operation outside the test point keeps dst from being a WGS 84 hub.
	dst := Datum{
		Name:     "hzdst",
		Spheroid: Spheroid{A: 6378137, Fi: 298.257222101},
		Transformations: []Transformation{{
			Accuracy:    1,
			BoundingBox: BoundingBox{MinLon: 0, MinLat: 0, MaxLon: 1, MaxLat: 1},
			Target:      &WGS84,
			Operation:   Identity{},
		}},
	}
	src := Datum{
		Name:     "hzsrc",
		Spheroid: Spheroid{A: 6378388, Fi: 297},
		Transformations: []Transformation{{
			Accuracy:    0.5,
			BoundingBox: World,
			Target:      &dst,
			Operation:   GeographicOffset{},
		}, {
			Accuracy:    2,
			BoundingBox: World,
			Target:      &dst,
			Operation:   PositionVector{Tx: 100},
		}},
	}
	RegisterDatum(dst)
	RegisterDatum(src)

	_, _, h, acc, err := src.transformTo(dst, 10, 50, 100)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(h-100) < 1 {
		t.Fatalf("height stayed on the source ellipsoid: %v", h)
	}
	want := Accuracy{Metres: 2.5}
	if acc != want {
		t.Fatalf("accuracy %s, want %s", acc, want)
	}

	flat := Datum{
		Name:     "hzflat",
		Spheroid: src.Spheroid,
		Transformations: []Transformation{{
			Accuracy:    0.5,
			BoundingBox: World,
			Target:      &dst,
			Operation:   GeographicOffset{},
		}},
	}
	RegisterDatum(flat)
	_, _, _, acc, err = flat.transformTo(dst, 10, 50, 100)
	if err != nil {
		t.Fatal(err)
	}
	if !acc.Ballpark || acc.Metres != 0.5 {
		t.Fatalf("missing height path: %s", acc)
	}

	same := Datum{
		Name:     "hzsame",
		Spheroid: dst.Spheroid,
		Transformations: []Transformation{{
			Accuracy:    0.5,
			BoundingBox: World,
			Target:      &dst,
			Operation:   GeographicOffset{},
		}},
	}
	RegisterDatum(same)
	_, _, h, acc, err = same.transformTo(dst, 10, 50, 100)
	if err != nil {
		t.Fatal(err)
	}
	if acc.Ballpark || acc.Metres != 0.5 || math.Abs(h-100) > 1e-9 {
		t.Fatalf("same ellipsoid height %v accuracy %s", h, acc)
	}
}

func TestTransformationTieKeepsFileOrder(t *testing.T) {
	bd72, err := LoadDatum("bd72")
	if err != nil {
		t.Fatal(err)
	}
	var bd72Names []string
	for _, tr := range bd72.Transformations {
		bd72Names = append(bd72Names, tr.Name)
	}
	if len(bd72Names) < 2 || bd72Names[0] != "BD72 to WGS 84 (3)" || bd72Names[1] != "BD72 to WGS 84 (1)" {
		t.Fatalf("bd72 order %v", bd72Names)
	}

	ntf, err := LoadDatum("ntfparis")
	if err != nil {
		t.Fatal(err)
	}
	var ntfNames []string
	for _, tr := range ntf.Transformations {
		ntfNames = append(ntfNames, tr.Name)
	}
	if len(ntfNames) < 2 || ntfNames[0] != "NTF (Paris) to NTF (1)" || ntfNames[1] != "NTF (Paris) to NTF (2)" {
		t.Fatalf("ntfparis order %v", ntfNames)
	}
}

func TestRegisterDatumReversePath(t *testing.T) {
	bd72, err := LoadDatum("bd72")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := bd72.TransformTo(WGS84, 4.35, 50.85, 0); err != nil {
		t.Fatal(err)
	}

	custom := Datum{
		Name:     "CustomRegister",
		Spheroid: WGS84.Spheroid,
		Transformations: []Transformation{{
			Name:        "custom to wgs84",
			Target:      &WGS84,
			Accuracy:    1,
			BoundingBox: World,
			Operation:   PositionVector{Tx: 100},
		}},
	}
	RegisterDatum(custom)

	loaded, err := LoadDatum("customregister")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Name != "customregister" || len(loaded.Transformations) != 1 {
		t.Fatalf("loaded %+v", loaded)
	}

	const lon, lat = 10.0, 50.0
	movedLon, movedLat, movedH, err := loaded.TransformTo(WGS84, lon, lat, 0)
	if err != nil {
		t.Fatal(err)
	}
	backLon, backLat, backH, err := WGS84.TransformTo(loaded, movedLon, movedLat, movedH)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(backLon-lon) > 1e-7 || math.Abs(backLat-lat) > 1e-7 || math.Abs(backH) > 1e-4 {
		t.Fatalf("round trip (%v,%v,%v)", backLon, backLat, backH)
	}
}
