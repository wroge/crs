package crs

import (
	"encoding/json"
	"math"
)

type EquidistantCylindrical struct {
	Lonf   float64 `json:"lonf"`
	Latf   float64 `json:"latf"`
	Sp1    float64 `json:"sp1"`
	Eastf  float64 `json:"eastf"`
	Northf float64 `json:"northf"`
}

func (cs EquidistantCylindrical) String() string {
	return build(cs.Type()).addAll(
		"lonf", cs.Lonf,
		"latf", cs.Latf,
		"sp1", cs.Sp1,
		"eastf", cs.Eastf,
		"northf", cs.Northf,
	).String()
}

func (cs EquidistantCylindrical) Type() string {
	return "equidistant_cylindrical"
}

func (cs EquidistantCylindrical) MarshalJSON() ([]byte, error) {
	type plain EquidistantCylindrical
	return json.Marshal(struct {
		Type string `json:"type"`
		plain
	}{cs.Type(), plain(cs)})
}

func (cs EquidistantCylindrical) rc(s Spheroid) float64 {
	phi1 := radian(cs.Sp1)
	sin1 := math.Sin(phi1)
	nu1 := 1 / math.Sqrt(1-s.E2()*sin1*sin1)

	return nu1 * math.Cos(phi1)
}

func (cs EquidistantCylindrical) FromGeographic(s Spheroid, lon, lat, h float64) (float64, float64, float64) {
	rc := cs.rc(s)
	m0 := meridianDistance(s, radian(cs.Latf))
	east := cs.Eastf + s.A*rc*deltaLon(lon, cs.Lonf)
	north := cs.Northf + meridianDistance(s, radian(lat)) - m0

	return east, north, h
}

func (cs EquidistantCylindrical) ToGeographic(s Spheroid, east, north, h float64) (float64, float64, float64) {
	rc := cs.rc(s)
	m0 := meridianDistance(s, radian(cs.Latf))
	lam := radian(cs.Lonf) + (east-cs.Eastf)/(s.A*rc)
	phi := footpointLatitude(s, north-cs.Northf+m0)

	return degree(lam), degree(phi), h
}
