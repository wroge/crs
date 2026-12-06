package crs

import (
	"encoding/json"
	"math"
)

type TransverseMercator struct {
	Lonf      float64 `json:"lonf"`
	Latf      float64 `json:"latf"`
	Scale     float64 `json:"scale"`
	Eastf     float64 `json:"eastf"`
	Northf    float64 `json:"northf"`
	ZoneWidth float64 `json:"zone_width"`
}

func (cs TransverseMercator) String() string {
	return build(cs.Type()).addAll(
		"lonf", cs.Lonf,
		"latf", cs.Latf,
		"scale", cs.Scale,
		"eastf", cs.Eastf,
		"northf", cs.Northf,
		"zone_width", cs.ZoneWidth,
	).String()
}

func (cs TransverseMercator) Type() string {
	return "transverse_mercator"
}

func (cs TransverseMercator) MarshalJSON() ([]byte, error) {
	type plain TransverseMercator
	return json.Marshal(struct {
		Type string `json:"type"`
		plain
	}{cs.Type(), plain(cs)})
}

func (cs TransverseMercator) zone(lon float64) int {
	w := cs.ZoneWidth
	d := lon - cs.Lonf

	for d < 0 {
		d += 360
	}
	for d >= 360 {
		d -= 360
	}

	z := 1 + int(math.Floor(d/w))
	nZones := int(math.Round(360 / w))

	if z > nZones {
		z = nZones
	}

	if z < 1 {
		z = 1
	}

	return z
}

func (cs TransverseMercator) centralMeridian(zone int) float64 {
	return cs.Lonf + (float64(zone)-0.5)*cs.ZoneWidth
}

// fixedLonf returns a single-zone TM with the given central meridian.
func (cs TransverseMercator) fixedLonf(lonf float64) TransverseMercator {
	cs.Lonf = lonf
	cs.ZoneWidth = 0

	return cs
}

func (cs TransverseMercator) FromGeographic(s Spheroid, lon, lat, h float64) (float64, float64, float64) {
	if cs.ZoneWidth > 0 {
		// EPSG method 9824 prefixes the zone number onto the easting
		// (zone 32 → 32_000_000 + local easting) so the inverse can recover the zone.
		z := cs.zone(lon)
		east, north, h := cs.fixedLonf(cs.centralMeridian(z)).FromGeographic(s, lon, lat, h)

		return float64(z)*1e6 + east, north, h
	}

	phiO := radian(cs.Latf)
	lambdaO := radian(cs.Lonf)
	n := s.F() / (2 - s.F())
	n2 := n * n
	n3 := n * n * n
	n4 := n * n * n * n
	B := (s.A / (1 + n)) * (1 + n2/4 + n4/64)
	h1 := n/2.0 - (2/3.0)*n2 + (5/16.0)*n3 + (41/180.0)*n4
	h2 := (13/48.0)*n2 - (3/5.0)*n3 + (557/1440.0)*n4
	h3 := (61/240.0)*n3 - (103/140.0)*n4
	h4 := (49561 / 161280.0) * n4

	var MO float64

	switch phiO {
	case 0:
		MO = 0
	case math.Pi / 2:
		MO = B * (math.Pi / 2)
	case -math.Pi / 2:
		MO = B * (-math.Pi / 2)
	default:
		Q0 := math.Asinh(math.Tan(phiO)) - (s.E() * math.Atanh(s.E()*math.Sin(phiO)))
		xi00 := math.Atan(math.Sinh(Q0))
		xi01 := h1 * math.Sin(2*xi00)
		xi02 := h2 * math.Sin(4*xi00)
		xi03 := h3 * math.Sin(6*xi00)
		xi04 := h4 * math.Sin(8*xi00)
		xi0 := xi00 + xi01 + xi02 + xi03 + xi04
		MO = B * xi0
	}

	phi := radian(lat)
	lambda := radian(lon)

	Q := math.Asinh(math.Tan(phi)) - s.E()*math.Atanh(s.E()*math.Sin(phi))
	beta := math.Atan(math.Sinh(Q))
	eta0 := math.Atanh(math.Cos(beta) * math.Sin(lambda-lambdaO))
	xi0 := math.Asin(math.Sin(beta) * math.Cosh(eta0))

	xi1 := h1 * math.Sin(2*xi0) * math.Cosh(2*eta0)
	xi2 := h2 * math.Sin(4*xi0) * math.Cosh(4*eta0)
	xi3 := h3 * math.Sin(6*xi0) * math.Cosh(6*eta0)
	xi4 := h4 * math.Sin(8*xi0) * math.Cosh(8*eta0)

	xi := xi0 + xi1 + xi2 + xi3 + xi4

	eta1 := h1 * math.Cos(2*xi0) * math.Sinh(2*eta0)
	eta2 := h2 * math.Cos(4*xi0) * math.Sinh(4*eta0)
	eta3 := h3 * math.Cos(6*xi0) * math.Sinh(6*eta0)
	eta4 := h4 * math.Cos(8*xi0) * math.Sinh(8*eta0)

	eta := eta0 + eta1 + eta2 + eta3 + eta4

	east := cs.Eastf + cs.Scale*B*eta
	north := cs.Northf + cs.Scale*(B*xi-MO)

	return east, north, h
}

