package crs

import "encoding/json"

// MolodenskyBadekas holds its rotations in the Position Vector convention.
// String and MarshalJSON print them under the Coordinate Frame name
// molodensky_badekas, so the sign is flipped there.
type MolodenskyBadekas struct {
	Tx float64 `json:"tx"`
	Ty float64 `json:"ty"`
	Tz float64 `json:"tz"`
	Rx float64 `json:"rx"`
	Ry float64 `json:"ry"`
	Rz float64 `json:"rz"`
	Ds float64 `json:"ds"`
	Px float64 `json:"px"`
	Py float64 `json:"py"`
	Pz float64 `json:"pz"`
}

func (m MolodenskyBadekas) String() string {
	return build(m.Type()).addAll(
		"tx", m.Tx,
		"ty", m.Ty,
		"tz", m.Tz,
		"rx", -m.Rx,
		"ry", -m.Ry,
		"rz", -m.Rz,
		"ds", m.Ds,
		"px", m.Px,
		"py", m.Py,
		"pz", m.Pz,
	).String()
}

func (m MolodenskyBadekas) Type() string {
	return "molodensky_badekas"
}

// MarshalJSON restores the published Coordinate Frame rotation signs.
func (m MolodenskyBadekas) MarshalJSON() ([]byte, error) {
	type plain MolodenskyBadekas
	m.Rx, m.Ry, m.Rz = -m.Rx, -m.Ry, -m.Rz
	return json.Marshal(struct {
		Type string `json:"type"`
		plain
	}{m.Type(), plain(m)})
}

func (m MolodenskyBadekas) ToTarget(source, target Spheroid, lon, lat, h float64) (float64, float64, float64, error) {
	x, y, z := source.GeographicToGeocentric(lon, lat, h)
	x0, y0, z0 := calcMolodenskyBadekas(x, y, z, m.Tx, m.Ty, m.Tz, m.Rx, m.Ry, m.Rz, m.Ds, m.Px, m.Py, m.Pz)
	lon0, lat0, h0 := target.GeocentricToGeographic(x0, y0, z0)
	return lon0, lat0, h0, nil
}

func (m MolodenskyBadekas) FromTarget(source, target Spheroid, lon0, lat0, h0 float64) (float64, float64, float64, error) {
	x0, y0, z0 := source.GeographicToGeocentric(lon0, lat0, h0)
	x, y, z := calcMolodenskyBadekasInverse(x0, y0, z0, m.Tx, m.Ty, m.Tz, m.Rx, m.Ry, m.Rz, m.Ds, m.Px, m.Py, m.Pz)
	lon, lat, h := target.GeocentricToGeographic(x, y, z)

	return lon, lat, h, nil
}

func calcMolodenskyBadekas(x, y, z, tx, ty, tz, rx, ry, rz, ds, px, py, pz float64) (x1, y1, z1 float64) {
	x1, y1, z1 = calcHelmert(x-px, y-py, z-pz, tx, ty, tz, rx, ry, rz, ds)

	return x1 + px, y1 + py, z1 + pz
}

func calcMolodenskyBadekasInverse(x1, y1, z1, tx, ty, tz, rx, ry, rz, ds, px, py, pz float64) (x, y, z float64) {
	x, y, z = calcHelmertInverse(x1-px, y1-py, z1-pz, tx, ty, tz, rx, ry, rz, ds)
	return x + px, y + py, z + pz
}
