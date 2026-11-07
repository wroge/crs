// Package crs provides coordinate reference systems, map projections, and
// datum transformations.
package crs

import (
	"encoding/json"
	"fmt"
)

type TransformFunc func(float64, float64, float64) (float64, float64, float64, error)

func (f TransformFunc) Round(dec int) TransformFunc {
	return f.RoundAxis(dec, dec, dec)
}

func (f TransformFunc) RoundAxis(decA, decB, decC int) TransformFunc {
	return func(a, b, c float64) (float64, float64, float64, error) {
		a, b, c, err := f(a, b, c)

		return round(a, decA), round(b, decB), round(c, decC), err
	}
}

type Conversion interface {
	ToGeographic(s Spheroid, a, b, c float64) (lon, lat, h float64)
	FromGeographic(s Spheroid, lon, lat, h float64) (a, b, c float64)
}

type CRS struct {
	Conversion  Conversion  `json:"conversion"`
	Datum       Datum       `json:"datum"`
	BoundingBox BoundingBox `json:"bbox"`
	Unit        Unit        `json:"unit"`
}

func (crs CRS) String() string {
	return build("").addAll(
		"conversion", crs.Conversion,
		"bbox", crs.BoundingBox,
		"datum", crs.Datum.Name,
		"unit", crs.Unit,
	).String()
}

// MarshalJSON encodes the system. The conversion keeps its concrete type name.
// Datum transformations encode through Transformation.MarshalJSON, so a target datum is only its name.
func (crs CRS) MarshalJSON() ([]byte, error) {
	var conversion any
	if crs.Conversion != nil {
		conversion = jsonType{crs.Conversion}
	}
	return json.Marshal(struct {
		Conversion  any         `json:"conversion"`
		Datum       Datum       `json:"datum"`
		BoundingBox BoundingBox `json:"bbox"`
		Unit        Unit        `json:"unit"`
	}{
		Conversion:  conversion,
		Datum:       crs.Datum,
		BoundingBox: crs.BoundingBox,
		Unit:        crs.Unit,
	})
}

// WithUnit returns a copy of crs that expects/returns coordinates in u.
// Projection parameters and internal maths stay in metres/degrees.
func (crs CRS) WithUnit(u Unit) CRS {
	crs.Unit = u

	return crs
}

func (crs CRS) TransformTo(to CRS) (TransformFunc, error) {
	var err error

	crs, err = crs.Restrict(to.BoundingBox)
	if err != nil {
		return nil, err
	}

	to, err = to.Restrict(crs.BoundingBox)
	if err != nil {
		return nil, err
	}

	fromUnit := crs.Unit
	if fromUnit.Name == "" {
		fromUnit = defaultUnit(crs.Conversion)
	}

	toUnit := to.Unit
	if toUnit.Name == "" {
		toUnit = defaultUnit(to.Conversion)
	}

	_, fromGeocentric := crs.Conversion.(Geocentric)
	_, toGeocentric := to.Conversion.(Geocentric)

	return func(a, b, c float64) (float64, float64, float64, error) {
		a, b, c = fromUnit.toInternal(a, b, c, fromGeocentric)
		lon, lat, h := crs.Conversion.ToGeographic(crs.Datum.Spheroid, a, b, c)

		// Areas of use are Greenwich longitudes. Geographic input and the
		// inverse projection are relative to the source datum prime meridian.
		// EPSG may publish different areas of use for geographic vs projected CRS
		// that share a datum (e.g. Guam 1963 geographic vs Yap Islands). Same-datum
		// hops are allowed when the point lies in either CRS extent.
		glon := lon + crs.Datum.primeMeridianLongitude()
		inFrom := crs.BoundingBox.Contains(glon, lat)
		inTo := to.BoundingBox.Contains(glon, lat)
		if crs.Datum.Name == to.Datum.Name {
			if !inFrom && !inTo {
				return 0, 0, 0, fmt.Errorf("out of bounds: [%f,%f]", lon, lat)
			}
		} else if !inFrom || !inTo {
			return 0, 0, 0, fmt.Errorf("out of bounds: [%f,%f]", lon, lat)
		}

		if crs.Datum.Name != to.Datum.Name {
			var err error

			lon, lat, h, err = crs.Datum.TransformTo(to.Datum, lon, lat, h)
			if err != nil {
				return 0, 0, 0, err
			}
		}

		a1, b1, c1 := to.Conversion.FromGeographic(to.Datum.Spheroid, lon, lat, h)
		a1, b1, c1 = toUnit.fromInternal(a1, b1, c1, toGeocentric)

		return a1, b1, c1, nil
	}, nil
}

func (crs CRS) Restrict(bbox ...BoundingBox) (CRS, error) {
	datum, err := crs.Datum.Restrict(bbox...)
	if err != nil {
		return crs, err
	}

	crs.Datum = datum

	return crs, nil
}

// AtEpoch evaluates time-dependent datum operations at the given coordinate epoch
// (decimal year), mirroring Restrict as a pre-Transform datum rewrite.
// Time-specific Helmerts are only kept when epoch matches their transformation epoch.
func (crs CRS) AtEpoch(epoch float64) CRS {
	crs.Datum = crs.Datum.AtEpoch(epoch)

	return crs
}

// Definition is an EPSG code, a definition string, or a CRS value.
type Definition interface {
	CRS | int | string
}

func Load[D Definition](def D, bbox ...BoundingBox) (CRS, error) {
	switch c := any(def).(type) {
	case int:
		out, err := loadEPSG(c)
		if err != nil {
			return CRS{}, err
		}

		return out.Restrict(bbox...)
	case string:
		out, err := parseCRS(c)
		if err != nil {
			return CRS{}, err
		}

		return out.Restrict(bbox...)
	case CRS:
		return c.Restrict(bbox...)
	}

	return CRS{}, fmt.Errorf("invalid crs")
}

func Transform[F, T Definition](from F, to T) (TransformFunc, error) {
	fromCRS, err := Load(from)
	if err != nil {
		return nil, err
	}

	toCRS, err := Load(to)
	if err != nil {
		return nil, err
	}

	return fromCRS.TransformTo(toCRS)
}

// TransformAt is Transform with both datums evaluated at epoch (decimal year).
// The point selects the datum operation. Restrict filters the listed operations only.
func TransformAt[F, T Definition](from F, to T, epoch float64) (TransformFunc, error) {
	fromCRS, err := Load(from)
	if err != nil {
		return nil, err
	}

	toCRS, err := Load(to)
	if err != nil {
		return nil, err
	}

	return fromCRS.AtEpoch(epoch).TransformTo(toCRS.AtEpoch(epoch))
}
