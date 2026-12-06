package crs

import "testing"

func TestRoundClampsDecimals(t *testing.T) {
	for _, val := range []float64{0, 1.0 / 3, -5803693.133692736, 1e300} {
		want := round(val, MaxDecimals)
		for _, dec := range []int{MaxDecimals + 1, 400} {
			if got := round(val, dec); got != want {
				t.Fatalf("round(%v, %d) = %v, want %v", val, dec, got, want)
			}
		}
	}
	if got := round(1.25, 1); got != 1.3 {
		t.Fatalf("round(1.25, 1) = %v", got)
	}
}
