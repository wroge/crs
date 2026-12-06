package crs

import (
	"encoding/json"
	"math"
)

type LambertAzimuthalEqualAreaSpherical struct {
	Lonf   float64 `json:"lonf"`
	Latf   float64 `json:"latf"`
	Eastf  float64 `json:"eastf"`
	Northf float64 `json:"northf"`
}

func (cs LambertAzimuthalEqualAreaSpherical) String() string {
	return build(cs.Type()).addAll(
		"lonf", cs.Lonf,
		"latf", cs.Latf,
		"eastf", cs.Eastf,
		"northf", cs.Northf,
	).String()
}

func (cs LambertAzimuthalEqualAreaSpherical) Type() string {
	return "lambert_azimuthal_equal_area_spherical"
}

func (cs LambertAzimuthalEqualAreaSpherical) MarshalJSON() ([]byte, error) {
	type plain LambertAzimuthalEqualAreaSpherical
	return json.Marshal(struct {
		Type string `json:"type"`
		plain
	}{cs.Type(), plain(cs)})
}

// authalicRadius is the authalic sphere radius RA. GN7-2 §3.3.2.1 asks for it when the
// CRS uses an ellipsoid; for a sphere it equals a.
func authalicRadius(s Spheroid) float64 {
	return s.A * math.Sqrt(authalicQ(1, s.E(), s.E2())/2)
}

func (cs LambertAzimuthalEqualAreaSpherical) FromGeographic(s Spheroid, lon, lat, h float64) (float64, float64, float64) {
	r := authalicRadius(s)
	phi0 := radian(cs.Latf)
	lam0 := radian(cs.Lonf)
	phi := radian(lat)
	lam := radian(lon)
	sinPhi0, cosPhi0 := math.Sincos(phi0)
	sinPhi, cosPhi := math.Sincos(phi)
	dLam := lam - lam0
	denom := 1 + sinPhi0*sinPhi + cosPhi0*cosPhi*math.Cos(dLam)

	if denom < 1e-14 {
		return cs.Eastf, cs.Northf, h
	}

	k := math.Sqrt(2 / denom)
	east := cs.Eastf + r*k*cosPhi*math.Sin(dLam)
	north := cs.Northf + r*k*(cosPhi0*sinPhi-sinPhi0*cosPhi*math.Cos(dLam))

	return east, north, h
}

func (cs LambertAzimuthalEqualAreaSpherical) ToGeographic(s Spheroid, east, north, h float64) (float64, float64, float64) {
	r := authalicRadius(s)
	phi0 := radian(cs.Latf)
	lam0 := radian(cs.Lonf)
	x := (east - cs.Eastf) / r
	y := (north - cs.Northf) / r
	rho := math.Hypot(x, y)

	if rho < 1e-14 {
		return cs.Lonf, cs.Latf, h
	}

	c := 2 * math.Asin(clamp(rho/2, -1, 1))
	sinC, cosC := math.Sincos(c)
	sinPhi0, cosPhi0 := math.Sincos(phi0)
	phi := math.Asin(clamp(cosC*sinPhi0+y*sinC*cosPhi0/rho, -1, 1))
	lam := lam0 + math.Atan2(x*sinC, rho*cosPhi0*cosC-y*sinPhi0*sinC)

	return degree(lam), degree(phi), h
}
