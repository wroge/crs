package crs

import (
	"encoding/json"
	"math"
)

type HotineObliqueMercatorA struct {
	Lonf   float64 `json:"lonf"`
	Latf   float64 `json:"latf"`
	Alpha  float64 `json:"azimuth"`
	Gamma  float64 `json:"gamma"`
	Scale  float64 `json:"scale"`
	Eastf  float64 `json:"eastf"`
	Northf float64 `json:"northf"`
}

func (cs HotineObliqueMercatorA) String() string {
	return build(cs.Type()).addAll(
		"lonf", cs.Lonf,
		"latf", cs.Latf,
		"azimuth", cs.Alpha,
		"gamma", cs.Gamma,
		"scale", cs.Scale,
		"eastf", cs.Eastf,
		"northf", cs.Northf,
	).String()
}

func (cs HotineObliqueMercatorA) Type() string {
	return "hotine_oblique_mercator_a"
}

func (cs HotineObliqueMercatorA) MarshalJSON() ([]byte, error) {
	type plain HotineObliqueMercatorA
	return json.Marshal(struct {
		Type string `json:"type"`
		plain
	}{cs.Type(), plain(cs)})
}

type hotineConsts struct {
	A, B, H, gamma0, lon0, gammaC, uC float64
}

func (cs HotineObliqueMercatorA) consts(s Spheroid) hotineConsts {
	return hotineConstants(s, cs.Latf, cs.Lonf, cs.Alpha, cs.Gamma, cs.Scale)
}

// hotineConstants are the constants shared by both Hotine variants. uC is the
// distance of the projection centre from the natural origin along the initial line.
func hotineConstants(s Spheroid, latf, lonf, alpha, gamma, scale float64) hotineConsts {
	a := s.A
	e := s.E()
	e2 := s.E2()
	kC := scale
	if kC == 0 {
		kC = 1
	}

	phiC := radian(latf)
	lambdaC := radian(lonf)
	alphaC := radian(alpha)
	gammaC := radian(gamma)

	sinPhi := math.Sin(phiC)
	cosPhi := math.Cos(phiC)
	sLat := sign(sinPhi)

	B := math.Sqrt(1 + (e2*math.Pow(cosPhi, 4))/(1-e2))
	A := a * B * kC * math.Sqrt(1-e2) / (1 - e2*sinPhi*sinPhi)
	t0 := math.Tan(math.Pi/4-phiC/2) /
		math.Pow((1-e*sinPhi)/(1+e*sinPhi), e/2)
	D := B * math.Sqrt(1-e2) / (cosPhi * math.Sqrt(1-e2*sinPhi*sinPhi))
	D2 := D * D
	if D < 1 {
		D2 = 1
	}
	F := D + math.Sqrt(D2-1)*sLat
	H := F * math.Pow(t0, B)
	G := (F - 1/F) / 2
	gamma0 := math.Asin(clamp(math.Sin(alphaC)/D, -1, 1))
	lon0 := lambdaC - math.Asin(clamp(G*math.Tan(gamma0), -1, 1))/B
	// For an azimuth of 90° this equals the special case A (λC − λ0) of the
	// Guidance Note, because then G tan γ0 = 1 and λC − λ0 = π / (2B).
	uC := A / B * math.Atan2(math.Sqrt(D2-1), math.Cos(alphaC)) * sLat

	return hotineConsts{A: A, B: B, H: H, gamma0: gamma0, lon0: lon0, gammaC: gammaC, uC: uC}
}

func (cs HotineObliqueMercatorA) FromGeographic(s Spheroid, lon, lat, h float64) (float64, float64, float64) {
	c := cs.consts(s)
	u, v := c.skew(s, lon, lat)

	east := v*math.Cos(c.gammaC) + u*math.Sin(c.gammaC) + cs.Eastf
	north := u*math.Cos(c.gammaC) - v*math.Sin(c.gammaC) + cs.Northf
	return east, north, h
}

func (cs HotineObliqueMercatorA) ToGeographic(s Spheroid, east, north, h float64) (float64, float64, float64) {
	c := cs.consts(s)

	v := (east-cs.Eastf)*math.Cos(c.gammaC) - (north-cs.Northf)*math.Sin(c.gammaC)
	u := (north-cs.Northf)*math.Cos(c.gammaC) + (east-cs.Eastf)*math.Sin(c.gammaC)

	lon, lat := c.unskew(s, u, v)
	return lon, lat, h
}

