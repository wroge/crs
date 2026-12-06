package crs

import (
	"math"
	"testing"
)

// The geoid of a compound CRS is often published for heights of another
// geodetic datum than the horizontal one: GCG2016 for ETRS89/DREF91/2016
// under DB_REF, hBG18 for ETRS89 under BD72. Applied on the horizontal
// datum's heights the result was tens of metres off. PROJ values come from
// cs2cs EPSG:4979 EPSG:<code> with an input height of 100 m.
func TestCompoundGeoidInGridFrame(t *testing.T) {
	cases := []struct {
		name     string
		code     int
		lon, lat float64
		want     float64
		ballpark bool
	}{
		{"DB_REF zone 2 + GNTRANS2016", 9932, 6.5, 51, 54.2765, true},
		{"Belge Lambert 72 + Ostend", 6190, 4.4, 50.8, 57.0490, false},
		{"RGNC91-93 + NGNC08", 9540, 165.5, -21.5, 38.4779, false},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fn, err := TransformWithAccuracy(4979, c.code)
			if err != nil {
				t.Fatal(err)
			}

			x, y, h, acc, err := fn(c.lon, c.lat, 100)
			if err != nil {
				t.Fatal(err)
			}
			if math.Abs(h-c.want) > 0.01 {
				t.Errorf("height %.4f, want %.4f", h, c.want)
			}
			if acc.Ballpark != c.ballpark {
				t.Errorf("accuracy %v, want ballpark %v", acc, c.ballpark)
			}

			back, err := Transform(c.code, 4979)
			if err != nil {
				t.Fatal(err)
			}
			_, _, h0, err := back(x, y, h)
			if err != nil {
				t.Fatal(err)
			}
			if math.Abs(h0-100) > 1e-6 {
				t.Errorf("round trip height %.9f, want 100", h0)
			}
		})
	}
}