func (cs TransverseMercator) ToGeographic(s Spheroid, east, north, h float64) (float64, float64, float64) {
	if cs.ZoneWidth > 0 {
		nZones := int(math.Round(360 / cs.ZoneWidth))
		z := int(math.Floor(east / 1e6))
		if z < 1 {
			z = 1
		}
		if z > nZones {
			z = nZones
		}

		return cs.fixedLonf(cs.centralMeridian(z)).ToGeographic(s, east-float64(z)*1e6, north, h)
	}

	phiO := radian(cs.Latf)
	lambdaO := radian(cs.Lonf)
	n := s.F() / (2 - s.F())
	n2 := n * n
	n3 := n * n * n
	n4 := n * n * n * n
	B := (s.A / (1 + n)) * (1 + n2/4 + n4/64)
	h1 := n/2.0 - (2/3.0)*n2 + (5/16.0)*n3 + (41/180.0)*n4
	h2 := (13/48.0)*n2 - (3/5.0)*n3 + (557/1440.0)*n4
	h3 := (61/240.0)*n3 - (103/140.0)*n4
	h4 := (49561 / 161280.0) * n4
	e := math.Sqrt(s.E2())

	var MO float64

	switch phiO {
	case 0:
		MO = 0
	case math.Pi / 2:
		MO = B * (math.Pi / 2)
	case -math.Pi / 2:
		MO = B * (-math.Pi / 2)
	default:
		Q0 := math.Asinh(math.Tan(phiO)) - (e * math.Atanh(e*math.Sin(phiO)))
		xi00 := math.Atan(math.Sinh(Q0))
		xi01 := h1 * math.Sin(2*xi00)
		xi02 := h2 * math.Sin(4*xi00)
		xi03 := h3 * math.Sin(6*xi00)
		xi04 := h4 * math.Sin(8*xi00)
		xi0 := xi00 + xi01 + xi02 + xi03 + xi04
		MO = B * xi0
	}

	h1i := n/2.0 - (2/3.0)*n2 + (37/96.0)*n3 + (1/360.0)*n4
	h2i := (1/48.0)*n2 - (1/15.0)*n3 + (437/1440.0)*n4
	h3i := (17/480.0)*n3 - (37/840.0)*n4
	h4i := (4397 / 161280.0) * n4

	etai := (east - cs.Eastf) / (B * cs.Scale)
	xii := ((north - cs.Northf) + cs.Scale*MO) / (B * cs.Scale)

	xi1i := h1i * math.Sin(2*xii) * math.Cosh(2*etai)
	xi2i := h2i * math.Sin(4*xii) * math.Cosh(4*etai)
	xi3i := h3i * math.Sin(6*xii) * math.Cosh(6*etai)
	xi4i := h4i * math.Sin(8*xii) * math.Cosh(8*etai)

	xi0i := xii - (xi1i + xi2i + xi3i + xi4i)

	eta1i := h1i * math.Cos(2*xii) * math.Sinh(2*etai)
	eta2i := h2i * math.Cos(4*xii) * math.Sinh(4*etai)
	eta3i := h3i * math.Cos(6*xii) * math.Sinh(6*etai)
	eta4i := h4i * math.Cos(8*xii) * math.Sinh(8*etai)

	eta0i := etai - (eta1i + eta2i + eta3i + eta4i)

	betai := math.Asin(math.Sin(xi0i) / math.Cosh(eta0i))
	Qi := math.Asinh(math.Tan(betai))
	Qii := Qi + (s.E() * math.Atanh(s.E()*math.Tanh(Qi)))

	for range 15 {
		newQ := Qi + (s.E() * math.Atanh(s.E()*math.Tanh(Qii)))
		if math.Abs(newQ-Qii) < 1e-14 {
			break
		}

		Qii = newQ
	}

	phi := math.Atan(math.Sinh(Qii))
	lambda := lambdaO + math.Asin(math.Tanh(eta0i)/math.Cos(betai))

	return degree(lambda), degree(phi), h
}
