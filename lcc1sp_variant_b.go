package crs

import (
	"encoding/json"
	"math"
)

// LambertConformalConic1SPVariantB is EPSG method 1102.
// Same cone as LCC 1SP at Lat0 (natural origin); FE/FN apply at Latf (false origin).
type LambertConformalConic1SPVariantB struct {
	Lonf   float64 `json:"lonf"`
	Lat0   float64 `json:"lat0"`
	Latf   float64 `json:"latf"`
	Scale  float64 `json:"scale"`
	Eastf  float64 `json:"eastf"`
	Northf float64 `json:"northf"`
}

func (cs LambertConformalConic1SPVariantB) String() string {
	return build(cs.Type()).addAll(
		"lonf", cs.Lonf,
		"lat0", cs.Lat0,
		"latf", cs.Latf,
		"scale", cs.Scale,
		"eastf", cs.Eastf,
		"northf", cs.Northf,
	).String()
}

func (cs LambertConformalConic1SPVariantB) Type() string {
	return "lambert_conformal_conic_1sp_variant_b"
}

func (cs LambertConformalConic1SPVariantB) MarshalJSON() ([]byte, error) {
	type plain LambertConformalConic1SPVariantB
	return json.Marshal(struct {
		Type string `json:"type"`
		plain
	}{cs.Type(), plain(cs)})
}

func (cs LambertConformalConic1SPVariantB) consts(s Spheroid) (n, f, rf float64) {
	k0 := cs.Scale

	if k0 == 0 {
		k0 = 1
	}

	phi0 := radian(cs.Lat0)
	phif := radian(cs.Latf)
	t0 := math.Tan(math.Pi/4-phi0/2) / math.Pow((1-s.E()*math.Sin(phi0))/(1+s.E()*math.Sin(phi0)), s.E()/2)
	tf := math.Tan(math.Pi/4-phif/2) / math.Pow((1-s.E()*math.Sin(phif))/(1+s.E()*math.Sin(phif)), s.E()/2)
	m0 := math.Cos(phi0) / math.Sqrt(1-s.E2()*sin2(phi0))
	n = math.Sin(phi0)
	f = k0 * m0 / (n * math.Pow(t0, n))
	rf = s.A * f * math.Pow(tf, n)

	return n, f, rf
}

func (cs LambertConformalConic1SPVariantB) FromGeographic(s Spheroid, lon, lat, h float64) (float64, float64, float64) {
	n, f, rf := cs.consts(s)
	phi := radian(lat)
	t := math.Tan(math.Pi/4-phi/2) / math.Pow((1-s.E()*math.Sin(phi))/(1+s.E()*math.Sin(phi)), s.E()/2)
	r := s.A * f * math.Pow(t, n)
	theta := n * deltaLon(lon, cs.Lonf)
	east := cs.Eastf + r*math.Sin(theta)
	north := cs.Northf + rf - r*math.Cos(theta)

	return east, north, h
}

func (cs LambertConformalConic1SPVariantB) ToGeographic(s Spheroid, east, north, h float64) (float64, float64, float64) {
	n, f, rf := cs.consts(s)

	return lccInverse(s, east, north, h, cs.Eastf, cs.Northf, n, s.A*f, rf, cs.Lonf, 0)
}
