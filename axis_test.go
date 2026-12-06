package crs

import (
	"fmt"
	"path"
	"strconv"
	"strings"
	"testing"
)

// TestNoAxisVariants guards the convention that every projected CRS yields
// east, north. EPSG's south, west and south-west orientated systems are
// exported as their regular method, so no CRS may mirror or swap the axes
// (negative Jacobian), and away from the poles grid north must point north.
func TestNoAxisVariants(t *testing.T) {
	entries, err := epsgDir.ReadDir("epsg")
	if err != nil {
		t.Fatal(err)
	}

	var fails []string
	checked := 0
	for _, e := range entries {
		code, err := strconv.Atoi(strings.TrimSuffix(e.Name(), ".txt"))
		if err != nil {
			continue
		}
		raw, err := epsgDir.ReadFile(path.Join("epsg", e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		switch fieldOf(string(raw), "conversion") {
		case "geographic", "geocentric":
			continue
		}
		c, err := Load(code)
		if err != nil {
			continue
		}
		checked++
		if msg := axisOrientation(c); msg != "" {
			fails = append(fails, fmt.Sprintf("EPSG:%d: %s", code, msg))
		}
	}

	t.Logf("%d projected codes", checked)
	if len(fails) > 0 {
		t.Errorf("%d codes are not east, north:\n%s", len(fails), strings.Join(fails, "\n"))
	}
}

// axisVariant turns a conversion into westing, southing or north, east output.
type axisVariant struct {
	Conversion
	west, south, swap bool
}

func (v axisVariant) FromGeographic(s Spheroid, lon, lat, h float64) (float64, float64, float64) {
	e, n, h := v.Conversion.FromGeographic(s, lon, lat, h)
	if v.west {
		e = -e
	}
	if v.south {
		n = -n
	}
	if v.swap {
		e, n = n, e
	}
	return e, n, h
}

func TestAxisOrientationDetectsVariants(t *testing.T) {
	c, err := Load(25832)
	if err != nil {
		t.Fatal(err)
	}
	if msg := axisOrientation(c); msg != "" {
		t.Fatalf("EPSG:25832: %s", msg)
	}
	for _, v := range []axisVariant{
		{west: true},
		{south: true},
		{west: true, south: true},
		{swap: true},
	} {
		v.Conversion = c.Conversion
		variant := c
		variant.Conversion = v
		if axisOrientation(variant) == "" {
			t.Errorf("west=%v south=%v swap=%v not detected", v.west, v.south, v.swap)
		}
	}
}

func axisOrientation(c CRS) string {
	const d = 1e-4

	s := c.Datum.Spheroid
	pm := c.Datum.primeMeridianLongitude()
	bb := c.BoundingBox
	// Around a pole, grid north legitimately points anywhere.
	nearPole := bb.MaxLat > 89 || bb.MinLat < -89

	for _, p := range samplePoints(bb) {
		lon, lat := p[0]-pm, p[1]
		if lat+d > 90 || lat-d < -90 {
			continue
		}
		e0, n0, _ := c.Conversion.FromGeographic(s, lon, lat, 0)
		e1, n1, _ := c.Conversion.FromGeographic(s, lon+d, lat, 0)
		e2, n2, _ := c.Conversion.FromGeographic(s, lon, lat+d, 0)

		dEdLon, dNdLon := e1-e0, n1-n0
		dEdLat, dNdLat := e2-e0, n2-n0
		if det := dEdLon*dNdLat - dEdLat*dNdLon; !(det > 0) {
			return fmt.Sprintf("axes mirrored or swapped at %.4f,%.4f", p[0], p[1])
		}
		if !nearPole && !(dNdLat > 0) {
			return fmt.Sprintf("grid north points south at %.4f,%.4f", p[0], p[1])
		}
	}

	return ""
}
