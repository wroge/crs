package crs

import (
	"math"
	"testing"
)

// The ITRF2014 to ETRS89 path runs through time-dependent Helmert hops that
// are not owned by either end point. PROJ values come from
// cs2cs EPSG:7912 EPSG:4937 with the coordinate epoch as fourth input value.
// PROJ realises ETRS89 through ETRF2000, the library through ETRF2014, so a
// few centimetres of difference are expected.
func TestTransformAtReachesIntermediateHops(t *testing.T) {
	cases := []struct {
		epoch, lon, lat float64
	}{
		{2000, 9.999997055, 49.999998486},
		{2020, 9.999991750, 49.999995707},
	}

	var lons []float64
	for _, c := range cases {
		fn, err := TransformAt(7912, 4937, c.epoch)
		if err != nil {
			t.Fatal(err)
		}
		lon, lat, _, err := fn(10, 50, 0)
		if err != nil {
			t.Fatal(err)
		}
		de := (lon - c.lon) * 111320 * math.Cos(50*math.Pi/180)
		dn := (lat - c.lat) * 111200
		if d := math.Hypot(de, dn); d > 0.03 {
			t.Errorf("epoch %v: %.9f %.9f is %.3f m from PROJ", c.epoch, lon, lat, d)
		}
		lons = append(lons, lon)
	}

	if d := math.Abs(lons[1]-lons[0]) * 111320 * math.Cos(50*math.Pi/180); d < 0.2 {
		t.Errorf("epochs 2000 and 2020 differ by only %.3f m", d)
	}
}
