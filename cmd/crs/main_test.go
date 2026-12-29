package main

import (
	"bytes"
	"encoding/json"
	"io"
	"strconv"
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
		"operation=position_vector",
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
	if stdout.String() != "spheroid="+s.Name+" "+s.String()+"\n" {
		t.Fatalf("got %q want %q", stdout.String(), s.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code = run([]string{"info", "datum", "missing-datum"}, strings.NewReader(""), &stdout, &stderr); code != 2 {
		t.Fatalf("exit %d, stderr %s", code, stderr.String())
	}
}

func TestInfoDatumAndSpheroidByCode(t *testing.T) {
	var wantSpheroidJSON, stderr bytes.Buffer
	if code := run([]string{"info", "spheroid", "wgs84", "-json"}, strings.NewReader(""), &wantSpheroidJSON, &stderr); code != 0 {
		t.Fatalf("exit %d, stderr %s", code, stderr.String())
	}

	for _, arg := range []string{"7030", "EPSG:7030"} {
		var stdout bytes.Buffer
		stderr.Reset()
		if code := run([]string{"info", "spheroid", arg, "-json"}, strings.NewReader(""), &stdout, &stderr); code != 0 {
			t.Fatalf("spheroid %s: exit %d, stderr %s", arg, code, stderr.String())
		}
		if stdout.String() != wantSpheroidJSON.String() {
			t.Fatalf("spheroid %s: got %q want %q", arg, stdout.String(), wantSpheroidJSON.String())
		}
	}

	// 7005 is both a CRS and an ellipsoid; "info spheroid 7005" selects only the ellipsoid.
	var stdout bytes.Buffer
	stderr.Reset()
	if code := run([]string{"info", "spheroid", "7005"}, strings.NewReader(""), &stdout, &stderr); code != 0 {
		t.Fatalf("spheroid 7005: exit %d, stderr %s", code, stderr.String())
	}
	if !strings.HasPrefix(stdout.String(), "spheroid=") || strings.Contains(stdout.String(), "transverse_mercator") {
		t.Fatalf("spheroid 7005 got %q", stdout.String())
	}

	var wantDatumJSON bytes.Buffer
	stderr.Reset()
	if code := run([]string{"info", "datum", "wgs84", "-json"}, strings.NewReader(""), &wantDatumJSON, &stderr); code != 0 {
		t.Fatalf("datum wgs84: exit %d, stderr %s", code, stderr.String())
	}
	for _, arg := range []string{"6326", "EPSG:6326"} {
		stdout.Reset()
		stderr.Reset()
		if code := run([]string{"info", "datum", arg, "-json"}, strings.NewReader(""), &stdout, &stderr); code != 0 {
			t.Fatalf("datum %s: exit %d, stderr %s", arg, code, stderr.String())
		}
		if stdout.String() != wantDatumJSON.String() {
			t.Fatalf("datum %s: got %q want %q", arg, stdout.String(), wantDatumJSON.String())
		}
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"info", "datum", "6313", "-bbox", "4,50,5,51"}, strings.NewReader(""), &stdout, &stderr); code != 0 {
		t.Fatalf("datum 6313 bbox: exit %d, stderr %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "datum=bd72") || !strings.Contains(stdout.String(), "operation=position_vector") {
		t.Fatalf("datum 6313 bbox got %q", stdout.String())
	}

	for _, args := range [][]string{
		{"info", "spheroid", "4326"},
		{"info", "spheroid", "999999"},
		{"info", "datum", "7030"},
		{"info", "datum", "15869"},
	} {
		stdout.Reset()
		stderr.Reset()
		if code := run(args, strings.NewReader(""), &stdout, &stderr); code != 2 {
			t.Fatalf("%v: exit %d, stdout %q stderr %q", args, code, stdout.String(), stderr.String())
		}
	}
}

func TestInfoEPSGCatalog(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"info", "7022"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d, stderr %s", code, stderr.String())
	}
	s, err := crs.LoadSpheroid("international1924")
	if err != nil {
		t.Fatal(err)
	}
	wantSpheroid := "spheroid=" + s.Name + " " + s.String() + "\n"
	if stdout.String() != wantSpheroid {
		t.Fatalf("got %q want %q", stdout.String(), wantSpheroid)
	}

	stdout.Reset()
	stderr.Reset()
	code = run([]string{"info", "EPSG:7022"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d, stderr %s", code, stderr.String())
	}
	if stdout.String() != wantSpheroid {
		t.Fatalf("EPSG:7022 got %q", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	var datumOut bytes.Buffer
	if code = run([]string{"info", "datum", "wgs84"}, strings.NewReader(""), &datumOut, &stderr); code != 0 {
		t.Fatalf("datum wgs84 exit %d, stderr %s", code, stderr.String())
	}
	stderr.Reset()
	code = run([]string{"info", "6326"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d, stderr %s", code, stderr.String())
	}
	if stdout.String() != datumOut.String() {
		t.Fatalf("6326 got %q want %q", stdout.String(), datumOut.String())
	}
	if !strings.Contains(stdout.String(), "datum=wgs84") || strings.Contains(stdout.String(), "egm") {
		t.Fatalf("6326 listed a compound datum: %q", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = run([]string{"info", "15869"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d, stderr %s", code, stderr.String())
	}
	got := stdout.String()
	for _, want := range []string{`datum=dhdn`, `epsg=15869`, `name="DHDN to WGS 84 (3)"`} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %q", want, got)
		}
	}
	if strings.Contains(got, "epsg=1777") || strings.Contains(got, "BETA2007") {
		t.Fatalf("15869 included other DHDN operations: %q", got)
	}

	stdout.Reset()
	stderr.Reset()
	code = run([]string{"info", "7005"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d, stderr %s", code, stderr.String())
	}
	got = stdout.String()
	if !strings.Contains(got, "transverse_mercator") || !strings.Contains(got, "a=6377492.018") {
		t.Fatalf("7005 should show the CRS and the ellipsoid: %q", got)
	}

	stdout.Reset()
	stderr.Reset()
	if code = run([]string{"info", "999999"}, strings.NewReader(""), &stdout, &stderr); code != 2 {
		t.Fatalf("unknown code exit %d, stderr %s", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "epsg not found: 999999") {
		t.Fatalf("stderr %q", stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code = run([]string{"transform", "7022", "4326"}, strings.NewReader("0 0\n"), &stdout, &stderr); code != 2 {
		t.Fatalf("transform 7022 exit %d, stdout %q stderr %s", code, stdout.String(), stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = run([]string{"info", "7022", "-json"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d, stderr %s", code, stderr.String())
	}
	spheroid := objectField(t, decodeObject(t, stdout.String()), "spheroid")
	if spheroid["name"] != "international1924" || spheroid["epsg"] != 7022.0 {
		t.Fatalf("7022 json %v", spheroid)
	}

	stdout.Reset()
	stderr.Reset()
	code = run([]string{"info", "6313", "-bbox", "4,50,5,51"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d, stderr %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "datum=bd72") || !strings.Contains(stdout.String(), "operation=position_vector") {
		t.Fatalf("6313 inside bbox: %q", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = run([]string{"info", "6313", "-bbox", "10,50,11,51"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d, stderr %s", code, stderr.String())
	}
	if strings.Contains(stdout.String(), "operation=") || !strings.Contains(stdout.String(), "datum=bd72") {
		t.Fatalf("6313 outside bbox: %q", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = run([]string{"info", "15869", "-bbox", "10,51,11,52"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d, stderr %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "epsg=15869") {
		t.Fatalf("15869 inside bbox: %q", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code = run([]string{"info", "15869", "-bbox", "6,48,7,49"}, strings.NewReader(""), &stdout, &stderr); code != 2 {
		t.Fatalf("15869 outside bbox exit %d, stdout %q", code, stdout.String())
	}
	if code = run([]string{"info", "7022", "-bbox", "4,50,5,51"}, strings.NewReader(""), &stdout, &stderr); code != 2 {
		t.Fatalf("7022 bbox exit %d", code)
	}
	if code = run([]string{"info", "31300", "-bbox", "4,50,5,51"}, strings.NewReader(""), &stdout, &stderr); code != 2 {
		t.Fatalf("31300 bbox exit %d", code)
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
	if !strings.Contains(got, "epsg=6313") || !strings.Contains(got, "epsg=15929") || !strings.Contains(got, "name=BD72 to WGS 84 (3)") {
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
	if strings.Contains(got, "spheroid=") || !strings.Contains(got, "epsg=6313") || !strings.Contains(got, "a=6378388") || !strings.Contains(got, "fi=297") || strings.Contains(got, "epsg=7022") {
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

// TestTransformArgumentForms checks that flags may follow the systems and that
// EPSG:-prefixed codes give the same output as plain codes.
func TestTransformArgumentForms(t *testing.T) {
	var want bytes.Buffer
	if code := run([]string{"transform", "-d", "3", "4326", "32632"}, strings.NewReader("10 50\n"), &want, io.Discard); code != 0 {
		t.Fatalf("baseline exit %d", code)
	}

	for _, args := range [][]string{
		{"transform", "4326", "32632", "-d", "3"},
		{"transform", "-d", "3", "EPSG:4326", "epsg:32632"},
	} {
		var stdout, stderr bytes.Buffer
		if code := run(args, strings.NewReader("10 50\n"), &stdout, &stderr); code != 0 {
			t.Fatalf("%v: exit %d, stderr %s", args, code, stderr.String())
		}
		if stdout.String() != want.String() {
			t.Fatalf("%v: got %q want %q", args, stdout.String(), want.String())
		}
	}
}

func TestTransformDecimalsRange(t *testing.T) {
	maxD := strconv.Itoa(crs.MaxDecimals)
	var stdout, stderr bytes.Buffer
	if code := run([]string{"transform", "-d", maxD, "4326", "32632"}, strings.NewReader("10 50\n"), &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d, stderr %s", code, stderr.String())
	}
	if strings.Contains(stdout.String(), "NaN") {
		t.Fatalf("got %q", stdout.String())
	}

	for _, d := range []string{"-1", strconv.Itoa(crs.MaxDecimals + 1), "400"} {
		stderr.Reset()
		if code := run([]string{"transform", "-d", d, "4326", "32632"}, strings.NewReader(""), io.Discard, &stderr); code != 2 {
			t.Fatalf("-d %s: exit %d", d, code)
		}
		if !strings.Contains(stderr.String(), "from 0 to "+maxD) {
			t.Fatalf("-d %s: stderr %q", d, stderr.String())
		}
	}
}

func TestTransformRejectsNonFinite(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"transform", "4326", "32632"}, strings.NewReader("NaN 50\n10 Inf\n"), &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit %d, stderr %s", code, stderr.String())
	}
	if stdout.String() != "* * *\n* * *\n" || strings.Count(stderr.String(), "not a finite number") != 2 {
		t.Fatalf("stdout %q stderr %q", stdout.String(), stderr.String())
	}

	stderr.Reset()
	if code := run([]string{"transform", "-epoch", "NaN", "4326", "4258"}, strings.NewReader(""), io.Discard, &stderr); code != 2 {
		t.Fatalf("epoch NaN exit %d", code)
	}
}

func TestTransformAccuracyAndStrict(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"transform", "-d", "3", "-accuracy", "4326", "4181"}, strings.NewReader("6 49.8\n"), &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d, stderr %s", code, stderr.String())
	}
	if fields := strings.Fields(stdout.String()); len(fields) != 4 || fields[3] != "1" {
		t.Fatalf("got %q", stdout.String())
	}

	stdout.Reset()
	if code := run([]string{"transform", "-accuracy", "4326", "4610"}, strings.NewReader("110 35\n"), &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d, stderr %s", code, stderr.String())
	}
	if !strings.HasSuffix(strings.TrimSpace(stdout.String()), " ballpark") {
		t.Fatalf("got %q", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	code := run([]string{"transform", "-strict", "4326", "4610"}, strings.NewReader("110 35\n"), &stdout, &stderr)
	if code != 1 || stdout.String() != "* * *\n" || !strings.Contains(stderr.String(), "ballpark") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout.String(), stderr.String())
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
	doc := objectField(t, decodeObject(t, stdout.String()), "crs")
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
	if datum["name"] != "bd72" {
		t.Fatalf("datum %v", datum["name"])
	}
	if datum["epsg"] != 6313.0 {
		t.Fatalf("datum code %v", datum["epsg"])
	}
	spheroid := objectField(t, datum, "spheroid")
	if spheroid["name"] != "international1924" || spheroid["a"] != 6378388.0 || spheroid["fi"] != 297.0 || spheroid["epsg"] != 7022.0 {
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
	if !transformationIdentity(ops, "BD72 to WGS 84 (3)") {
		t.Fatalf("transformations %v", datum["transformations"])
	}
	for _, raw := range ops {
		hop, ok := raw.(map[string]any)
		if ok && hop["name"] == "BD72 to WGS 84 (3)" && hop["epsg"] != 15929.0 {
			t.Fatalf("operation code %v", hop["epsg"])
		}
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
		t.Fatalf("outside bbox kept transformations %v", datum["transformations"])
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
	if grid["type"] != "horizontal_grid" || grid["grid"] != "ca_nrc_ntv2.tif" {
		t.Fatalf("grid %s", raw)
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

func transformationIdentity(ops []any, name string) bool {
	for _, raw := range ops {
		hop, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if hop["name"] == name {
			return true
		}
	}
	return false
}
