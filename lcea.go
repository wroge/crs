package crs

import (
	"encoding/json"
	"math"
)

type LambertCylindricalEqualArea struct {
	Lonf   float64 `json:"lonf"`
	Sp1    float64 `json:"sp1"`
	Eastf  float64 `json:"eastf"`
	Northf float64 `json:"northf"`
}

func (cs LambertCylindricalEqualArea) String() string {
	return build(cs.Type()).addAll(
		"lonf", cs.Lonf,
		"sp1", cs.Sp1,
		"eastf", cs.Eastf,
		"northf", cs.Northf,
	).String()
}

func (cs LambertCylindricalEqualArea) Type() string {
	return "lambert_cylindrical_equal_area"
}

func (cs LambertCylindricalEqualArea) MarshalJSON() ([]byte, error) {
	type plain LambertCylindricalEqualArea
	return json.Marshal(struct {
		Type string `json:"type"`
		plain
	}{cs.Type(), plain(cs)})
}

func (cs LambertCylindricalEqualArea) k0(s Spheroid) float64 {
	phi1 := radian(cs.Sp1)
	sin1 := math.Sin(phi1)

	return math.Cos(phi1) / math.Sqrt(1-s.E2()*sin1*sin1)
}

func (cs LambertCylindricalEqualArea) FromGeographic(s Spheroid, lon, lat, h float64) (float64, float64, float64) {
	k0 := cs.k0(s)
	east := cs.Eastf + s.A*k0*deltaLon(lon, cs.Lonf)
	north := cs.Northf + s.A*0.5*authalicQ(math.Sin(radian(lat)), s.E(), s.E2())/k0

	return east, north, h
}

func (cs LambertCylindricalEqualArea) ToGeographic(s Spheroid, east, north, h float64) (float64, float64, float64) {
	k0 := cs.k0(s)
	qp := authalicQ(1, s.E(), s.E2())
	lam := radian(cs.Lonf) + (east-cs.Eastf)/(s.A*k0)
	sinBeta := clamp(2*(north-cs.Northf)*k0/(s.A*qp), -1, 1)
	beta := math.Asin(sinBeta)

	return degree(lam), degree(authalicToGeodetic(beta, s)), h
}

type LambertCylindricalEqualAreaSpherical struct {
	Lonf   float64 `json:"lonf"`
	Sp1    float64 `json:"sp1"`
	Eastf  float64 `json:"eastf"`
	Northf float64 `json:"northf"`
}

func (cs LambertCylindricalEqualAreaSpherical) String() string {
	return build(cs.Type()).addAll(
		"lonf", cs.Lonf,
		"sp1", cs.Sp1,
		"eastf", cs.Eastf,
		"northf", cs.Northf,
	).String()
}

func (cs LambertCylindricalEqualAreaSpherical) Type() string {
	return "lambert_cylindrical_equal_area_spherical"
}

func (cs LambertCylindricalEqualAreaSpherical) MarshalJSON() ([]byte, error) {
	type plain LambertCylindricalEqualAreaSpherical
	return json.Marshal(struct {
		Type string `json:"type"`
		plain
	}{cs.Type(), plain(cs)})
}

func (cs LambertCylindricalEqualAreaSpherical) FromGeographic(s Spheroid, lon, lat, h float64) (float64, float64, float64) {
	r := s.A
	k0 := math.Cos(radian(cs.Sp1))
	east := cs.Eastf + r*k0*deltaLon(lon, cs.Lonf)
	north := cs.Northf + r*math.Sin(radian(lat))/k0

	return east, north, h
}

func (cs LambertCylindricalEqualAreaSpherical) ToGeographic(s Spheroid, east, north, h float64) (float64, float64, float64) {
	r := s.A
	k0 := math.Cos(radian(cs.Sp1))
	lam := radian(cs.Lonf) + (east-cs.Eastf)/(r*k0)
	phi := math.Asin(clamp((north-cs.Northf)*k0/r, -1, 1))

	return degree(lam), degree(phi), h
}
