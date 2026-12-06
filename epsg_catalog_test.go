package crs

import "testing"

func TestDescribeEPSG(t *testing.T) {
	hit, ok := DescribeEPSG(7022)
	if !ok || hit.Spheroid == nil || hit.Spheroid.Name != "international1924" || hit.Spheroid.EPSG != 7022 {
		t.Fatalf("7022: ok=%v hit=%+v", ok, hit)
	}
	if hit.CRS != nil || hit.Datum != nil || len(hit.Operations) != 0 {
		t.Fatalf("7022 has extra records: %+v", hit)
	}

	hit, ok = DescribeEPSG(31300)
	if !ok || hit.CRS == nil || hit.CRS.Datum.Name != "bd72" {
		t.Fatalf("31300: ok=%v crs=%+v", ok, hit.CRS)
	}

	hit, ok = DescribeEPSG(6326)
	if !ok || hit.Datum == nil || hit.Datum.Name != "wgs84" || hit.Datum.EPSG != 6326 {
		t.Fatalf("6326: ok=%v datum=%+v", ok, hit.Datum)
	}
	if hit.Spheroid != nil || len(hit.Operations) != 0 {
		t.Fatalf("6326 has extra records: %+v", hit)
	}

	hit, ok = DescribeEPSG(15869)
	if !ok || len(hit.Operations) != 1 || hit.Operations[0].Name != "dhdn" {
		t.Fatalf("15869: ok=%v ops=%+v", ok, hit.Operations)
	}
	if len(hit.Operations[0].Transformations) != 1 || hit.Operations[0].Transformations[0].EPSG != 15869 {
		t.Fatalf("15869 transformations: %+v", hit.Operations[0].Transformations)
	}

	if _, ok = DescribeEPSG(999999); ok {
		t.Fatal("999999 was found")
	}
}
