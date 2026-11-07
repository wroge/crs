package crs

import (
	"encoding/json"
	"fmt"
	"strings"
)

// dslName is the snake_case token already used by String and the datum files.
func dslName(v fmt.Stringer) string {
	s := strings.TrimPrefix(v.String(), "operation=")
	if i := strings.IndexByte(s, ' '); i >= 0 {
		s = s[:i]
	}
	return s
}

var (
	_ json.Marshaler = CRS{}
	_ json.Marshaler = Transformation{}
	_ json.Marshaler = Inverse{}
	_ json.Marshaler = Geographic{}
	_ json.Marshaler = Geocentric{}
	_ json.Marshaler = Identity{}
	_ json.Marshaler = HorizontalGrid("")
	_ json.Marshaler = VerticalGrid("")
	_ json.Marshaler = PositionVector{}
	_ json.Marshaler = LambertConformalConic2SPBelgium{}
)

// jsonType encodes an interface value by calling its json.Marshaler method.
type jsonType struct {
	v any
}

func (j jsonType) MarshalJSON() ([]byte, error) {
	if j.v == nil {
		return []byte("null"), nil
	}
	m, ok := j.v.(json.Marshaler)
	if !ok {
		return nil, fmt.Errorf("%T does not implement json.Marshaler", j.v)
	}
	return m.MarshalJSON()
}

// marshalFields writes v, which must not implement json.Marshaler, and puts the type name first.
func marshalFields(name string, v any) ([]byte, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	typeName, err := json.Marshal(name)
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 || raw[0] != '{' {
		return json.Marshal(struct {
			Type  json.RawMessage `json:"type"`
			Value json.RawMessage `json:"value"`
		}{typeName, raw})
	}

	out := make([]byte, 0, len(raw)+len(typeName)+10)
	out = append(out, `{"type":`...)
	out = append(out, typeName...)
	if len(raw) > 2 {
		out = append(out, ',')
		out = append(out, raw[1:]...)
		return out, nil
	}
	out = append(out, '}')
	return out, nil
}

func (Geographic) MarshalJSON() ([]byte, error) {
	type plain Geographic
	return marshalFields(dslName(Geographic{}), plain{})
}

func (Geocentric) MarshalJSON() ([]byte, error) {
	type plain Geocentric
	return marshalFields(dslName(Geocentric{}), plain{})
}

func (Identity) MarshalJSON() ([]byte, error) {
	type plain Identity
	return marshalFields(dslName(Identity{}), plain{})
}

func (v HorizontalGrid) MarshalJSON() ([]byte, error) {
	type plain HorizontalGrid
	return marshalFields(dslName(v), plain(v))
}

func (v VerticalGrid) MarshalJSON() ([]byte, error) {
	type plain VerticalGrid
	return marshalFields(dslName(v), plain(v))
}

func (v PositionVector) MarshalJSON() ([]byte, error) {
	type plain PositionVector
	return marshalFields(dslName(v), plain(v))
}

func (v TimeSpecificPositionVector) MarshalJSON() ([]byte, error) {
	type plain TimeSpecificPositionVector
	return marshalFields(dslName(v), plain(v))
}

func (v TimeDependentPositionVector) MarshalJSON() ([]byte, error) {
	type plain TimeDependentPositionVector
	return marshalFields(dslName(v), plain(v))
}

func (v CoordinateFrameFullMatrix) MarshalJSON() ([]byte, error) {
	type plain CoordinateFrameFullMatrix
	return marshalFields(dslName(v), plain(v))
}

func (v MolodenskyBadekas) MarshalJSON() ([]byte, error) {
	type plain MolodenskyBadekas
	return marshalFields(dslName(v), plain(v))
}

func (v LongitudeRotation) MarshalJSON() ([]byte, error) {
	type plain LongitudeRotation
	return marshalFields(dslName(v), plain(v))
}

func (v GeographicOffset) MarshalJSON() ([]byte, error) {
	type plain GeographicOffset
	return marshalFields(dslName(v), plain(v))
}

func (v Geographic3dOffset) MarshalJSON() ([]byte, error) {
	type plain Geographic3dOffset
	return marshalFields(dslName(v), plain(v))
}

func (v VerticalOffset) MarshalJSON() ([]byte, error) {
	type plain VerticalOffset
	return marshalFields(dslName(v), plain(v))
}

func (v VerticalOffsetAndSlope) MarshalJSON() ([]byte, error) {
	type plain VerticalOffsetAndSlope
	return marshalFields(dslName(v), plain(v))
}

func (v VelocityGrid) MarshalJSON() ([]byte, error) {
	type plain VelocityGrid
	return marshalFields(dslName(v), plain(v))
}

func (v AzimuthalEquidistant) MarshalJSON() ([]byte, error) {
	type plain AzimuthalEquidistant
	return marshalFields(dslName(v), plain(v))
}

func (v TransverseMercator) MarshalJSON() ([]byte, error) {
	type plain TransverseMercator
	return marshalFields(dslName(v), plain(v))
}

func (v AmericanPolyconic) MarshalJSON() ([]byte, error) {
	type plain AmericanPolyconic
	return marshalFields(dslName(v), plain(v))
}

func (v NewZealandMapGrid) MarshalJSON() ([]byte, error) {
	type plain NewZealandMapGrid
	return marshalFields(dslName(v), plain(v))
}

func (v HotineObliqueMercatorA) MarshalJSON() ([]byte, error) {
	type plain HotineObliqueMercatorA
	return marshalFields(dslName(v), plain(v))
}

