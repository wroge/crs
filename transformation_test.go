package crs

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestQuotedTransformationIdentity(t *testing.T) {
	d, err := parseDatum(`spheroid=wgs84
accuracy=1 bbox=0,0,1,1 epsg=15929 name="BD72 to WGS 84 (3)" operation=position_vector tx=-106.8686
accuracy=5 bbox=0,0,1,1 operation=geocentric_translations tx=-1`)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Transformations) != 2 {
		t.Fatalf("got %d transformations", len(d.Transformations))
	}

	first := d.Transformations[0]
	if first.EPSG != 15929 || first.Name != "BD72 to WGS 84 (3)" {
		t.Fatalf("identity %d %q", first.EPSG, first.Name)
	}
	if !strings.Contains(first.String(), "epsg=15929") || !strings.Contains(first.String(), `name="BD72 to WGS 84 (3)"`) {
		t.Fatalf("string %s", first.String())
	}

	second := d.Transformations[1]
	if second.EPSG != 0 || second.Name != "" {
		t.Fatalf("unset identity %d %q", second.EPSG, second.Name)
	}

	raw, err := json.Marshal(first)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if doc["epsg"] != 15929.0 || doc["name"] != "BD72 to WGS 84 (3)" || doc["target"] != "wgs84" {
		t.Fatalf("json %s", raw)
	}

	raw, err = json.Marshal(second)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"epsg"`) || strings.Contains(string(raw), `"name"`) {
		t.Fatalf("empty identity encoded: %s", raw)
	}
}

func TestDatumAndSpheroidEPSG(t *testing.T) {
	s, err := parseSpheroid("a=6378388 fi=297 epsg=7022")
	if err != nil {
		t.Fatal(err)
	}
	if s.EPSG != 7022 || !strings.Contains(s.String(), "epsg=7022") {
		t.Fatalf("spheroid %d %s", s.EPSG, s.String())
	}

	d, err := parseDatum("spheroid=wgs84 epsg=6313\naccuracy=1 bbox=0,0,1,1 operation=position_vector tx=-1\n")
	if err != nil {
		t.Fatal(err)
	}
	if d.EPSG != 6313 || !strings.Contains(d.String(), "epsg=6313") {
		t.Fatalf("datum %d %s", d.EPSG, d.String())
	}

	raw, err := json.Marshal(LambertConformalConic2SPBelgium{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"type":"lambert_conformal_conic_2sp_belgium"`) {
		t.Fatalf("type %s", raw)
	}
	raw, err = json.Marshal(VerticalOffset{Dh: 1})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"type":"vertical_offset"`) {
		t.Fatalf("type %s", raw)
	}
}
