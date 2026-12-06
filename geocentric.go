package crs

import "encoding/json"

type Geocentric struct{}

func (g Geocentric) String() string {
	return g.Type()
}

func (g Geocentric) Type() string {
	return "geocentric"
}

func (g Geocentric) MarshalJSON() ([]byte, error) {
	type plain Geocentric
	return json.Marshal(struct {
		Type string `json:"type"`
		plain
	}{g.Type(), plain(g)})
}

func (g Geocentric) FromGeographic(s Spheroid, lon, lat, h float64) (float64, float64, float64) {
	return s.GeographicToGeocentric(lon, lat, h)
}

func (g Geocentric) ToGeographic(s Spheroid, x, y, z float64) (float64, float64, float64) {
	return s.GeocentricToGeographic(x, y, z)
}
