package crs

import (
	"fmt"
	"math"
	"path"
	"strconv"
	"strings"
	"testing"
)

// TestGeneratedDatums loads every embedded datum and spheroid. A generated
// file must parse, keep every operation it declares, and point at a spheroid
// and at target datums that themselves load.
func TestGeneratedDatums(t *testing.T) {
	spheroids, err := spheroidDir.ReadDir("spheroid")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range spheroids {
		name := strings.TrimSuffix(e.Name(), ".txt")
		s, err := LoadSpheroid(name)
		if err != nil {
			t.Errorf("spheroid %s: %v", name, err)
			continue
		}
		if s.Name != name || !validSpheroid(s) {
			t.Errorf("spheroid %s: name %q a=%v fi=%v", name, s.Name, s.A, s.Fi)
		}
	}

	entries, err := datumDir.ReadDir("datum")
	if err != nil {
		t.Fatal(err)
	}

	var fails []string
	ballpark := 0
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".txt") {
			continue
		}
		name := strings.TrimSuffix(e.Name(), ".txt")
		raw, err := datumDir.ReadFile(path.Join("datum", e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		d, err := LoadDatum(name)
		if err != nil {
			fails = append(fails, fmt.Sprintf("%s: load: %v", name, err))
			continue
		}
		if name == "wgs84" {
			if msg := checkWGS84Hub(string(raw), d); msg != "" {
				fails = append(fails, "wgs84: "+msg)
			}
			continue
		}
		if msg := checkDatum(name, string(raw), d); msg != "" {
			fails = append(fails, name+": "+msg)
			continue
		}
		if len(d.Transformations) == 1 && d.Transformations[0].Ballpark {
			ballpark++
		}
	}

	t.Logf("%d datums, %d spheroids, %d ballpark-only", len(entries), len(spheroids), ballpark)
	if len(fails) > 0 {
		shown := fails
		if len(shown) > 12 {
			shown = shown[:12]
		}
		t.Errorf("%d datums failed\n%s", len(fails), strings.Join(shown, "\n"))
	}
}

func checkWGS84Hub(raw string, d Datum) string {
	header, _, _ := strings.Cut(raw, "\n")
	if fieldOf(header, "spheroid") != "wgs84" {
		return "file is not spheroid=wgs84"
	}
	if d.Name != "wgs84" || d.Spheroid.Name != "wgs84" || len(d.Transformations) != 0 {
		return fmt.Sprintf("hub name %q spheroid %q operations %d", d.Name, d.Spheroid.Name, len(d.Transformations))
	}
	if len(operationNames(raw)) != 0 {
		return "hub file declares an operation"
	}
	return ""
}

func checkDatum(name, raw string, d Datum) string {
	if d.Name != name {
		return fmt.Sprintf("name %q", d.Name)
	}
	if !validSpheroid(d.Spheroid) {
		return fmt.Sprintf("bad spheroid %q a=%v fi=%v", d.Spheroid.Name, d.Spheroid.A, d.Spheroid.Fi)
	}

	header, _, _ := strings.Cut(raw, "\n")
	if got := fieldOf(header, "spheroid"); got != "" && got != d.Spheroid.Name {
		return fmt.Sprintf("spheroid file %s loaded %s", got, d.Spheroid.Name)
	}

	declared := operationNames(raw)
	if len(declared) == 0 {
		if len(d.Transformations) != 1 || !d.Transformations[0].Ballpark || d.Transformations[0].Operation == nil {
			return fmt.Sprintf("no published operation, got %#v", d.Transformations)
		}
	} else if len(declared) != len(d.Transformations) {
		return fmt.Sprintf("declared %d operations %v, loaded %d", len(declared), declared, len(d.Transformations))
	}

	for i, tr := range d.Transformations {
		if tr.Operation == nil {
			return fmt.Sprintf("operation %d is empty", i)
		}
		if tr.Target == nil || tr.Target.Name == "" {
			return fmt.Sprintf("operation %d has no target", i)
		}
		if _, err := LoadDatum(tr.Target.Name); err != nil {
			return fmt.Sprintf("operation %d target %s: %v", i, tr.Target.Name, err)
		}
	}
	return ""
}

func operationNames(txt string) []string {
	var names []string
	for _, line := range strings.Split(txt, "\n") {
		line = stripComment(line)
		for _, tok := range strings.Fields(line) {
			k, v, ok := strings.Cut(tok, "=")
			if ok && k == "operation" && v != "" {
				names = append(names, v)
			}
		}
	}
	return names
}

func validSpheroid(s Spheroid) bool {
	if s.Name == "" || !(s.A > 0) || math.IsNaN(s.A) || math.IsInf(s.A, 0) {
		return false
	}
	if math.IsNaN(s.Fi) || math.IsInf(s.Fi, 0) || s.Fi < 0 {
		return false
	}
	return true
}

