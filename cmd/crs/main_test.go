package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/wroge/crs"
)

func TestInfoBelgium(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"info", "31300"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d, stderr %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "lambert_conformal_conic_2sp_belgium") {
		t.Fatalf("stdout %q", stdout.String())
	}
	if strings.Contains(stdout.String(), "a=6378388") {
		t.Fatalf("crs info expanded the datum: %q", stdout.String())
	}
}

func TestInfoDatumAndSpheroid(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"info", "datum", "bd72"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d, stderr %s", code, stderr.String())
	}
	got := stdout.String()
	for _, want := range []string{
		"spheroid=international1924",
		"epsg=6313",
		"operation=position_vector",
		"epsg=15929",
		`name="BD72 to WGS 84 (3)"`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %q", want, got)
		}
	}
	if strings.Contains(got, "a=") {
		t.Fatalf("datum info expanded the spheroid: %q", got)
	}

	stdout.Reset()
	stderr.Reset()
	code = run([]string{"info", "spheroid", "international1924"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d, stderr %s", code, stderr.String())
	}
	s, err := crs.LoadSpheroid("international1924")
	if err != nil {
		t.Fatal(err)
	}
	if stdout.String() != s.String()+"\n" {
		t.Fatalf("got %q want %q", stdout.String(), s.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code = run([]string{"info", "datum", "missing-datum"}, strings.NewReader(""), &stdout, &stderr); code != 2 {
		t.Fatalf("exit %d, stderr %s", code, stderr.String())
	}
}

func TestInfoDatumBBox(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"info", "datum", "bd72", "-bbox", "4,50,5,51"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d, stderr %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "operation=position_vector") {
		t.Fatalf("inside bbox dropped the datum ops: %q", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = run([]string{"info", "-bbox", "10,50,11,51", "datum", "bd72"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d, stderr %s", code, stderr.String())
	}
	if strings.Contains(stdout.String(), "operation=") {
		t.Fatalf("outside bbox kept a transformation: %q", stdout.String())
	}
	if !strings.Contains(stdout.String(), "spheroid=international1924") {
		t.Fatalf("spheroid dropped: %q", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code = run([]string{"info", "spheroid", "international1924", "-bbox", "4,50,5,51"}, strings.NewReader(""), &stdout, &stderr); code != 2 {
		t.Fatalf("exit %d", code)
	}
}

func TestPrettyDatum(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"info", "datum", "bd72", "-pretty"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d, stderr %s", code, stderr.String())
	}
	got := stdout.String()
	if !strings.HasPrefix(got, "datum=bd72\n  epsg=6313\n  spheroid=international1924\n\n  operation=position_vector") {
		t.Fatalf("stdout %q", got)
	}
	if strings.Count(got, "\n\n") != 3 {
		t.Fatalf("want 3 transformation blocks, stdout %q", got)
	}
	if !strings.Contains(got, "epsg=15929") || !strings.Contains(got, "name=BD72 to WGS 84 (3)") {
		t.Fatalf("missing transformation identity: %q", got)
	}
	if strings.Contains(got, "operation=operation=") {
		t.Fatalf("doubled operation key: %q", got)
	}

	stdout.Reset()
	stderr.Reset()
	code = run([]string{"info", "-pretty", "datum", "nad83", "-bbox", "-67.75,44.56,-63.7,48.07"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d, stderr %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "\n\n  operation=horizontal_grid") || !strings.Contains(stdout.String(), "\n    grid=") || strings.Contains(stdout.String(), "operation=operation=") {
		t.Fatalf("stdout %q", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = run([]string{"info", "spheroid", "international1924", "-pretty"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d, stderr %s", code, stderr.String())
	}
	if stdout.String() != "spheroid=international1924\n  a=6378388\n  fi=297\n  epsg=7022\n" {
		t.Fatalf("stdout %q", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = run([]string{"info", "31300", "-pretty"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d, stderr %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "\ndatum=bd72\n  epsg=6313\n  spheroid=international1924\n") {
		t.Fatalf("stdout %q", stdout.String())
	}
}

func TestExpandNames(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"info", "datum", "bd72", "-expand"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d, stderr %s", code, stderr.String())
	}
	got := stdout.String()
	if strings.Contains(got, "spheroid=") || !strings.Contains(got, "a=6378388") || !strings.Contains(got, "fi=297") {
		t.Fatalf("stdout %q", got)
	}
	if !strings.Contains(got, "operation=position_vector") {
		t.Fatalf("stdout %q", got)
	}

	stdout.Reset()
	stderr.Reset()
	code = run([]string{"info", "31300", "-expand"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d, stderr %s", code, stderr.String())
	}
	got = stdout.String()
	if strings.Contains(got, "datum=bd72") || strings.Contains(got, "spheroid=") {
		t.Fatalf("names were kept: %q", got)
	}
	if !strings.Contains(got, "a=6378388") || !strings.Contains(got, "fi=297") || !strings.Contains(got, "operation=position_vector") {
		t.Fatalf("stdout %q", got)
	}

	stdout.Reset()
	stderr.Reset()
	code = run([]string{"info", "31300", "-expand", "-pretty"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d, stderr %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "datum=bd72\n  epsg=6313\n  spheroid=international1924\n    a=6378388\n    fi=297\n    epsg=7022\n\n  operation=position_vector\n    epsg=15929\n    name=BD72 to WGS 84 (3)\n    tx=") {
		t.Fatalf("stdout %q", stdout.String())
	}
}

func TestInfoDefinitionString(t *testing.T) {
	const def = "conversion=transverse_mercator eastf=500000.0 lonf=9.0 scale=0.9996 datum=wgs84 unit=m bbox=6,0,12,84"
	var stdout, stderr bytes.Buffer
	code := run([]string{"info", def}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d, stderr %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "transverse_mercator") {
		t.Fatalf("stdout %q", stdout.String())
	}
}

func TestTransformMatchesLibrary(t *testing.T) {
	fn, err := crs.Transform(4326, 32632)
	if err != nil {
		t.Fatal(err)
	}
	east, north, h, err := fn(10, 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	want := formatPoint(east, north, h, false, 0) + "\n"

	var stdout, stderr bytes.Buffer
	code := run([]string{"transform", "4326", "32632"}, strings.NewReader("10 50\n"), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d, stderr %s", code, stderr.String())
	}
	if stdout.String() != want {
		t.Fatalf("got %q want %q", stdout.String(), want)
	}
}

func TestTransformRounds(t *testing.T) {
	fn, err := crs.Transform(4326, 32632)
	if err != nil {
		t.Fatal(err)
	}
	fn = fn.Round(2)
	east, north, h, err := fn(10, 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	want := formatPoint(east, north, h, true, 2) + "\n"

	var stdout, stderr bytes.Buffer
	code := run([]string{"transform", "-d", "2", "4326", "32632"}, strings.NewReader("10 50 0\n"), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d, stderr %s", code, stderr.String())
	}
	if stdout.String() != want {
		t.Fatalf("got %q want %q", stdout.String(), want)
	}
}

func TestTransformAtEpoch(t *testing.T) {
	fn, err := crs.TransformAt(4326, 4258, 2014.81)
	if err != nil {
		t.Fatal(err)
	}
	lon, lat, h, err := fn(10, 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	want := formatPoint(lon, lat, h, false, 0) + "\n"

	var stdout, stderr bytes.Buffer
	code := run([]string{"transform", "-epoch", "2014.81", "4326", "4258"}, strings.NewReader("10 50 0\n"), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d, stderr %s", code, stderr.String())
	}
	if stdout.String() != want {
		t.Fatalf("got %q want %q", stdout.String(), want)
	}
}

func TestPointFailureContinues(t *testing.T) {
	fn, err := crs.Transform(4326, 32632)
	if err != nil {
		t.Fatal(err)
	}
	east, north, h, err := fn(10, 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	want := "* * *\n" + formatPoint(east, north, h, false, 0) + "\n"

	var stdout, stderr bytes.Buffer
	code := run([]string{"transform", "4326", "32632"}, strings.NewReader("\nabc\n10 50 0\n"), &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit %d, stderr %s", code, stderr.String())
	}
	if stdout.String() != want {
		t.Fatalf("got %q want %q", stdout.String(), want)
	}
	if !strings.Contains(stderr.String(), "line 2:") {
		t.Fatalf("stderr %q", stderr.String())
	}
}

func TestLoadFailure(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"transform", "99999999", "4326"}, strings.NewReader("10 50 0\n"), &stdout, &stderr)
	if code != 2 {
		t.Fatalf("exit %d", code)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout %q", stdout.String())
	}
	if !strings.Contains(stderr.String(), "99999999") {
		t.Fatalf("stderr %q", stderr.String())
	}
}

func TestUsage(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run(nil, strings.NewReader(""), &stdout, &stderr); code != 2 {
		t.Fatalf("no args exit %d", code)
	}
	if !strings.Contains(stderr.String(), "longitude first") {
		t.Fatalf("stderr %q", stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"help"}, strings.NewReader(""), &stdout, &stderr); code != 0 {
		t.Fatalf("help exit %d", code)
	}
	if !strings.Contains(stdout.String(), "longitude first") {
		t.Fatalf("stdout %q", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"transform", "-h"}, strings.NewReader(""), &stdout, &stderr); code != 0 {
		t.Fatalf("transform -h exit %d, stderr %s", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "longitude first") {
		t.Fatalf("stderr %q", stderr.String())
	}
}

func TestJSONInfo(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"info", "31300", "-json"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d, stderr %s", code, stderr.String())
	}
	if strings.Count(stdout.String(), "\n") != 1 {
		t.Fatalf("want one line, stdout %q", stdout.String())
	}
	doc := decodeObject(t, stdout.String())
	conv := objectField(t, doc, "conversion")
	if conv["type"] != "lambert_conformal_conic_2sp_belgium" {
		t.Fatalf("conversion %v", conv["type"])
	}
	if conv["lonf"] == nil || conv["eastf"] == nil {
		t.Fatalf("conversion parameters %v", conv)
	}
	unit := objectField(t, doc, "unit")
	if unit["name"] != "m" {
		t.Fatalf("unit %v", unit)
	}
	datum := objectField(t, doc, "datum")
	if datum["name"] != "bd72" || datum["epsg"] != 6313.0 {
		t.Fatalf("datum %v", datum["name"])
	}
	spheroid := objectField(t, datum, "spheroid")
	if spheroid["name"] != "international1924" || spheroid["epsg"] != 7022.0 || spheroid["a"] != 6378388.0 || spheroid["fi"] != 297.0 {
		t.Fatalf("spheroid %v", spheroid)
	}
	ops, ok := datum["transformations"].([]any)
	if !ok || len(ops) != 3 {
		t.Fatalf("transformations %v", datum["transformations"])
	}
	op := objectField(t, ops[0], "")
	if op["target"] != "wgs84" {
		t.Fatalf("target %v", op["target"])
	}
	operation := objectField(t, op, "operation")
	if operation["type"] != "position_vector" || operation["tx"] == nil {
		t.Fatalf("operation %v", operation)
	}
	if !transformationIdentity(ops, 15929, "BD72 to WGS 84 (3)") {
		t.Fatalf("transformations %v", datum["transformations"])
	}
	bbox := objectField(t, op, "bbox")
	if bbox["min_lon"] == nil || bbox["max_lat"] == nil {
		t.Fatalf("bbox %v", bbox)
	}

	stdout.Reset()
	stderr.Reset()
	code = run([]string{"info", "-json", "-pretty", "spheroid", "international1924"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d, stderr %s", code, stderr.String())
	}
	if !strings.HasPrefix(stdout.String(), "{\n  \"name\": \"international1924\"") {
		t.Fatalf("stdout %q", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = run([]string{"info", "datum", "bd72", "-json", "-bbox", "10,50,11,51"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d, stderr %s", code, stderr.String())
	}
	datum = decodeObject(t, stdout.String())
	if datum["transformations"] != nil {
		t.Fatalf("outside bbox kept transformations %v", datum["Transformations"])
	}
	spheroid = objectField(t, datum, "spheroid")
	if spheroid["name"] != "international1924" {
		t.Fatalf("spheroid %v", spheroid)
	}
}

func TestJSONInverseGrid(t *testing.T) {
	raw, err := json.Marshal(crs.Transformation{
		Operation: crs.Inverse{Operation: crs.HorizontalGrid("ca_nrc_ntv2.tif")},
		Target:    &crs.Datum{Name: "wgs84"},
		Accuracy:  1,
		BoundingBox: crs.BoundingBox{
			MinLon: -140, MinLat: 40, MaxLon: -50, MaxLat: 60,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	doc := decodeObject(t, string(raw))
	operation := objectField(t, doc, "operation")
	if operation["type"] != "inverse" {
		t.Fatalf("operation %s", raw)
	}
	grid := objectField(t, operation, "operation")
	if grid["type"] != "horizontal_grid" || grid["value"] != "ca_nrc_ntv2.tif" {
		t.Fatalf("grid %s", raw)
	}
	if _, ok := doc["epsg"]; ok {
		t.Fatalf("empty epsg encoded: %s", raw)
	}
	if _, ok := doc["name"]; ok {
		t.Fatalf("empty name encoded: %s", raw)
	}
}

func decodeObject(t *testing.T, s string) map[string]any {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal([]byte(s), &doc); err != nil {
		t.Fatalf("json: %v\n%s", err, s)
	}
	return doc
}

func objectField(t *testing.T, parent any, key string) map[string]any {
	t.Helper()
	var raw any
	if key == "" {
		raw = parent
	} else {
		doc, ok := parent.(map[string]any)
		if !ok {
			t.Fatalf("%T is not an object", parent)
		}
		raw = doc[key]
	}
	obj, ok := raw.(map[string]any)
	if !ok {
		t.Fatalf("%s is %T", key, raw)
	}
	return obj
}

func transformationIdentity(ops []any, code float64, name string) bool {
	for _, raw := range ops {
		hop, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if hop["epsg"] == code && hop["name"] == name {
			return true
		}
	}
	return false
}
