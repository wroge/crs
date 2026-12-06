package crs

import "encoding/json"

var (
	_ json.Marshaler = Geographic{}
	_ json.Marshaler = Geocentric{}
	_ json.Marshaler = LongitudeRotation{}
	_ json.Marshaler = Identity{}
	_ json.Marshaler = GeographicOffset{}
	_ json.Marshaler = Geographic3dOffset{}
	_ json.Marshaler = VerticalGrid("")
	_ json.Marshaler = VelocityGrid{}
	_ json.Marshaler = CoordinateFrameFullMatrix{}
	_ json.Marshaler = MolodenskyBadekas{}
	_ json.Marshaler = PositionVector{}
	_ json.Marshaler = HorizontalGrid("")
	_ json.Marshaler = Inverse{}
	_ json.Marshaler = VerticalOffset{}
	_ json.Marshaler = VerticalOffsetAndSlope{}
	_ json.Marshaler = TimeSpecificPositionVector{}
	_ json.Marshaler = TimeDependentPositionVector{}
	_ json.Marshaler = Bonne{}
	_ json.Marshaler = LambertAzimuthalEqualAreaSpherical{}
	_ json.Marshaler = LambertAzimuthalEqualArea{}
	_ json.Marshaler = HotineObliqueMercatorA{}
	_ json.Marshaler = HotineObliqueMercatorB{}
	_ json.Marshaler = LambertConformalConic{}
	_ json.Marshaler = ColombiaUrban{}
	_ json.Marshaler = LambertCylindricalEqualArea{}
	_ json.Marshaler = LambertCylindricalEqualAreaSpherical{}
	_ json.Marshaler = MercatorA{}
	_ json.Marshaler = MercatorB{}
	_ json.Marshaler = HyperbolicCassiniSoldner{}
	_ json.Marshaler = LambertConformalConic2SP{}
	_ json.Marshaler = Krovak{}
	_ json.Marshaler = TransverseMercator{}
	_ json.Marshaler = KrovakModified{}
	_ json.Marshaler = ObliqueStereographic{}
	_ json.Marshaler = AzimuthalEquidistant{}
	_ json.Marshaler = TunisiaMiningGrid{}
	_ json.Marshaler = LabordeObliqueMercator{}
	_ json.Marshaler = LocalOrthographic{}
	_ json.Marshaler = LambertConformalConic1SPVariantB{}
	_ json.Marshaler = AlbersEqualArea{}
	_ json.Marshaler = CassiniSoldner{}
	_ json.Marshaler = SwissObliqueMercator{}
	_ json.Marshaler = WebMercator{}
	_ json.Marshaler = ModifiedAzimuthalEquidistant{}
	_ json.Marshaler = GuamProjection{}
	_ json.Marshaler = NewZealandMapGrid{}
	_ json.Marshaler = LambertConformalConic2SPMichigan{}
	_ json.Marshaler = LambertConicNearConformal{}
	_ json.Marshaler = EquidistantCylindrical{}
	_ json.Marshaler = EqualEarth{}
	_ json.Marshaler = PolarStereographicA{}
	_ json.Marshaler = PolarStereographicB{}
	_ json.Marshaler = PolarStereographicC{}
	_ json.Marshaler = LambertConformalConic2SPBelgium{}
	_ json.Marshaler = AmericanPolyconic{}
	_ json.Marshaler = Transformation{}
)
