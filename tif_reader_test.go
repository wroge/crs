package crs

import (
	"bytes"
	"encoding/binary"
	"math"
	"sort"
	"testing"
)

// testTIFF builds a single-strip, uncompressed little-endian GeoTIFF grid.
type testTIFF struct {
	width, height int
	bands         [][]float64 // row-major, row 0 north
	planar        int         // 1 contig, 2 separate
	predictor     int
	bps, format   int
	lonUL, latUL  float64 // tie point model coordinates of raster (0, 0)
	dLon, dLat    float64
	pixelIsArea   bool
	meta          string
	nodata        string
}

type testTag struct {
	tag, typ uint16
	count    uint32
	payload  []byte
}

func (tt testTIFF) ifd(next uint32, base uint32) ([]byte, []byte) {
	le := binary.LittleEndian
	size := tt.bps / 8
	samples := len(tt.bands)

	encode := func(v float64) []byte {
		b := make([]byte, size)
		switch {
		case tt.format == 3 && size == 4:
			le.PutUint32(b, math.Float32bits(float32(v)))
		case tt.format == 3 && size == 8:
			le.PutUint64(b, math.Float64bits(v))
		case size == 2:
			le.PutUint16(b, uint16(int16(v)))
		default:
			le.PutUint32(b, uint32(int32(v)))
		}
		return b
	}

	encodeRow := func(vals []float64, spc int) []byte {
		row := make([]byte, 0, len(vals)*size)
		for _, v := range vals {
			row = append(row, encode(v)...)
		}

		switch tt.predictor {
		case 2:
			n := len(vals)
			for i := n - 1; i >= spc; i-- {
				cur, prev := row[i*size:], row[(i-spc)*size:]
				if size == 2 {
					le.PutUint16(cur, le.Uint16(cur)-le.Uint16(prev))
				} else {
					le.PutUint32(cur, le.Uint32(cur)-le.Uint32(prev))
				}
			}
		case 3:
			wc := len(vals)
			planes := make([]byte, len(row))
			for i := range wc {
				for k := range size {
					planes[k*wc+i] = row[i*size+size-1-k]
				}
			}
			for i := len(planes) - 1; i >= spc; i-- {
				planes[i] -= planes[i-spc]
			}
			row = planes
		}

		return row
	}

	var strips [][]byte
	if tt.planar == 2 {
		for _, band := range tt.bands {
			var strip []byte
			for r := range tt.height {
				strip = append(strip, encodeRow(band[r*tt.width:(r+1)*tt.width], 1)...)
			}
			strips = append(strips, strip)
		}
	} else {
		var strip []byte
		for r := range tt.height {
			vals := make([]float64, 0, tt.width*samples)
			for c := range tt.width {
				for _, band := range tt.bands {
					vals = append(vals, band[r*tt.width+c])
				}
			}
			strip = append(strip, encodeRow(vals, samples)...)
		}
		strips = append(strips, strip)
	}

	short := func(vs ...int) []byte {
		b := make([]byte, 2*len(vs))
		for i, v := range vs {
			le.PutUint16(b[2*i:], uint16(v))
		}
		return b
	}
	long := func(vs ...uint32) []byte {
		b := make([]byte, 4*len(vs))
		for i, v := range vs {
			le.PutUint32(b[4*i:], v)
		}
		return b
	}
	doubles := func(vs ...float64) []byte {
		b := make([]byte, 8*len(vs))
		for i, v := range vs {
			le.PutUint64(b[8*i:], math.Float64bits(v))
		}
		return b
	}

	repeat := func(v int) []int {
		out := make([]int, samples)
		for i := range out {
			out[i] = v
		}
		return out
	}

	rasterType := 2
	if tt.pixelIsArea {
		rasterType = 1
	}

	tags := []testTag{
		{256, 3, 1, short(tt.width)},
		{257, 3, 1, short(tt.height)},
		{258, 3, uint32(samples), short(repeat(tt.bps)...)},
		{259, 3, 1, short(1)},
		{277, 3, 1, short(samples)},
		{278, 3, 1, short(tt.height)},
		{284, 3, 1, short(max(tt.planar, 1))},
		{317, 3, 1, short(max(tt.predictor, 1))},
		{339, 3, uint32(samples), short(repeat(tt.format)...)},
		{33550, 12, 3, doubles(tt.dLon, tt.dLat, 0)},
		{33922, 12, 6, doubles(0, 0, 0, tt.lonUL, tt.latUL, 0)},
		{34735, 3, 8, short(1, 1, 0, 1, 1025, 0, 1, rasterType)},
	}
	if tt.meta != "" {
		tags = append(tags, testTag{42112, 2, uint32(len(tt.meta) + 1), append([]byte(tt.meta), 0)})
	}
	if tt.nodata != "" {
		tags = append(tags, testTag{42113, 2, uint32(len(tt.nodata) + 1), append([]byte(tt.nodata), 0)})
	}

	// Layout from base: IFD, then out-of-line payloads, then strips.
	ifdSize := 2 + 12*(len(tags)+2) + 4
	extra := uint32(int(base) + ifdSize)

	var payloads []byte
	place := func(t testTag) testTag {
		if len(t.payload) <= 4 {
			return t
		}
		off := extra + uint32(len(payloads))
		payloads = append(payloads, t.payload...)
		if len(payloads)%2 == 1 {
			payloads = append(payloads, 0)
		}
		return testTag{t.tag, t.typ, t.count, long(off)}
	}

	for i := range tags {
		tags[i] = place(tags[i])
	}

	// Strip tables with more than one entry go out of line, before the strips.
	tableSize := 0
	if len(strips) > 1 {
		tableSize = 4 * len(strips)
	}

	tableOff := extra + uint32(len(payloads))
	stripBase := tableOff + uint32(2*tableSize)

	var offsets, counts []uint32
	var stripData []byte
	for _, s := range strips {
		offsets = append(offsets, stripBase+uint32(len(stripData)))
		counts = append(counts, uint32(len(s)))
		stripData = append(stripData, s...)
	}

	if tableSize == 0 {
		tags = append(tags, testTag{273, 4, 1, long(offsets[0])}, testTag{279, 4, 1, long(counts[0])})
	} else {
		payloads = append(payloads, long(offsets...)...)
		payloads = append(payloads, long(counts...)...)
		tags = append(tags,
			testTag{273, 4, uint32(len(strips)), long(tableOff)},
			testTag{279, 4, uint32(len(strips)), long(tableOff + uint32(tableSize))})
	}

	sort.Slice(tags, func(i, j int) bool { return tags[i].tag < tags[j].tag })

	var ifd bytes.Buffer
	_ = binary.Write(&ifd, le, uint16(len(tags)))
	for _, t := range tags {
		_ = binary.Write(&ifd, le, t.tag)
		_ = binary.Write(&ifd, le, t.typ)
		_ = binary.Write(&ifd, le, t.count)
		var v [4]byte
		copy(v[:], t.payload)
		ifd.Write(v[:])
	}
	_ = binary.Write(&ifd, le, next)
	for ifd.Len() < ifdSize {
		ifd.WriteByte(0)
	}

	return ifd.Bytes(), append(payloads, stripData...)
}

