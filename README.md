# crs

[![Coverage](https://wroge.github.io/crs/badges/coverage.svg)](https://wroge.github.io/crs/)
[![go.dev reference](https://img.shields.io/badge/go.dev-reference-007d9c?logo=go&logoColor=white)](https://pkg.go.dev/github.com/wroge/crs@v0.0.6)

```sh
go get github.com/wroge/crs@v0.0.6
```

Go library for coordinate reference systems, map projections, and datum
transformations. Supports the majority of EPSG codes (thousands of embedded
definitions).

```go
transform, err := crs.Transform(4326, 32632)
if err != nil {
	log.Fatal(err)
}

east, north, h, err := transform(10.0, 50.0, 0)
```

Conventions: geographic `lon, lat, h`, projected `east, north, h`, geocentric `x, y, z`. The EPSG axis order and orientation are ignored: south, west and south-west orientated systems (e.g. South African Lo, Krovak, Faroe Lambert) also return `east, north`.

The height is always carried, also between 2D CRS. A datum shift returns the ellipsoidal height on the target ellipsoid, so WGS 84 to NTF (EPSG:4326 to EPSG:4275) at `2 47 0` returns about −43 m. PROJ leaves that third value as it was given, so the 0 stays 0. Ignore the third value if you only need the position.

## EPSG codes

A datum, an ellipsoid, and a transformation each carry the EPSG code of that record. The name is the label, for example `DHDN to WGS 84 (3)`. The code is the registry entry, for example `15869`. A record without a code omits it. A ballpark hop has none.

In a datum file the header code is the datum. It is written after the ellipsoid name:

```text
spheroid=bessel1841 epsg=6314
```

`6314` is DHDN. It is not the Bessel ellipsoid. The ellipsoid code lives in the spheroid file:

```text
a=6377397.155 fi=299.1528128 epsg=7004
```

A transformation line carries the operation code, after the area and before the name:

```text
accuracy=2.0 bbox=9.92,50.2,15.04,54.74 epsg=15869 name="DHDN to WGS 84 (3)" operation=position_vector tx=612.4 ty=77.0 tz=440.2 rx=-0.05399999999999999 ry=0.05700000000000001 rz=-2.797 ds=2.55
```

`crs info -pretty` prints the datum code on its own line. `-pretty -expand` also prints the ellipsoid code under the spheroid. The one-line `-expand` form keeps a single `epsg` on the header, the datum code, and gives the ellipsoid by `a` and `fi`. A second `epsg` on that line would be the same token.

The printed operation name follows the library. A coordinate-frame operation is stored and printed as `position_vector`, with the rotation signs flipped. The EPSG code still names the published operation.

`Load` and `crs transform` accept a coordinate reference system as `4326` or `EPSG:4326`. `DescribeEPSG` reports every record for that code: the system, the ellipsoid, the datum, and the operations. `crs info` prints the same set. `7022` is International 1924, `6326` is the WGS 84 datum, and `15869` is DHDN to WGS 84 (3). A CRS code still prints the system as text. When the same number is also an ellipsoid, datum, or operation, info prints that record as well.

`crs info <code> -json` is one object with `crs`, `spheroid`, `datum`, and `operations`. Empty fields are omitted. `crs info datum` and `crs info spheroid` with `-json` stay the record itself. `-bbox` filters a datum code the same way as `crs info datum`, and keeps an operation whose area meets the box. A spheroid or a coordinate reference system alone has no such area.

## Accuracy and ballpark transformations

`TransformWithAccuracy` (or `CRS.TransformToWithAccuracy`, or `Datum.TransformToWithAccuracy`) also reports, for each point, the summed published accuracy of the datum operations it applied. Operations without a published accuracy count as 999 m. Some datums, such as Xian 1980 or New Beijing, have no published transformation and are treated as identical to their neighbour. Such a result is marked `Ballpark` and can be off by hundreds of metres. `AccuracyFunc.Strict` turns those points into `ErrBallpark` errors. On the command line, `crs transform -accuracy` appends the accuracy column and `-strict` fails ballpark points.

## Geodetic grids

Some datum (nad83, osgb36, ...) transforms need grid files. Provide them via CDN and/or local sources:

```go
crs.SetGridCDN("https://cdn.proj.org/")             // download on demand
crs.SetGridCDN("https://cdn.proj.org/", "./.cache") // optional disk cache

crs.RegisterGridDir("/path/to/grids") // search a directory
crs.RegisterGridFS("", embedFS)       // or an fs.FS (e.g. embed.FS)
```

Lookup order: registered directories, then filesystems, then CDN.

## Time-dependent transforms

This also enables the use of time_specific_* transformations.

```go
transform, err := crs.TransformAt(9989, 9069, 2010.0) // coordinate epoch (decimal year)

// etrs89: accuracy=0.105 bbox=3.34,54.36,8.88,55.92 operation=time_specific_position_vector tx=0.054 ty=0.051 tz=-0.085 rx=0.0021 ry=0.012600000000000002 rz=-0.0204 ds=0.0025 epoch=2014.81 inverse
transform, err := crs.TransformAt(4326, 4258, 2014.81) // regional time_specific transformation
```

## CLI

```sh
go install github.com/wroge/crs/cmd/crs@v0.0.6
```

`crs transform` converts each point from the source coordinate reference system to the target and writes that point. It reads one point per line from stdin. `crs info` prints a system, a datum, a spheroid, or an operation.

```sh
echo '10 50 0' | crs transform 4326 32632
571666.4475034452 5539109.8152989205 0

crs info 31300 -expand -pretty
crs info 31300 -json
crs info datum bd72 -bbox 4,50,5,51
crs info spheroid international1924
crs info 7022
crs info 15869
```

`crs transform` takes a CRS code or a definition string. `crs info` also takes an ellipsoid, datum, or operation code. `7022` prints `spheroid=international1924` with `a`, `fi`, and `epsg`. `6326` prints `datum=wgs84`. `15869` prints that DHDN operation, including its name. `datum` and `spheroid` take the embedded name. Longitude comes first. Two numbers are enough. The height is then 0.

`-expand` replaces the spheroid name with `a` and `fi`. On a CRS line it also replaces the datum name with that datum's values, and the remaining `epsg` is the datum code. A datum or operation line keeps `datum=` and the operation name. `-pretty` keeps the names and indents the values, with the datum code, the ellipsoid code, and each operation code on their own lines. `-json` on a code prints one object with `crs`, `spheroid`, `datum`, and `operations`, leaving empty fields out. On `datum` or `spheroid` by name it prints that record. `-pretty` indents that JSON. `-bbox` keeps transformations that meet the box, including when the argument is a datum code or an operation code.

```text
crs transform [-epoch 2014.81] [-grid-dir dir] [-grid-cdn url] [-cache dir] [-d 8] [-accuracy] [-strict] <from> <to>
```

`-epoch` is the coordinate epoch in decimal years. `-grid-dir` may be repeated. `-cache` alone uses `https://cdn.proj.org/`. `-d` rounds the output to 0 to 17 decimal places, the most a float64 can hold. `-accuracy` appends the datum accuracy in metres, or `ballpark`. `-strict` fails those points. Without the grid flags the command opens no connection. Flags may come before or after the two systems.

Exit status 2 means the system did not load. Exit status 1 means a point failed. That line is `* * *`. Later points still run.

## Differences from PROJ

**Axes.** Geographic coordinates are longitude, latitude. Projected coordinates are east, north, including systems whose EPSG axes point south or west, such as Krovak, South African Lo and Faroe Lambert. `cs2cs` follows the axis order of the CRS, so EPSG:4326 is latitude first and those projections come out west and south.

**Height.** The third value is the ellipsoidal height on the target ellipsoid, and the gravity-related height when a vertical operation applies. A 2D CRS is treated the same way. PROJ leaves the third value of a 2D CRS as it was given: an input of 0 stays 0, and an input of 100 m stays 100 m. WGS 84 to NTF at `2 47 0` is about −43 m here and 0 in PROJ. Ignore the third value if the horizontal position is enough.

A geoid is applied on the ellipsoid it was published for. Without that, the height can be tens of metres off. A missing grid is an error. PROJ can leave the height unchanged and mark that step as a ballpark transformation.

**Formulas.** The Helmert inverse is the exact inverse of the linearised rotation. Negating the parameters, as PROJ does, leaves about a millimetre. Lambert Conformal Conic 2SP Belgium includes the 29.2985 arc-second term of EPSG:9803. PROJ 9.8 omits it, about 745 m on the worked example in Guidance Note 7-2. Bonne, Lambert Conic Near-Conformal, Polar Stereographic variant C and the Tunisia Mining Grid are implemented. PROJ 9.8 reports the south-orientated Bonne and those three methods as unsupported. South-orientated Bonne is the same Bonne method and returns east, north.

**Ballpark.** A datum without a published transformation is still transformed, and the result is marked. `Strict` and `crs transform -strict` turn that point into an error. PROJ applies the same stand-in.

**Coverage.** PROJ still has the larger catalogue and ships the grid files. Some realisations differ: PROJ reaches ETRS89 through ETRF2000, this library through ETRF2014.

## Development

This library succeeds [github.com/wroge/wgs84](https://github.com/wroge/wgs84).

Much of the conversion and transformation math comes from *EPSG Guidance Note 7, part 2* (Coordinate Conversions and Transformations including Formulas, revised September 2019) implemented by hand.

## License

Licensed under the [MIT License](LICENSE).
