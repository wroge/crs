# crs

[![Coverage](https://wroge.github.io/crs/badges/coverage.svg)](https://wroge.github.io/crs/)
[![go.dev reference](https://img.shields.io/badge/go.dev-reference-007d9c?logo=go&logoColor=white)](https://pkg.go.dev/github.com/wroge/crs@v0.0.6)

Go library for coordinate reference systems, map projections, and datum transformations.

```sh
go get github.com/wroge/crs@v0.0.6
```

```go
transform, err := crs.Transform(4326, 32632)
if err != nil {
	log.Fatal(err)
}

east, north, h, err := transform(10.0, 50.0, 0)
```

Coordinates are `lon, lat, h`, `east, north, h`, or `x, y, z`. EPSG axis order is ignored, so south- and west-orientated systems also return east and north. The third value is the ellipsoidal height on the target ellipsoid.

Some datum shifts need grid files:

```go
crs.SetGridCDN("https://cdn.proj.org/")
```

```sh
go install github.com/wroge/crs/cmd/crs@v0.0.6
echo '10 50 0' | crs transform 4326 32632
```

[MIT](LICENSE)
