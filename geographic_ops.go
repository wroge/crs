package crs

import "encoding/json"

// LongitudeRotation shifts longitude between a local prime meridian and Greenwich
// (or another Greenwich-oriented sibling). Lon is the published offset, degrees
// east of Greenwich. When that offset is the datum meridian, the hop uses
// Datum.PrimeMeridian. ToTarget adds it (local → Greenwich-oriented), FromTarget subtracts.
type LongitudeRotation struct {
	Lon float64 `json:"lon"`
}

func (l LongitudeRotation) String() string {
	return build(l.Type()).addAll("lon", l.Lon).String()
}

func (l LongitudeRotation) Type() string {
	return "longitude_rotation"
}

func (l LongitudeRotation) MarshalJSON() ([]byte, error) {
	type plain LongitudeRotation
	return json.Marshal(struct {
		Type string `json:"type"`
		plain
	}{l.Type(), plain(l)})
}

func (l LongitudeRotation) ToTarget(source, target Spheroid, lon, lat, h float64) (float64, float64, float64, error) {
	return lon + l.Lon, lat, h, nil
}

func (l LongitudeRotation) FromTarget(source, target Spheroid, lon0, lat0, h0 float64) (float64, float64, float64, error) {
	return lon0 - l.Lon, lat0, h0, nil
}

// Identity is a published null datum link (e.g. EPSG:1149): coordinates unchanged,
// kept so accuracy and area-of-use still participate in path selection.
type Identity struct{}

func (v Identity) String() string {
	return v.Type()
}

func (v Identity) Type() string {
	return "identity"
}

func (v Identity) MarshalJSON() ([]byte, error) {
	type plain Identity
	return json.Marshal(struct {
		Type string `json:"type"`
		plain
	}{v.Type(), plain(v)})
}

func (Identity) ToTarget(source, target Spheroid, lon, lat, h float64) (float64, float64, float64, error) {
	return lon, lat, h, nil
}

func (Identity) FromTarget(source, target Spheroid, lon0, lat0, h0 float64) (float64, float64, float64, error) {
	return lon0, lat0, h0, nil
}

type GeographicOffset struct {
	Lat float64 `json:"lat"` // arc-seconds
	Lon float64 `json:"lon"` // arc-seconds
}

func (o GeographicOffset) String() string {
	return build(o.Type()).addAll(
		"lat", o.Lat,
		"lon", o.Lon,
	).String()
}

func (o GeographicOffset) Type() string {
	return "geographic_offset"
}

func (o GeographicOffset) MarshalJSON() ([]byte, error) {
	type plain GeographicOffset
	return json.Marshal(struct {
		Type string `json:"type"`
		plain
	}{o.Type(), plain(o)})
}

func (o GeographicOffset) deg() (dLon, dLat float64) {
	return o.Lon / 3600, o.Lat / 3600
}

func (o GeographicOffset) ToTarget(source, target Spheroid, lon, lat, h float64) (float64, float64, float64, error) {
	dLon, dLat := o.deg()
	return lon + dLon, lat + dLat, h, nil
}

func (o GeographicOffset) FromTarget(source, target Spheroid, lon0, lat0, h0 float64) (float64, float64, float64, error) {
	dLon, dLat := o.deg()
	return lon0 - dLon, lat0 - dLat, h0, nil
}

type Geographic3dOffset struct {
	Lat float64 `json:"lat"` // arc-seconds
	Lon float64 `json:"lon"` // arc-seconds
	H   float64 `json:"h"`   // metres
}

func (o Geographic3dOffset) String() string {
	return build(o.Type()).addAll(
		"lat", o.Lat,
		"lon", o.Lon,
		"h", o.H,
	).String()
}

func (o Geographic3dOffset) Type() string {
	return "geographic_3d_offset"
}

func (o Geographic3dOffset) MarshalJSON() ([]byte, error) {
	type plain Geographic3dOffset
	return json.Marshal(struct {
		Type string `json:"type"`
		plain
	}{o.Type(), plain(o)})
}

func (o Geographic3dOffset) ToTarget(source, target Spheroid, lon, lat, h float64) (float64, float64, float64, error) {
	return lon + o.Lon/3600, lat + o.Lat/3600, h + o.H, nil
}

func (o Geographic3dOffset) FromTarget(source, target Spheroid, lon0, lat0, h0 float64) (float64, float64, float64, error) {
	return lon0 - o.Lon/3600, lat0 - o.Lat/3600, h0 - o.H, nil
}