func (v ModifiedAzimuthalEquidistant) MarshalJSON() ([]byte, error) {
	type plain ModifiedAzimuthalEquidistant
	return marshalFields(dslName(v), plain(v))
}

func (v GuamProjection) MarshalJSON() ([]byte, error) {
	type plain GuamProjection
	return marshalFields(dslName(v), plain(v))
}

func (v ObliqueStereographic) MarshalJSON() ([]byte, error) {
	type plain ObliqueStereographic
	return marshalFields(dslName(v), plain(v))
}

func (v ColombiaUrban) MarshalJSON() ([]byte, error) {
	type plain ColombiaUrban
	return marshalFields(dslName(v), plain(v))
}

func (v LabordeObliqueMercator) MarshalJSON() ([]byte, error) {
	type plain LabordeObliqueMercator
	return marshalFields(dslName(v), plain(v))
}

func (v CassiniSoldner) MarshalJSON() ([]byte, error) {
	type plain CassiniSoldner
	return marshalFields(dslName(v), plain(v))
}

func (v BonneSouthOrientated) MarshalJSON() ([]byte, error) {
	type plain BonneSouthOrientated
	return marshalFields(dslName(v), plain(v))
}

func (v EqualEarth) MarshalJSON() ([]byte, error) {
	type plain EqualEarth
	return marshalFields(dslName(v), plain(v))
}

func (v LambertCylindricalEqualArea) MarshalJSON() ([]byte, error) {
	type plain LambertCylindricalEqualArea
	return marshalFields(dslName(v), plain(v))
}

func (v LambertCylindricalEqualAreaSpherical) MarshalJSON() ([]byte, error) {
	type plain LambertCylindricalEqualAreaSpherical
	return marshalFields(dslName(v), plain(v))
}

func (v EquidistantCylindrical) MarshalJSON() ([]byte, error) {
	type plain EquidistantCylindrical
	return marshalFields(dslName(v), plain(v))
}

func (v WebMercator) MarshalJSON() ([]byte, error) {
	type plain WebMercator
	return marshalFields(dslName(v), plain(v))
}

func (v MercatorA) MarshalJSON() ([]byte, error) {
	type plain MercatorA
	return marshalFields(dslName(v), plain(v))
}

func (v MercatorB) MarshalJSON() ([]byte, error) {
	type plain MercatorB
	return marshalFields(dslName(v), plain(v))
}

func (v LambertConicNearConformal) MarshalJSON() ([]byte, error) {
	type plain LambertConicNearConformal
	return marshalFields(dslName(v), plain(v))
}

func (v AlbersEqualArea) MarshalJSON() ([]byte, error) {
	type plain AlbersEqualArea
	return marshalFields(dslName(v), plain(v))
}

func (v LambertConformalConic2SPMichigan) MarshalJSON() ([]byte, error) {
	type plain LambertConformalConic2SPMichigan
	return marshalFields(dslName(v), plain(v))
}

func (v LambertConformalConic2SPBelgium) MarshalJSON() ([]byte, error) {
	type plain LambertConformalConic2SPBelgium
	return marshalFields(dslName(v), plain(v))
}

func (v LambertConformalConic1SPVariantB) MarshalJSON() ([]byte, error) {
	type plain LambertConformalConic1SPVariantB
	return marshalFields(dslName(v), plain(v))
}

func (v LambertConformalConic2SP) MarshalJSON() ([]byte, error) {
	type plain LambertConformalConic2SP
	return marshalFields(dslName(v), plain(v))
}

func (v LambertConformalConic) MarshalJSON() ([]byte, error) {
	type plain LambertConformalConic
	return marshalFields(dslName(v), plain(v))
}

func (v HyperbolicCassiniSoldner) MarshalJSON() ([]byte, error) {
	type plain HyperbolicCassiniSoldner
	return marshalFields(dslName(v), plain(v))
}

func (v SwissObliqueMercator) MarshalJSON() ([]byte, error) {
	type plain SwissObliqueMercator
	return marshalFields(dslName(v), plain(v))
}

func (v TunisiaMiningGrid) MarshalJSON() ([]byte, error) {
	type plain TunisiaMiningGrid
	return marshalFields(dslName(v), plain(v))
}

func (v KrovakModified) MarshalJSON() ([]byte, error) {
	type plain KrovakModified
	return marshalFields(dslName(v), plain(v))
}

func (v PolarStereographicA) MarshalJSON() ([]byte, error) {
	type plain PolarStereographicA
	return marshalFields(dslName(v), plain(v))
}

func (v PolarStereographicB) MarshalJSON() ([]byte, error) {
	type plain PolarStereographicB
	return marshalFields(dslName(v), plain(v))
}

func (v PolarStereographicC) MarshalJSON() ([]byte, error) {
	type plain PolarStereographicC
	return marshalFields(dslName(v), plain(v))
}

func (v LocalOrthographic) MarshalJSON() ([]byte, error) {
	type plain LocalOrthographic
	return marshalFields(dslName(v), plain(v))
}

func (v LambertAzimuthalEqualArea) MarshalJSON() ([]byte, error) {
	type plain LambertAzimuthalEqualArea
	return marshalFields(dslName(v), plain(v))
}

func (v LambertAzimuthalEqualAreaSpherical) MarshalJSON() ([]byte, error) {
	type plain LambertAzimuthalEqualAreaSpherical
	return marshalFields(dslName(v), plain(v))
}

func (v Krovak) MarshalJSON() ([]byte, error) {
	type plain Krovak
	return marshalFields(dslName(v), plain(v))
}
