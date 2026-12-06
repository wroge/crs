package crs

import "encoding/json"

type Geographic struct{}

func (g Geographic) String() string {
	return g.Type()
}

func (g Geographic) Type() string {
	return "geographic"
}

func (g Geographic) MarshalJSON() ([]byte, error) {
	type plain Geographic
	return json.Marshal(struct {
		Type string `json:"type"`
		plain
	}{g.Type(), plain(g)})
}

func (g Geographic) FromGeographic(s Spheroid, lon, lat, h float64) (float64, float64, float64) {
	return lon, lat, h
}

func (g Geographic) ToGeographic(s Spheroid, lon, lat, h float64) (float64, float64, float64) {
	return lon, lat, h
}