func buildTIFF(images ...testTIFF) []byte {
	out := []byte{'I', 'I', 42, 0, 8, 0, 0, 0}

	for i, img := range images {
		base := uint32(len(out))
		ifd, rest := img.ifd(0, base)
		if i+1 < len(images) {
			ifd, rest = img.ifd(base+uint32(len(ifd)+len(rest)), base)
		}
		out = append(out, ifd...)
		out = append(out, rest...)
	}

	return out
}

const horizontalMeta = `<GDALMetadata>
<Item name="TYPE">HORIZONTAL_OFFSET</Item>
<Item name="DESCRIPTION" sample="0" role="description">latitude_offset</Item>
<Item name="UNITTYPE" sample="0" role="unittype">arc-second</Item>
<Item name="DESCRIPTION" sample="1" role="description">longitude_offset</Item>
<Item name="UNITTYPE" sample="1" role="unittype">arc-second</Item>
<Item name="positive_value" sample="1">east</Item>
</GDALMetadata>`

func constBand(n int, f func(i int) float64) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = f(i)
	}
	return out
}

func TestHorizontalTIFFLayouts(t *testing.T) {
	const w, h = 5, 4
	lat := constBand(w*h, func(i int) float64 { return 1 + 0.01*float64(i) })
	lon := constBand(w*h, func(i int) float64 { return -2 - 0.02*float64(i) })

	for _, c := range []struct {
		name              string
		planar, predictor int
	}{
		{"separate, predictor 3", 2, 3},
		{"contig, predictor 3", 1, 3},
		{"contig, predictor 2", 1, 2},
		{"contig, no predictor", 1, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			data := buildTIFF(testTIFF{
				width: w, height: h, bands: [][]float64{lat, lon},
				planar: c.planar, predictor: c.predictor, bps: 32, format: 3,
				lonUL: 10, latUL: 50, dLon: 0.5, dLat: 0.25, meta: horizontalMeta,
			})

			g, err := parseTaggedImageFileFormat(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}

			// Node (col 2, row 1) is at lon 11, lat 49.75.
			dlon, dlat, err := g.Shift(11, 49.75)
			if err != nil {
				t.Fatal(err)
			}

			i := 1*w + 2
			if math.Abs(dlat*3600-lat[i]) > 1e-5 || math.Abs(dlon*3600-lon[i]) > 1e-5 {
				t.Fatalf("shift %v %v arc-seconds, want %v %v", dlon*3600, dlat*3600, lon[i], lat[i])
			}
		})
	}
}

const verticalMeta = `<GDALMetadata>
<Item name="TYPE">VERTICAL_OFFSET_GEOGRAPHIC_TO_VERTICAL</Item>
<Item name="OFFSET" sample="0" role="offset">10</Item>
<Item name="SCALE" sample="0" role="scale">0.001</Item>
<Item name="UNITTYPE" sample="0" role="unittype">metre</Item>
<Item name="DESCRIPTION" sample="0" role="description">geoid_undulation</Item>
</GDALMetadata>`

