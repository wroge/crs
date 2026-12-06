package crs

import (
	"encoding/json"
	"math"
)

const michiganEllipsoidScale = 1.0000382

type LambertConformalConic2SPMichigan struct {
	Lonf   float64 `json:"lonf"`
	Latf   float64 `json:"latf"`
	Sp1    float64 `json:"sp1"`
	Sp2    float64 `json:"sp2"`
	Eastf  float64 `json:"eastf"`
	Northf float64 `json:"northf"`
}

func (cs LambertConformalConic2SPMichigan) String() string {
	return build(cs.Type()).addAll(
		"lonf", cs.Lonf,
		"latf", cs.Latf,
		"sp1", cs.Sp1,
		"sp2", cs.Sp2,
		"eastf", cs.Eastf,
		"northf", cs.Northf,
	).String()
}

func (cs LambertConformalConic2SPMichigan) Type() string {
	return "lambert_conformal_conic_2sp_michigan"
}

func (cs LambertConformalConic2SPMichigan) MarshalJSON() ([]byte, error) {
	type plain LambertConformalConic2SPMichigan
	return json.Marshal(struct {
		Type string `json:"type"`
		plain
	}{cs.Type(), plain(cs)})
}

func (cs LambertConformalConic2SPMichigan) consts(s Spheroid) (n, f, rf float64) {
	phif := radian(cs.Latf)
	phi1 := radian(cs.Sp1)
	phi2 := radian(cs.Sp2)
	tf := math.Tan(math.Pi/4-phif/2) / math.Pow((1-s.E()*math.Sin(phif))/(1+s.E()*math.Sin(phif)), s.E()/2)
	t1 := math.Tan(math.Pi/4-phi1/2) / math.Pow((1-s.E()*math.Sin(phi1))/(1+s.E()*math.Sin(phi1)), s.E()/2)
	t2 := math.Tan(math.Pi/4-phi2/2) / math.Pow((1-s.E()*math.Sin(phi2))/(1+s.E()*math.Sin(phi2)), s.E()/2)
	m1 := math.Cos(phi1) / math.Sqrt(1-s.E2()*sin2(phi1))
	m2 := math.Cos(phi2) / math.Sqrt(1-s.E2()*sin2(phi2))

	if math.Abs(phi1-phi2) < 1e-14 {
		n = math.Sin(phi1)
	} else {
		n = math.Log(m1/m2) / math.Log(t1/t2)
	}

	f = m1 / (n * math.Pow(t1, n))
	rf = s.A * michiganEllipsoidScale * f * math.Pow(tf, n)

	return n, f, rf
}

func (cs LambertConformalConic2SPMichigan) FromGeographic(s Spheroid, lon, lat, h float64) (float64, float64, float64) {
	n, f, rf := cs.consts(s)
	phi := radian(lat)
	t := math.Tan(math.Pi/4-phi/2) / math.Pow((1-s.E()*math.Sin(phi))/(1+s.E()*math.Sin(phi)), s.E()/2)
	r := s.A * michiganEllipsoidScale * f * math.Pow(t, n)
	theta := n * deltaLon(lon, cs.Lonf)
	east := cs.Eastf + r*math.Sin(theta)
	north := cs.Northf + rf - r*math.Cos(theta)

	return east, north, h
}

func (cs LambertConformalConic2SPMichigan) ToGeographic(s Spheroid, east, north, h float64) (float64, float64, float64) {
	n, f, rf := cs.consts(s)

	return lccInverse(s, east, north, h, cs.Eastf, cs.Northf, n, s.A*michiganEllipsoidScale*f, rf, cs.Lonf, 0)
}
