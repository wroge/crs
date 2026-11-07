package crs

import (
	"math"
)

type WebMercator struct {
	Lonf   float64 `json:"lonf"`
	Latf   float64 `json:"latf"`
	Scale  float64 `json:"scale"`
	Eastf  float64 `json:"eastf"`
	Northf float64 `json:"northf"`
}

func (cs WebMercator) String() string {
	return build("web_mercator").addAll(
		"lonf", cs.Lonf,
		"latf", cs.Latf,
		"scale", cs.Scale,
		"eastf", cs.Eastf,
		"northf", cs.Northf,
	).String()
}

func (cs WebMercator) k() float64 {
	if cs.Scale == 0 {
		return 1
	}

	return cs.Scale
}

func mercatorM(phi float64) float64 {
	return math.Log(math.Tan(math.Pi/4 + phi/2))
}

func (cs WebMercator) FromGeographic(s Spheroid, lon, lat, h float64) (float64, float64, float64) {
	phi := radian(lat)
	phi0 := radian(cs.Latf)
	k := cs.k()
	rk := k * s.A

	east := cs.Eastf + rk*deltaLon(lon, cs.Lonf)
	north := cs.Northf + rk*(mercatorM(phi)-mercatorM(phi0))

	return east, north, h
}

func (cs WebMercator) ToGeographic(s Spheroid, east, north, h float64) (float64, float64, float64) {
	lambda0 := radian(cs.Lonf)
	phi0 := radian(cs.Latf)
	k := cs.k()
	rk := k * s.A

	psi := (north-cs.Northf)/rk + mercatorM(phi0)
	phi := 2*math.Atan(math.Exp(psi)) - math.Pi/2
	lambda := lambda0 + (east-cs.Eastf)/rk

	return degree(lambda), degree(phi), h
}