func TestVerticalTIFFInt32ScaleOffsetNoData(t *testing.T) {
	raw := []float64{
		1000, 2000, 3000,
		4000, -32768, 6000,
	}
	data := buildTIFF(testTIFF{
		width: 3, height: 2, bands: [][]float64{raw},
		planar: 2, predictor: 2, bps: 32, format: 2,
		lonUL: 0, latUL: 1, dLon: 1, dLat: 1, meta: verticalMeta, nodata: "-32768",
	})

	g, err := parseVerticalGridTIFF(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}

	n, err := g.Undulation(0.5, 1)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(n-11.5) > 1e-6 {
		t.Fatalf("undulation %v, want 11.5", n)
	}

	// The NoData node drops out and the other weights are renormalised.
	n, err = g.Undulation(0.5, 0.5)
	if err != nil {
		t.Fatal(err)
	}
	want := (11*0.25 + 12*0.25 + 14*0.25) / 0.75
	if math.Abs(n-want) > 1e-6 {
		t.Fatalf("undulation %v, want %v", n, want)
	}

	if _, err := g.Undulation(1, 0); err == nil {
		t.Fatal("a NoData node must not interpolate on its own")
	}
}

func TestVerticalTIFFLongitudeWrapAndPixelIsArea(t *testing.T) {
	vals := constBand(4*2, func(i int) float64 { return float64(i) })
	meta := `<GDALMetadata><Item name="TYPE">VERTICAL_OFFSET_GEOGRAPHIC_TO_VERTICAL</Item></GDALMetadata>`

	g, err := parseVerticalGridTIFF(bytes.NewReader(buildTIFF(testTIFF{
		width: 4, height: 2, bands: [][]float64{vals},
		planar: 2, predictor: 3, bps: 32, format: 3,
		lonUL: 290, latUL: 19, dLon: 1, dLat: 1, meta: meta,
	})))
	if err != nil {
		t.Fatal(err)
	}

	// Node (col 1, row 0) is at 291°E = -69°.
	n, err := g.Undulation(-69, 19)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("undulation %v, want 1", n)
	}

	g, err = parseVerticalGridTIFF(bytes.NewReader(buildTIFF(testTIFF{
		width: 4, height: 2, bands: [][]float64{vals},
		planar: 2, predictor: 3, bps: 32, format: 3,
		lonUL: 290, latUL: 19, dLon: 1, dLat: 1, meta: meta, pixelIsArea: true,
	})))
	if err != nil {
		t.Fatal(err)
	}

	// With PixelIsArea the tie point is the corner, so node (1, 0) is half a
	// cell further east and south.
	n, err = g.Undulation(-68.5, 18.5)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("PixelIsArea undulation %v, want 1", n)
	}
}

func TestVerticalTIFFGlobalSeam(t *testing.T) {
	// Four columns of 90° span the full circle; 315° lies between the last
	// column (270°) and the first (0°).
	vals := []float64{0, 1, 2, 3, 0, 1, 2, 3}
	meta := `<GDALMetadata><Item name="TYPE">VERTICAL_OFFSET_GEOGRAPHIC_TO_VERTICAL</Item></GDALMetadata>`

	g, err := parseVerticalGridTIFF(bytes.NewReader(buildTIFF(testTIFF{
		width: 4, height: 2, bands: [][]float64{vals},
		planar: 2, predictor: 1, bps: 32, format: 3,
		lonUL: 0, latUL: 10, dLon: 90, dLat: 10, meta: meta,
	})))
	if err != nil {
		t.Fatal(err)
	}

	n, err := g.Undulation(-45, 5)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(n-1.5) > 1e-9 {
		t.Fatalf("undulation %v, want 1.5", n)
	}
}

func TestVerticalTIFFSubgrid(t *testing.T) {
	meta := `<GDALMetadata><Item name="TYPE">VERTICAL_OFFSET_GEOGRAPHIC_TO_VERTICAL</Item></GDALMetadata>`
	coarse := testTIFF{
		width: 3, height: 3, bands: [][]float64{constBand(9, func(int) float64 { return 1 })},
		planar: 2, predictor: 3, bps: 32, format: 3,
		lonUL: 0, latUL: 2, dLon: 1, dLat: 1, meta: meta,
	}
	fine := testTIFF{
		width: 3, height: 3, bands: [][]float64{constBand(9, func(int) float64 { return 2 })},
		planar: 2, predictor: 3, bps: 32, format: 3,
		lonUL: 0.5, latUL: 1.5, dLon: 0.25, dLat: 0.25, meta: meta,
	}

	g, err := parseVerticalGridTIFF(bytes.NewReader(buildTIFF(coarse, fine)))
	if err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct {
		lon, lat, want float64
	}{
		{0.75, 1.25, 2},
		{1.75, 0.25, 1},
	} {
		n, err := g.Undulation(c.lon, c.lat)
		if err != nil {
			t.Fatal(err)
		}
		if n != c.want {
			t.Fatalf("undulation at %v %v = %v, want %v", c.lon, c.lat, n, c.want)
		}
	}
}