// skew returns the (u, v) coordinates of a point relative to the natural origin.
func (c hotineConsts) skew(s Spheroid, lon, lat float64) (u, v float64) {
	e := s.E()
	phi := radian(lat)
	dLam := wrapPi(radian(lon) - c.lon0)

	t := math.Tan(math.Pi/4-phi/2) /
		math.Pow((1-e*math.Sin(phi))/(1+e*math.Sin(phi)), e/2)
	Q := c.H / math.Pow(t, c.B)
	S := (Q - 1/Q) / 2
	T := (Q + 1/Q) / 2
	V := math.Sin(c.B * dLam)
	U := (-V*math.Cos(c.gamma0) + S*math.Sin(c.gamma0)) / T

	v = c.A * math.Log((1-U)/(1+U)) / (2 * c.B)
	u = c.A * math.Atan2(
		S*math.Cos(c.gamma0)+V*math.Sin(c.gamma0),
		math.Cos(c.B*dLam),
	) / c.B

	return u, v
}

// unskew is the inverse of skew and returns degrees.
func (c hotineConsts) unskew(s Spheroid, u, v float64) (lon, lat float64) {
	e2 := s.E2()
	e4 := e2 * e2
	e6 := e4 * e2
	e8 := e4 * e4

	Q := math.Exp(-(c.B * v / c.A))
	S := (Q - 1/Q) / 2
	T := (Q + 1/Q) / 2
	V := math.Sin(c.B * u / c.A)
	U := (V*math.Cos(c.gamma0) + S*math.Sin(c.gamma0)) / T
	t := math.Pow(c.H/math.Sqrt((1+U)/(1-U)), 1/c.B)

	chi := math.Pi/2 - 2*math.Atan(t)
	phi := chi +
		(e2/2+5*e4/24+e6/12+13*e8/360)*math.Sin(2*chi) +
		(7*e4/48+29*e6/240+811*e8/11520)*math.Sin(4*chi) +
		(7*e6/120+81*e8/1120)*math.Sin(6*chi) +
		(4279*e8/161280)*math.Sin(8*chi)

	lam := c.lon0 - math.Atan2(
		S*math.Cos(c.gamma0)-V*math.Sin(c.gamma0),
		math.Cos(c.B*u/c.A),
	)/c.B

	return degree(lam), degree(phi)
}

// HotineObliqueMercatorB is EPSG method 9815. Eastf and Northf are the grid
// coordinates of the projection centre (EC, NC), not of the natural origin.
type HotineObliqueMercatorB struct {
	Lonf   float64 `json:"lonf"`
	Latf   float64 `json:"latf"`
	Alpha  float64 `json:"azimuth"`
	Gamma  float64 `json:"gamma"`
	Scale  float64 `json:"scale"`
	Eastf  float64 `json:"eastf"`
	Northf float64 `json:"northf"`
}

func (cs HotineObliqueMercatorB) String() string {
	return build(cs.Type()).addAll(
		"lonf", cs.Lonf,
		"latf", cs.Latf,
		"azimuth", cs.Alpha,
		"gamma", cs.Gamma,
		"scale", cs.Scale,
		"eastf", cs.Eastf,
		"northf", cs.Northf,
	).String()
}

func (cs HotineObliqueMercatorB) Type() string {
	return "hotine_oblique_mercator_b"
}

func (cs HotineObliqueMercatorB) MarshalJSON() ([]byte, error) {
	type plain HotineObliqueMercatorB
	return json.Marshal(struct {
		Type string `json:"type"`
		plain
	}{cs.Type(), plain(cs)})
}

func (cs HotineObliqueMercatorB) FromGeographic(s Spheroid, lon, lat, h float64) (float64, float64, float64) {
	c := hotineConstants(s, cs.Latf, cs.Lonf, cs.Alpha, cs.Gamma, cs.Scale)
	u, v := c.skew(s, lon, lat)
	u -= c.uC

	east := v*math.Cos(c.gammaC) + u*math.Sin(c.gammaC) + cs.Eastf
	north := u*math.Cos(c.gammaC) - v*math.Sin(c.gammaC) + cs.Northf
	return east, north, h
}

func (cs HotineObliqueMercatorB) ToGeographic(s Spheroid, east, north, h float64) (float64, float64, float64) {
	c := hotineConstants(s, cs.Latf, cs.Lonf, cs.Alpha, cs.Gamma, cs.Scale)

	v := (east-cs.Eastf)*math.Cos(c.gammaC) - (north-cs.Northf)*math.Sin(c.gammaC)
	u := (north-cs.Northf)*math.Cos(c.gammaC) + (east-cs.Eastf)*math.Sin(c.gammaC) + c.uC

	lon, lat := c.unskew(s, u, v)
	return lon, lat, h
}
