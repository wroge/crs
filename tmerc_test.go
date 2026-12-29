package crs

import (
	"math"
	"testing"
)

func TestTransverseMercatorInverseCoefficients(t *testing.T) {
	// Issue #2 reproducer: PROJ's forward of (6°E, 30°N) in EPSG:32631 (UTM 31N).
	inv, err := Transform(32631, 4326)
	if err != nil {
		t.Fatal(err)
	}

	lon, lat, _, err := inv(789409.6532, 3322575.9044, 0)
	if err != nil {
		t.Fatal(err)
	}

	if math.Abs(lon-6) > 1e-9 || math.Abs(lat-30) > 1e-9 {
		t.Fatalf("EPSG:32631 -> EPSG:4326 got (%.12f, %.12f), want (6, 30)", lon, lat)
	}
}

func TestTransverseMercatorRoundTrip(t *testing.T) {
	// A 2e-12° (~0.2 µm) round-trip bound on WGS 84 stays above O(n⁵) truncation
	// (~1.2e-12°) while catching sign errors in each O(n³) and O(n⁴) inverse
	// Krüger coefficient (h1' n⁴ alone shifts (6°E, 30°N) by ~2.5e-12°).
	cases := []struct {
		code     int
		lon, lat float64
	}{
		{32631, 6, 30},
		{32631, 3, 45},
		{32631, 0, 15},
		{32632, 9, 53.55},
		{32731, 6, -30},
		{27700, -2, 54},
	}

	for _, c := range cases {
		cs, err := Load(c.code)
		if err != nil {
			t.Fatal(err)
		}

		s := cs.Datum.Spheroid
		east, north, _ := cs.Conversion.FromGeographic(s, c.lon, c.lat, 0)
		lon, lat, _ := cs.Conversion.ToGeographic(s, east, north, 0)

		if dlon, dlat := math.Abs(lon-c.lon), math.Abs(lat-c.lat); dlon > 2e-12 || dlat > 2e-12 {
			t.Errorf("EPSG:%d (%.4f, %.4f): round-trip got (%.15f, %.15f), err (%.3e, %.3e)°",
				c.code, c.lon, c.lat, lon, lat, dlon, dlat)
		}
	}
}
