package crs

import (
	"encoding/json"
	"math"
)

type LambertConformalConic2SP struct {
	Lonf   float64 `json:"lonf"`
	Latf   float64 `json:"latf"`
	Sp1    float64 `json:"sp1"`
	Sp2    float64 `json:"sp2"`
	Eastf  float64 `json:"eastf"`
	Northf float64 `json:"northf"`
}

func (cs LambertConformalConic2SP) String() string {
	return build(cs.Type()).addAll(
		"lonf", cs.Lonf,
		"latf", cs.Latf,
		"sp1", cs.Sp1,
		"sp2", cs.Sp2,
		"eastf", cs.Eastf,
		"northf", cs.Northf,
	).String()
}

func (cs LambertConformalConic2SP) Type() string {
	return "lambert_conformal_conic_2sp"
}

func (cs LambertConformalConic2SP) MarshalJSON() ([]byte, error) {
	type plain LambertConformalConic2SP
	return json.Marshal(struct {
		Type string `json:"type"`
		plain
	}{cs.Type(), plain(cs)})
}

func (lcc LambertConformalConic2SP) FromGeographic(s Spheroid, lon, lat, h float64) (float64, float64, float64) {
	phif := radian(lcc.Latf)
	phi1 := radian(lcc.Sp1)
	phi2 := radian(lcc.Sp2)

	tf := math.Tan(math.Pi/4-phif/2) / math.Pow((1-s.E()*math.Sin(phif))/(1+s.E()*math.Sin(phif)), s.E()/2)
	t1 := math.Tan(math.Pi/4-phi1/2) / math.Pow((1-s.E()*math.Sin(phi1))/(1+s.E()*math.Sin(phi1)), s.E()/2)
	t2 := math.Tan(math.Pi/4-phi2/2) / math.Pow((1-s.E()*math.Sin(phi2))/(1+s.E()*math.Sin(phi2)), s.E()/2)

	m1 := math.Cos(phi1) / math.Sqrt(1-s.E2()*sin2(phi1))
	m2 := math.Cos(phi2) / math.Sqrt(1-s.E2()*sin2(phi2))

	var n float64
	if math.Abs(phi1-phi2) < 1e-14 {
		n = math.Sin(phi1)
	} else {
		n = math.Log(m1/m2) / math.Log(t1/t2)
	}

	f := m1 / (n * math.Pow(t1, n))
	rf := s.A * f * math.Pow(tf, n)

	phi := radian(lat)

	t := math.Tan(math.Pi/4-phi/2) / math.Pow((1-s.E()*math.Sin(phi))/(1+s.E()*math.Sin(phi)), s.E()/2)

	r := s.A * f * math.Pow(t, n)
	theta := n * deltaLon(lon, lcc.Lonf)

	east := lcc.Eastf + r*math.Sin(theta)
	north := lcc.Northf + rf - r*math.Cos(theta)

	return east, north, h
}

func (lcc LambertConformalConic2SP) ToGeographic(s Spheroid, east, north, h float64) (float64, float64, float64) {
	phif := radian(lcc.Latf)
	phi1 := radian(lcc.Sp1)
	phi2 := radian(lcc.Sp2)

	tf := math.Tan(math.Pi/4-phif/2) / math.Pow((1-s.E()*math.Sin(phif))/(1+s.E()*math.Sin(phif)), s.E()/2)
	t1 := math.Tan(math.Pi/4-phi1/2) / math.Pow((1-s.E()*math.Sin(phi1))/(1+s.E()*math.Sin(phi1)), s.E()/2)
	t2 := math.Tan(math.Pi/4-phi2/2) / math.Pow((1-s.E()*math.Sin(phi2))/(1+s.E()*math.Sin(phi2)), s.E()/2)

	m1 := math.Cos(phi1) / math.Sqrt(1-s.E2()*sin2(phi1))
	m2 := math.Cos(phi2) / math.Sqrt(1-s.E2()*sin2(phi2))

	var n float64
	if math.Abs(phi1-phi2) < 1e-14 {
		n = math.Sin(phi1)
	} else {
		n = math.Log(m1/m2) / math.Log(t1/t2)
	}

	f := m1 / (n * math.Pow(t1, n))
	rf := s.A * f * math.Pow(tf, n)

	return lccInverse(s, east, north, h, lcc.Eastf, lcc.Northf, n, s.A*f, rf, lcc.Lonf, 0)
}
