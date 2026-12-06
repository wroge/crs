package crs

import "testing"

func TestWGS84MatchesFiles(t *testing.T) {
	loaded, err := LoadDatum("wgs84")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.EPSG != WGS84.EPSG || loaded.Spheroid != WGS84.Spheroid {
		t.Fatalf("WGS84 constant drifted from the files: constant epsg %d spheroid %+v, file epsg %d spheroid %+v",
			WGS84.EPSG, WGS84.Spheroid, loaded.EPSG, loaded.Spheroid)
	}
	if loaded.EPSG != 6326 || loaded.Spheroid.EPSG != 7030 {
		t.Fatalf("WGS 84 codes datum %d ellipsoid %d", loaded.EPSG, loaded.Spheroid.EPSG)
	}
}

func TestLoadEPSGString(t *testing.T) {
	want, err := Load(25832)
	if err != nil {
		t.Fatal(err)
	}
	for _, def := range []string{"EPSG:25832", "epsg:25832", " EPSG:25832 "} {
		got, err := Load(def)
		if err != nil {
			t.Fatalf("Load(%q): %v", def, err)
		}
		if got.String() != want.String() {
			t.Fatalf("Load(%q) = %s, want %s", def, got, want)
		}
	}
	if _, err := Load("EPSG:abc"); err == nil {
		t.Fatal(`Load("EPSG:abc") succeeded`)
	}
}
