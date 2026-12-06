package crs

import "encoding/json"

type PositionVector struct {
	Tx float64 `json:"tx"`
	Ty float64 `json:"ty"`
	Tz float64 `json:"tz"`
	Rx float64 `json:"rx"`
	Ry float64 `json:"ry"`
	Rz float64 `json:"rz"`
	Ds float64 `json:"ds"`
}

func (pc PositionVector) String() string {
	return build(pc.Type()).addAll(
		"tx", pc.Tx,
		"ty", pc.Ty,
		"tz", pc.Tz,
		"rx", pc.Rx,
		"ry", pc.Ry,
		"rz", pc.Rz,
		"ds", pc.Ds,
	).String()
}

func (pc PositionVector) Type() string {
	return "position_vector"
}

func (pc PositionVector) MarshalJSON() ([]byte, error) {
	type plain PositionVector
	return json.Marshal(struct {
		Type string `json:"type"`
		plain
	}{pc.Type(), plain(pc)})
}

func (pv PositionVector) FromTarget(source Spheroid, target Spheroid, lon0 float64, lat0 float64, h0 float64) (float64, float64, float64, error) {
	x0, y0, z0 := source.GeographicToGeocentric(lon0, lat0, h0)

	x, y, z := calcHelmertInverse(x0, y0, z0, pv.Tx, pv.Ty, pv.Tz, pv.Rx, pv.Ry, pv.Rz, pv.Ds)

	lon, lat, h := target.GeocentricToGeographic(x, y, z)

	return lon, lat, h, nil
}

func (pv PositionVector) ToTarget(source Spheroid, target Spheroid, lon float64, lat float64, h float64) (float64, float64, float64, error) {
	x, y, z := source.GeographicToGeocentric(lon, lat, h)

	x0, y0, z0 := calcHelmert(x, y, z, pv.Tx, pv.Ty, pv.Tz, pv.Rx, pv.Ry, pv.Rz, pv.Ds)

	lon0, lat0, h0 := target.GeocentricToGeographic(x0, y0, z0)

	return lon0, lat0, h0, nil
}

func calcHelmert(x, y, z, tx, ty, tz, rx, ry, rz, ds float64) (x1, y1, z1 float64) {
	x1 = (1+ds*ppm)*(x+z*ry*asec-y*rz*asec) + tx
	y1 = (1+ds*ppm)*(y+x*rz*asec-z*rx*asec) + ty
	z1 = (1+ds*ppm)*(z+y*rx*asec-x*ry*asec) + tz

	return x1, y1, z1
}

// calcHelmertInverse undoes calcHelmert exactly. The linearised rotation is
// I+K with K skew-symmetric (K·v = w×v), whose inverse is
// (I - K + w·wᵀ) / (1+|w|²). Negating the parameters, or PROJ's transpose,
// leaves errors of about a millimetre.
func calcHelmertInverse(x1, y1, z1, tx, ty, tz, rx, ry, rz, ds float64) (x, y, z float64) {
	s := 1 + ds*ppm
	dx, dy, dz := (x1-tx)/s, (y1-ty)/s, (z1-tz)/s
	rx, ry, rz = rx*asec, ry*asec, rz*asec

	dot := rx*dx + ry*dy + rz*dz
	n := 1 + rx*rx + ry*ry + rz*rz

	x = (dx - (ry*dz - rz*dy) + rx*dot) / n
	y = (dy - (rz*dx - rx*dz) + ry*dot) / n
	z = (dz - (rx*dy - ry*dx) + rz*dot) / n

	return x, y, z
}
