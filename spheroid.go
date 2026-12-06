package crs

import (
	"math"
	"strconv"
)

type Spheroid struct {
	Name string  `json:"name"`
	A    float64 `json:"a"`
	Fi   float64 `json:"fi"`
	// EPSG is the ellipsoid code, for example 7030 for WGS 84.
	// It is the epsg token in the spheroid file, after a and fi.
	// Zero means the record has no code.
	EPSG int `json:"epsg,omitempty"`
}

func (s Spheroid) String() string {
	b := build("").add("a", s.A).add("fi", s.Fi)
	if s.EPSG != 0 {
		b = b.add("epsg", strconv.Itoa(s.EPSG))
	}
	return b.String()
}

func (s Spheroid) F() float64 {
	if s.Fi == 0 {
		return 0
	}

	return 1 / s.Fi
}

func (s Spheroid) A2() float64 {
	return s.A * s.A
}

func (s Spheroid) F2() float64 {
	f := s.F()

	return f * f
}

func (s Spheroid) B() float64 {
	return s.A * (1 - s.F())
}

func (s Spheroid) E2() float64 {
	if s.Fi == 0 {
		return 0
	}
	return 2/s.Fi - s.F2()
}

func (s Spheroid) E() float64 {

	return math.Sqrt(s.E2())

}

func (s Spheroid) E4() float64 {
	e2 := s.E2()

	return e2 * e2
}

func (s Spheroid) E6() float64 {
	e2 := s.E2()

	return e2 * e2 * e2
}

func (s Spheroid) Ei() float64 {
	e2 := s.E2()
	t := math.Sqrt(1 - e2)

	return (1 - t) / (1 + t)
}

func (s Spheroid) Ei2() float64 {
	ei := s.Ei()

	return ei * ei
}

func (s Spheroid) Ei3() float64 {
	ei := s.Ei()

	return ei * ei * ei
}

func (s Spheroid) Ei4() float64 {
	ei := s.Ei()

	return ei * ei * ei * ei
}

func (s Spheroid) GeographicToGeocentric(lon, lat, h float64) (x, y, z float64) {
	n := s.A / math.Sqrt(1-s.E2()*intPow(math.Sin(radian(lat)), 2))

	x = (n + h) * math.Cos(radian(lon)) * math.Cos(radian(lat))
	y = (n + h) * math.Cos(radian(lat)) * math.Sin(radian(lon))
	z = (n*intPow(s.A*(1-s.F()), 2)/(s.A2()) + h) * math.Sin(radian(lat))

	return x, y, z
}

// GeocentricToGeographic uses Bowring's formula with two iterations. One
// iteration is exact on the ellipsoid but drifts by decimetres at satellite
// heights; the second brings that below a micrometre.
func (s Spheroid) GeocentricToGeographic(x, y, z float64) (lon, lat, h float64) {
	a, b, e2 := s.A, s.B(), s.E2()
	ep2b := e2 * s.A2() / b
	sd := math.Hypot(x, y)

	var sinB, cosB float64
	sinT, cosT := math.Sincos(math.Atan2(z*a, sd*b))
	for range 2 {
		sinB, cosB = math.Sincos(math.Atan2(z+ep2b*sinT*sinT*sinT, sd-e2*a*cosT*cosT*cosT))
		sinT, cosT = math.Sincos(math.Atan2(b*sinB, a*cosB))
	}

	h = sd*cosB + z*sinB - a*math.Sqrt(1-e2*sinB*sinB)
	lon = degree(math.Atan2(y, x))
	lat = degree(math.Atan2(sinB, cosB))

	return lon, lat, h
}
