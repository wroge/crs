package crs

import (
	"math"
	"testing"
)

func TestGeocentricRoundTrip(t *testing.T) {
	for _, s := range []Spheroid{
		{A: 6378137, Fi: 298.257223563},
		{A: 6378206.4, Fi: 294.978698213898},
		{A: 6378137},
	} {
		for _, lat := range []float64{-90, -89.9999, -45, 0, 30, 60, 89.9999, 90} {
			for _, h := range []float64{-5000, 0, 8848, 20_200_000, 42_164_000} {
				x, y, z := s.GeographicToGeocentric(13, lat, h)
				lon2, lat2, h2 := s.GeocentricToGeographic(x, y, z)
				x2, y2, z2 := s.GeographicToGeocentric(lon2, lat2, h2)

				if d := math.Sqrt((x-x2)*(x-x2) + (y-y2)*(y-y2) + (z-z2)*(z-z2)); d > 1e-6 {
					t.Errorf("%v lat %v h %v: position off by %.3g m", s, lat, h, d)
				}
				if math.Abs(h-h2) > 1e-6 {
					t.Errorf("%v lat %v h %v: height %v", s, lat, h, h2)
				}
			}
		}
	}
}

func TestHelmertInverseIsExact(t *testing.T) {
	const tx, ty, tz, rx, ry, rz, ds = -582, -105, -414, -1.04, -0.35, 3.08, -8.3
	px, py, pz := 2464351.59, -5783466.61, 974809.81
	x, y, z := 3_900_000.0, 900_000.0, 5_000_000.0

	cases := map[string][2]func(x, y, z float64) (float64, float64, float64){
		"helmert": {
			func(x, y, z float64) (float64, float64, float64) {
				return calcHelmert(x, y, z, tx, ty, tz, rx, ry, rz, ds)
			},
			func(x, y, z float64) (float64, float64, float64) {
				return calcHelmertInverse(x, y, z, tx, ty, tz, rx, ry, rz, ds)
			},
		},
		"helmert_exact": {
			func(x, y, z float64) (float64, float64, float64) {
				return calcHelmertExact(x, y, z, tx, ty, tz, rx, ry, rz, ds)
			},
			func(x, y, z float64) (float64, float64, float64) {
				return calcHelmertExactInverse(x, y, z, tx, ty, tz, rx, ry, rz, ds)
			},
		},
		"molodensky_badekas": {
			func(x, y, z float64) (float64, float64, float64) {
				return calcMolodenskyBadekas(x, y, z, tx, ty, tz, rx, ry, rz, ds, px, py, pz)
			},
			func(x, y, z float64) (float64, float64, float64) {
				return calcMolodenskyBadekasInverse(x, y, z, tx, ty, tz, rx, ry, rz, ds, px, py, pz)
			},
		},
	}

	for name, fns := range cases {
		x1, y1, z1 := fns[0](x, y, z)
		x2, y2, z2 := fns[1](x1, y1, z1)
		if d := math.Sqrt((x-x2)*(x-x2) + (y-y2)*(y-y2) + (z-z2)*(z-z2)); d > 1e-6 {
			t.Errorf("%s: round trip off by %.3g m", name, d)
		}
	}
}