// TestAxisConvention checks the library order on every EPSG code:
// geographic lon, lat, h; geocentric x, y, z; projected east, north, h.
func TestAxisConvention(t *testing.T) {
	entries, err := epsgDir.ReadDir("epsg")
	if err != nil {
		t.Fatal(err)
	}

	var geo, geoc, proj int
	var fails []string
	for _, e := range entries {
		code, err := strconv.Atoi(strings.TrimSuffix(e.Name(), ".txt"))
		if err != nil {
			continue
		}
		raw, err := epsgDir.ReadFile(path.Join("epsg", e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		conv := fieldOf(string(raw), "conversion")
		c, err := Load(code)
		if err != nil {
			fails = append(fails, fmt.Sprintf("EPSG:%d: load: %v", code, err))
			continue
		}
		if got := strings.Fields(fmt.Sprint(c.Conversion))[0]; got != conv {
			fails = append(fails, fmt.Sprintf("EPSG:%d: conversion %s, file %s", code, got, conv))
			continue
		}

		var msg string
		switch conv {
		case "geographic":
			geo++
			msg = geographicAxes(c)
		case "geocentric":
			geoc++
			msg = geocentricAxes(c)
		default:
			proj++
			msg = axisOrientation(c)
		}
		if msg != "" {
			fails = append(fails, fmt.Sprintf("EPSG:%d: %s", code, msg))
		}
	}

	t.Logf("%d geographic, %d geocentric, %d projected", geo, geoc, proj)
	if len(fails) > 0 {
		shown := fails
		if len(shown) > 12 {
			shown = shown[:12]
		}
		t.Errorf("%d codes failed\n%s", len(fails), strings.Join(shown, "\n"))
	}
}

func geographicAxes(c CRS) string {
	s := c.Datum.Spheroid
	const h = 15.0
	for _, p := range [][2]float64{{10, 50}, {-20, -30}, {179, 1}} {
		a, b, gotH := c.Conversion.FromGeographic(s, p[0], p[1], h)
		if math.Abs(a-p[0]) > 1e-9 || math.Abs(b-p[1]) > 1e-9 || math.Abs(gotH-h) > 1e-9 {
			return fmt.Sprintf("conversion returned %.6f, %.6f, %.6f for lon=%.1f lat=%.1f h=%.1f", a, b, gotH, p[0], p[1], h)
		}
	}

	glon, lat, ok := interior(c.BoundingBox)
	if !ok {
		return "no interior point"
	}
	lon := glon - c.Datum.primeMeridianLongitude()
	inA, inB, inC := c.Unit.fromInternal(lon, lat, h, false)

	to := c
	to.Conversion = Geocentric{}
	to.Unit = Metre
	fn, err := c.TransformTo(to)
	if err != nil {
		return "transform: " + err.Error()
	}
	x, y, z, err := fn(inA, inB, inC)
	if err != nil {
		return fmt.Sprintf("transform %.4f %.4f: %v", inA, inB, err)
	}
	wantX, wantY, wantZ := s.GeographicToGeocentric(lon, lat, h)
	if math.Hypot(x-wantX, math.Hypot(y-wantY, z-wantZ)) > 1e-4 {
		return fmt.Sprintf("lon,lat,h became x,y,z (%.3f, %.3f, %.3f), want (%.3f, %.3f, %.3f)", x, y, z, wantX, wantY, wantZ)
	}
	return ""
}

func geocentricAxes(c CRS) string {
	s := c.Datum.Spheroid
	type pt struct {
		lon, lat, h         float64
		signX, signY, signZ int
	}
	// sign 0 means that component is ~0, +1 / -1 means it carries the radius.
	points := []pt{
		{lon: 0, lat: 0, signX: 1},
		{lon: 90, lat: 0, signY: 1},
		{lon: 180, lat: 0, signX: -1},
		{lon: -90, lat: 0, signY: -1},
		{lon: 0, lat: 90, signZ: 1},
		{lon: 0, lat: -90, signZ: -1},
	}
	for _, p := range points {
		x, y, z := c.Conversion.FromGeographic(s, p.lon, p.lat, p.h)
		if msg := ecefSign(p.lon, p.lat, x, y, z, p.signX, p.signY, p.signZ); msg != "" {
			return msg
		}
	}

	x0, y0, z0 := c.Conversion.FromGeographic(s, 0, 0, 0)
	x1, y1, z1 := c.Conversion.FromGeographic(s, 0, 0, 1000)
	r0 := math.Sqrt(x0*x0 + y0*y0 + z0*z0)
	r1 := math.Sqrt(x1*x1 + y1*y1 + z1*z1)
	if math.Abs((r1-r0)-1000) > 1e-4 {
		return fmt.Sprintf("height is not the third axis: radius grew by %.6f m", r1-r0)
	}
	return ""
}

func ecefSign(lon, lat, x, y, z float64, signX, signY, signZ int) string {
	const zero = 1e-2
	checks := []struct {
		name string
		v    float64
		sign int
	}{
		{"x", x, signX},
		{"y", y, signY},
		{"z", z, signZ},
	}
	for _, c := range checks {
		if c.sign == 0 {
			if math.Abs(c.v) > zero {
				return fmt.Sprintf("%s = %.3f at lon=%.0f lat=%.0f, want 0", c.name, c.v, lon, lat)
			}
			continue
		}
		if c.v*float64(c.sign) < 6e6 {
			return fmt.Sprintf("%s = %.3f at lon=%.0f lat=%.0f, want sign %d", c.name, c.v, lon, lat, c.sign)
		}
	}
	return ""
}

func interior(b BoundingBox) (float64, float64, bool) {
	if b.MaxLat < b.MinLat {
		return 0, 0, false
	}
	lat := (b.MinLat + b.MaxLat) / 2
	if lat > 89 {
		lat = math.Min(89, b.MaxLat)
	}
	if lat < -89 {
		lat = math.Max(-89, b.MinLat)
	}
	if lat < b.MinLat || lat > b.MaxLat {
		return 0, 0, false
	}

	var lon float64
	if b.MinLon <= b.MaxLon {
		lon = (b.MinLon + b.MaxLon) / 2
	} else {
		span := (180 - b.MinLon) + (b.MaxLon + 180)
		lon = b.MinLon + 0.5*span
		if lon > 180 {
			lon -= 360
		}
	}
	if !b.Contains(lon, lat) {
		return 0, 0, false
	}
	return lon, lat, true
}
