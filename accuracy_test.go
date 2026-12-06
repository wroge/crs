package crs

import (
	"errors"
	"testing"
)

func TestTransformAccuracy(t *testing.T) {
	cases := []struct {
		name     string
		from, to int
		lon, lat float64
		want     Accuracy
	}{
		{"same datum", 4326, 3857, 10, 50, Accuracy{}},
		{"published Helmert", 4326, 4181, 6, 49.8, Accuracy{Metres: 1}},
		{"two published hops (LUREF, WGS 84, BD72)", 4181, 4313, 6, 49.8, Accuracy{Metres: 2}},
		{"no published operation (Xian 1980)", 4326, 4610, 110, 35, Accuracy{Ballpark: true}},
		{"PROJ prime meridian stand-in (RT38 Stockholm)", 4326, 4814, 18, 60, Accuracy{Ballpark: true}},
		// The NTF grid moves the position; the 2 m translation carries the height
		// onto WGS 84. The Lallemand compound then has no published geoid.
		{"compound without height operation", 4326, 7411, 2, 47, Accuracy{Metres: 3, Ballpark: true}},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fn, err := TransformWithAccuracy(c.from, c.to)
			if err != nil {
				t.Fatal(err)
			}
			_, _, _, got, err := fn(c.lon, c.lat, 0)
			if err != nil {
				t.Fatal(err)
			}
			if got != c.want {
				t.Fatalf("EPSG:%d -> EPSG:%d: got %s, want %s", c.from, c.to, got, c.want)
			}

			_, _, _, err = fn.Strict()(c.lon, c.lat, 0)
			if c.want.Ballpark != errors.Is(err, ErrBallpark) {
				t.Fatalf("Strict: got error %v, ballpark %v", err, c.want.Ballpark)
			}
		})
	}
}

func TestCRSAreaIsOutOfBoundsError(t *testing.T) {
	fn, err := Transform(4326, 31300)
	if err != nil {
		t.Fatal(err)
	}
	_, _, _, err = fn(10, 50, 0)
	var bounds OutOfBoundsError
	if !errors.As(err, &bounds) {
		t.Fatalf("got %v", err)
	}
}

func TestDatumTransformToWithAccuracy(t *testing.T) {
	from, err := Load(4326)
	if err != nil {
		t.Fatal(err)
	}
	to, err := Load(4181)
	if err != nil {
		t.Fatal(err)
	}
	_, _, _, acc, err := from.Datum.TransformToWithAccuracy(to.Datum, 6, 49.8, 0)
	if err != nil {
		t.Fatal(err)
	}
	if acc.Metres != 1 || acc.Ballpark {
		t.Fatalf("accuracy %s", acc)
	}
	if _, _, _, err = from.Datum.TransformTo(to.Datum, 6, 49.8, 0); err != nil {
		t.Fatal(err)
	}
}

func TestTransformWithAccuracyMatchesTransform(t *testing.T) {
	plain, err := Transform(4326, 31467)
	if err != nil {
		t.Fatal(err)
	}
	withAcc, err := TransformWithAccuracy(4326, 31467)
	if err != nil {
		t.Fatal(err)
	}

	a1, b1, c1, err1 := plain.Round(3)(10, 50, 0)
	a2, b2, c2, _, err2 := withAcc.Round(3)(10, 50, 0)
	if err1 != nil || err2 != nil || a1 != a2 || b1 != b2 || c1 != c2 {
		t.Fatalf("Transform %v %v %v %v, TransformWithAccuracy %v %v %v %v", a1, b1, c1, err1, a2, b2, c2, err2)
	}
}
