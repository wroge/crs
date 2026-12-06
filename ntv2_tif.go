package crs

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
)

func parseTaggedImageFileFormat(r io.Reader) (*horizontalGridData, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}

	p := &tifParser{data: data}
	if err := p.readHeader(); err != nil {
		return nil, err
	}

	var subgrids []subGrid

	for ifdOff := p.firstIFD; ifdOff != 0; {
		sg, next, err := p.readIFD(ifdOff)
		if err != nil {
			return nil, err
		}

		if err := sg.validate(); err != nil {
			return nil, err
		}

		subgrids = append(subgrids, sg)
		ifdOff = next
	}

	if len(subgrids) == 0 {
		return nil, fmt.Errorf("tiff: no image directories")
	}

	return &horizontalGridData{subGrids: subgrids}, nil
}

type tifParser struct {
	data     []byte
	order    binary.ByteOrder
	firstIFD uint32
}

func (p *tifParser) readHeader() error {
	if len(p.data) < 8 {
		return fmt.Errorf("tiff: file too short")
	}

	switch string(p.data[:2]) {
	case "II":
		p.order = binary.LittleEndian
	case "MM":
		p.order = binary.BigEndian
	default:
		return fmt.Errorf("tiff: invalid byte order")
	}

	if p.u16(2) != 42 {
		return fmt.Errorf("tiff: invalid magic")
	}

	p.firstIFD = p.u32(4)

	return nil
}

// readTags parses the image file directory at off and returns the offset of
// the next one.
func (p *tifParser) readTags(off uint32) (map[uint16]ifdEntry, uint32, error) {
	if int(off)+2 > len(p.data) {
		return nil, 0, fmt.Errorf("tiff: IFD out of range")
	}

	n := int(p.u16(int(off)))
	base := int(off) + 2
	need := base + n*12 + 4
	if need > len(p.data) {
		return nil, 0, fmt.Errorf("tiff: IFD truncated")
	}

	tags := map[uint16]ifdEntry{}

	for i := range n {
		eo := base + i*12
		e := ifdEntry{
			tag:   p.u16(eo),
			typ:   p.u16(eo + 2),
			count: p.u32(eo + 4),
			val:   p.u32(eo + 8),
		}
		tags[e.tag] = e
	}

	return tags, p.u32(base + n*12), nil
}

func (p *tifParser) readIFD(off uint32) (subGrid, uint32, error) {
	tags, next, err := p.readTags(off)
	if err != nil {
		return subGrid{}, 0, err
	}

	meta := parseGDALMetadata(p.tagString(tags, 42112))
	if typ := meta.get("TYPE"); typ != "" && typ != "HORIZONTAL_OFFSET" {
		return subGrid{}, next, fmt.Errorf("tiff: unsupported TYPE %q", typ)
	}

	ras, err := p.readRaster(tags, meta)
	if err != nil {
		return subGrid{}, next, err
	}

	if len(ras.bands) < 2 {
		return subGrid{}, next, fmt.Errorf("tiff: need at least 2 samples, got %d", len(ras.bands))
	}

	latIdx := meta.band("latitude_offset", 0)
	lonIdx := meta.band("longitude_offset", 1)
	if latIdx >= len(ras.bands) || lonIdx >= len(ras.bands) {
		return subGrid{}, next, fmt.Errorf("tiff: offset bands %d and %d of %d", latIdx, lonIdx, len(ras.bands))
	}

	latUnit, err := arcSecondsPer(meta.sample(latIdx, "UNITTYPE"))
	if err != nil {
		return subGrid{}, next, err
	}

	lonUnit, err := arcSecondsPer(meta.sample(lonIdx, "UNITTYPE"))
	if err != nil {
		return subGrid{}, next, err
	}

	// PROJ grids store longitude offsets positive east unless stated otherwise.
	// NTv2 storage in subGrid is positive west.
	lonSign := -1.0

	posLon := meta.sample(lonIdx, "positive_value")
	if posLon == "" {
		posLon = meta.get("positive_value")
	}

	switch posLon {
	case "", "east":
	case "west":
		lonSign = 1
	default:
		return subGrid{}, next, fmt.Errorf("tiff: unknown positive_value %q", posLon)
	}

	width, height := ras.width, ras.height
	lonWest := ras.lonUL
	lonEast := ras.lonUL + float64(width-1)*ras.dLon
	latNorth := ras.latUL
	latSouth := ras.latUL - float64(height-1)*ras.dLat

	sg := subGrid{
		Name:    meta.get("grid_name"),
		Parent:  meta.get("parent_grid_name"),
		Columns: width,
		Rows:    height,
		SLat:    latSouth * 3600,
		NLat:    latNorth * 3600,
		ELong:   (-lonEast) * 3600, // eastern edge (min lam = -lon×3600)
		WLong:   (-lonWest) * 3600, // western edge (max lam)
		LatInc:  ras.dLat * 3600,
		LongInc: ras.dLon * 3600,
		Values:  make([][2]float32, width*height),
	}

	latBand := ras.bands[latIdx]
	lonBand := ras.bands[lonIdx]

	for row := range height {
		tiffRow := height - 1 - row
		for col := range width {
			iTiff := tiffRow*width + col
			iNtv2 := row*width + (width - 1 - col)

			sg.Values[iNtv2] = [2]float32{
				float32(float64(latBand[iTiff]) * latUnit),
				float32(float64(lonBand[iTiff]) * lonUnit * lonSign),
			}
		}
	}

	return sg, next, nil
}

// arcSecondsPer returns the number of arc-seconds in one unit of a GDAL
// UNITTYPE for angular offsets. An empty unit is read as arc-seconds.
func arcSecondsPer(unit string) (float64, error) {
	switch unit {
	case "", "arc-second":
		return 1, nil
	case "degree":
		return 3600, nil
	case "radian":
		return 180 / math.Pi * 3600, nil
	default:
		return 0, fmt.Errorf("tiff: unsupported offset unit %q", unit)
	}
}

type ifdEntry struct {
	tag, typ uint16
	count    uint32
	val      uint32
}

func (p *tifParser) u16(off int) uint16 {
	return p.order.Uint16(p.data[off:])
}

func (p *tifParser) u32(off int) uint32 {
	return p.order.Uint32(p.data[off:])
}

func (p *tifParser) ifdValueSize(typ uint16) int {
	switch typ {
	case 3, 8: // SHORT, SBYTE
		return 2
	case 4, 9, 11: // LONG, SLONG, FLOAT
		return 4
	default:
		return 0
	}
}

func (p *tifParser) ifdInline(e ifdEntry) bool {
	sz := p.ifdValueSize(e.typ)
	return sz > 0 && int(e.count)*sz <= 4
}

func (p *tifParser) ifdInlineU16(e ifdEntry, i int) uint16 {
	var b [4]byte
	p.order.PutUint32(b[:], e.val)

	return p.order.Uint16(b[i*2 : i*2+2])
}

func (p *tifParser) tagLong(tags map[uint16]ifdEntry, tag uint16) uint32 {
	e, ok := tags[tag]
	if !ok {
		return 0
	}
	switch e.typ {
	case 3: // SHORT
		if e.count == 1 {
			return uint32(uint16(e.val))
		}
		if p.ifdInline(e) {
			return uint32(p.ifdInlineU16(e, 0))
		}
		return uint32(p.u16(int(e.val)))
	case 4: // LONG
		if e.count == 1 {
			return e.val
		}
		if p.ifdInline(e) {
			return e.val
		}
		return p.u32(int(e.val))
	default:
		return 0
	}
}

func (p *tifParser) tagString(tags map[uint16]ifdEntry, tag uint16) string {
	e, ok := tags[tag]
	if !ok || e.typ != 2 {
		return ""
	}

	if e.count <= 4 {
		var b [4]byte
		p.order.PutUint32(b[:], e.val)

		return strings.TrimRight(string(b[:e.count]), "\x00")
	}

	off := int(e.val)
	end := off + int(e.count)

	if off < 0 || end > len(p.data) {
		return ""
	}

	return strings.TrimRight(string(p.data[off:end]), "\x00")
}

func (p *tifParser) tagDoubles(tags map[uint16]ifdEntry, tag uint16, want int) []float64 {
	e, ok := tags[tag]
	if !ok {
		return nil
	}
	off := int(e.val)

	out := make([]float64, 0, want)
	switch e.typ {
	case 5: // RATIONAL
		for i := 0; i < int(e.count) && i < want; i++ {
			o := off + i*8
			num := float64(p.order.Uint32(p.data[o:]))
			den := float64(p.order.Uint32(p.data[o+4:]))
			if den == 0 {
				return nil
			}
			out = append(out, num/den)
		}
	case 12: // DOUBLE
		for i := 0; i < int(e.count) && i < want; i++ {
			o := off + i*8
			out = append(out, math.Float64frombits(p.order.Uint64(p.data[o:])))
		}
	default:
		return nil
	}

	return out
}

func (p *tifParser) tagLongArray(tags map[uint16]ifdEntry, tag uint16) []uint32 {
	e, ok := tags[tag]
	if !ok {
		return nil
	}

	if e.count == 1 {
		switch e.typ {
		case 3:
			return []uint32{uint32(uint16(e.val))}
		case 4:
			return []uint32{e.val}
		}
	}

	if p.ifdInline(e) {
		out := make([]uint32, e.count)
		for i := range e.count {
			switch e.typ {
			case 3:
				out[i] = uint32(p.ifdInlineU16(e, int(i)))
			case 4:
				out[i] = e.val
			default:
				return nil
			}
		}

		return out
	}

	off := int(e.val)
	out := make([]uint32, e.count)
	for i := range e.count {
		switch e.typ {
		case 4:
			out[i] = p.u32(off + int(i)*4)
		case 3:
			out[i] = uint32(p.u16(off + int(i)*2))
		default:
			return nil
		}
	}
	return out
}

// tifRaster is one decoded image directory of a PROJ GeoTIFF grid. Bands are
// row-major with row 0 at the north edge. NoData samples are NaN and the GDAL
// scale and offset are applied.
type tifRaster struct {
	width, height int
	bands         [][]float32
	lonUL, latUL  float64 // centre of pixel (0,0)
	dLon, dLat    float64 // dLat is positive; rows run south
}

func (p *tifParser) readRaster(tags map[uint16]ifdEntry, meta gdalMetadata) (*tifRaster, error) {
	width := int(p.tagLong(tags, 256))
	height := int(p.tagLong(tags, 257))
	if width <= 0 || height <= 0 {
		return nil, fmt.Errorf("tiff: invalid dimensions %dx%d", width, height)
	}

	samples := max(int(p.tagLong(tags, 277)), 1)

	bands, err := p.readBands(tags, width, height, samples)
	if err != nil {
		return nil, err
	}

	if s := strings.TrimSpace(p.tagString(tags, 42113)); s != "" {
		nodata, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return nil, fmt.Errorf("tiff: invalid GDAL_NODATA %q", s)
		}

		if !math.IsNaN(nodata) {
			nd := float32(nodata)
			for _, b := range bands {
				for i, v := range b {
					if v == nd {
						b[i] = float32(math.NaN())
					}
				}
			}
		}
	}

	for s, b := range bands {
		scale, offset := 1.0, 0.0

		if v := meta.sample(s, "SCALE"); v != "" {
			if scale, err = strconv.ParseFloat(v, 64); err != nil {
				return nil, fmt.Errorf("tiff: invalid SCALE %q", v)
			}
		}

		if v := meta.sample(s, "OFFSET"); v != "" {
			if offset, err = strconv.ParseFloat(v, 64); err != nil {
				return nil, fmt.Errorf("tiff: invalid OFFSET %q", v)
			}
		}

		if scale == 1 && offset == 0 {
			continue
		}

		for i, v := range b {
			b[i] = float32(float64(v)*scale + offset)
		}
	}

	tie := p.tagDoubles(tags, 33922, 6)
	pixel := p.tagDoubles(tags, 33550, 3)
	if len(tie) < 6 || len(pixel) < 2 {
		return nil, fmt.Errorf("tiff: missing ModelTiepointTag/ModelPixelScaleTag")
	}

	dLon := pixel[0]
	dLat := math.Abs(pixel[1])
	if dLon <= 0 || dLat == 0 {
		return nil, fmt.Errorf("tiff: invalid pixel scale %v", pixel[:2])
	}

	// The tie point maps raster (I, J) to model (X, Y). PROJ grids are
	// PixelIsPoint, where integer raster positions are pixel centres. For
	// PixelIsArea they are pixel corners.
	i0, j0 := tie[0], tie[1]
	if p.pixelIsArea(tags) {
		i0 -= 0.5
		j0 -= 0.5
	}

	return &tifRaster{
		width:  width,
		height: height,
		bands:  bands,
		lonUL:  tie[3] - i0*dLon,
		latUL:  tie[4] + j0*dLat,
		dLon:   dLon,
		dLat:   dLat,
	}, nil
}

// pixelIsArea reports GTRasterTypeGeoKey = RasterPixelIsArea. Like PROJ, a
// missing key is read as PixelIsPoint.
func (p *tifParser) pixelIsArea(tags map[uint16]ifdEntry) bool {
	keys := p.tagLongArray(tags, 34735)
	if len(keys) < 4 {
		return false
	}

	for k := 4; k+3 < len(keys); k += 4 {
		if keys[k] == 1025 && keys[k+1] == 0 {
			return keys[k+3] == 1
		}
	}

	return false
}

// sampleCodec decodes one sample of a TIFF image.
type sampleCodec struct {
	size   int // bytes per sample
	format int // TIFF SampleFormat: 1 unsigned, 2 signed, 3 IEEE float
}

func (c sampleCodec) decode(order binary.ByteOrder, b []byte) float32 {
	switch c.size {
	case 2:
		v := order.Uint16(b)
		if c.format == 2 {
			return float32(int16(v))
		}
		return float32(v)
	case 4:
		v := order.Uint32(b)
		switch c.format {
		case 3:
			return math.Float32frombits(v)
		case 2:
			return float32(int32(v))
		default:
			return float32(v)
		}
	default:
		return float32(math.Float64frombits(order.Uint64(b)))
	}
}

func (p *tifParser) sampleCodec(tags map[uint16]ifdEntry) (sampleCodec, error) {
	bps := int(p.tagLong(tags, 258))
	if bps == 0 {
		bps = 32
	}

	format := int(p.tagLong(tags, 339)) // SampleFormat (338 is ExtraSamples)
	if format == 0 {
		format = 1
		if bps == 32 {
			format = 3
		}
	}

	switch {
	case (bps == 16 || bps == 32) && (format == 1 || format == 2),
		bps == 32 && format == 3,
		bps == 64 && format == 3:
		return sampleCodec{size: bps / 8, format: format}, nil
	default:
		return sampleCodec{}, fmt.Errorf("tiff: unsupported sample type (bps=%d fmt=%d)", bps, format)
	}
}

// tifChunk is one strip or tile. sample is -1 for pixel-interleaved data.
type tifChunk struct {
	offset, count uint32
	x0, y0        int // pixel origin
	w, h          int // stored row width and row count
	sample        int
}

func (p *tifParser) readBands(tags map[uint16]ifdEntry, width, height, samples int) ([][]float32, error) {
	planar := int(p.tagLong(tags, 284)) // 1=contig, 2=separate
	if planar == 0 {
		planar = 1
	}

	comp := int(p.tagLong(tags, 259))
	if comp == 0 {
		comp = 1
	}

	predictor := int(p.tagLong(tags, 317))
	if predictor == 0 {
		predictor = 1
	}

	codec, err := p.sampleCodec(tags)
	if err != nil {
		return nil, err
	}

	switch predictor {
	case 1, 3:
	case 2:
		if codec.size == 8 {
			return nil, fmt.Errorf("tiff: predictor 2 on 64-bit samples")
		}
	default:
		return nil, fmt.Errorf("tiff: unsupported predictor %d", predictor)
	}

	if predictor == 3 && codec.format != 3 {
		return nil, fmt.Errorf("tiff: floating-point predictor on integer samples")
	}

	var chunks []tifChunk
	if p.isTiled(tags) {
		chunks, err = p.tileChunks(tags, width, height, samples, planar)
	} else {
		chunks, err = p.stripChunks(tags, width, height, samples, planar)
	}

	if err != nil {
		return nil, err
	}

	n := width * height
	bands := make([][]float32, samples)
	for i := range bands {
		bands[i] = make([]float32, n)
	}

	for _, c := range chunks {
		if err := p.decodeChunk(c, comp, predictor, codec, width, height, samples, bands); err != nil {
			return nil, err
		}
	}

	return bands, nil
}

func (p *tifParser) stripChunks(tags map[uint16]ifdEntry, width, height, samples, planar int) ([]tifChunk, error) {
	offsets := p.tagLongArray(tags, 273)
	counts := p.tagLongArray(tags, 279)

	rowsPerStrip := int(p.tagLong(tags, 278))
	if rowsPerStrip <= 0 || rowsPerStrip > height {
		rowsPerStrip = height
	}

	perPlane := (height + rowsPerStrip - 1) / rowsPerStrip
	planes, sample := 1, -1
	if planar == 2 {
		planes, sample = samples, 0
	}

	if len(offsets) != perPlane*planes || len(counts) != len(offsets) {
		return nil, fmt.Errorf("tiff: %d strips, want %d", len(offsets), perPlane*planes)
	}

	chunks := make([]tifChunk, 0, len(offsets))
	for i := range offsets {
		y0 := (i % perPlane) * rowsPerStrip
		s := sample
		if planar == 2 {
			s = i / perPlane
		}
		chunks = append(chunks, tifChunk{
			offset: offsets[i], count: counts[i],
			y0: y0, w: width, h: min(rowsPerStrip, height-y0),
			sample: s,
		})
	}

	return chunks, nil
}

func (p *tifParser) tileChunks(tags map[uint16]ifdEntry, width, height, samples, planar int) ([]tifChunk, error) {
	offsets, counts, tileW, tileH := p.tileLayout(tags)
	if len(offsets) == 0 || len(offsets) != len(counts) || tileW <= 0 || tileH <= 0 {
		return nil, fmt.Errorf("tiff: invalid tile tables")
	}

	tilesX := (width + tileW - 1) / tileW
	tilesY := (height + tileH - 1) / tileH
	perPlane := tilesX * tilesY

	planes := 1
	if planar == 2 {
		planes = samples
	}

	if len(offsets) != perPlane*planes {
		return nil, fmt.Errorf("tiff: %d tiles, want %d", len(offsets), perPlane*planes)
	}

	chunks := make([]tifChunk, 0, len(offsets))
	for i := range offsets {
		ti := i % perPlane
		s := -1
		if planar == 2 {
			s = i / perPlane
		}
		chunks = append(chunks, tifChunk{
			offset: offsets[i], count: counts[i],
			x0: (ti % tilesX) * tileW, y0: (ti / tilesX) * tileH,
			w: tileW, h: tileH,
			sample: s,
		})
	}

	return chunks, nil
}

func (p *tifParser) decodeChunk(c tifChunk, comp, predictor int, codec sampleCodec, width, height, samples int, bands [][]float32) error {
	off, n := int(c.offset), int(c.count)
	if off < 0 || n < 0 || off+n > len(p.data) {
		return fmt.Errorf("tiff: chunk out of range")
	}

	dec, err := decompressTIFF(p.data[off:off+n], comp)
	if err != nil {
		return err
	}

	if comp == 1 {
		dec = bytes.Clone(dec)
	}

	spc := samples // samples per pixel in this chunk
	if c.sample >= 0 {
		spc = 1
	}

	rowBytes := c.w * spc * codec.size

	rows := c.h
	if len(dec) < rows*rowBytes {
		return fmt.Errorf("tiff: chunk size %d, want %d", len(dec), rows*rowBytes)
	}

	order := p.order
	if predictor == 3 {
		order = binary.LittleEndian
	}

	validW := min(c.w, width-c.x0)
	validH := min(rows, height-c.y0)

	for r := range validH {
		row := dec[r*rowBytes : (r+1)*rowBytes]

		switch predictor {
		case 2:
			p.undoHorizontalPredictor(row, spc, codec.size)
		case 3:
			undoFloatPredictor(row, spc, codec.size)
		}

		dst := (c.y0+r)*width + c.x0
		for col := range validW {
			if c.sample >= 0 {
				bands[c.sample][dst+col] = codec.decode(order, row[col*codec.size:])
				continue
			}

			for s := range samples {
				bands[s][dst+col] = codec.decode(order, row[(col*samples+s)*codec.size:])
			}
		}
	}

	return nil
}

// undoHorizontalPredictor reverses TIFF predictor 2 on one row. Each sample is
// the difference to the same sample of the previous pixel.
func (p *tifParser) undoHorizontalPredictor(row []byte, stride, size int) {
	n := len(row) / size
	for i := stride; i < n; i++ {
		cur, prev := row[i*size:], row[(i-stride)*size:]
		switch size {
		case 2:
			p.order.PutUint16(cur, p.order.Uint16(cur)+p.order.Uint16(prev))
		case 4:
			p.order.PutUint32(cur, p.order.Uint32(cur)+p.order.Uint32(prev))
		}
	}
}

// undoFloatPredictor reverses libtiff predictor 3 on one row. The row holds
// byte planes, most significant first, differenced with a stride of one pixel.
// The result is little-endian.
func undoFloatPredictor(row []byte, stride, size int) {
	for i := stride; i < len(row); i++ {
		row[i] += row[i-stride]
	}

	wc := len(row) / size
	tmp := bytes.Clone(row)

	for i := range wc {
		for b := range size {
			row[i*size+b] = tmp[(size-b-1)*wc+i]
		}
	}
}

func (p *tifParser) isTiled(tags map[uint16]ifdEntry) bool {
	if len(p.tagLongArray(tags, 273)) > 0 {
		return false
	}

	if len(p.tagLongArray(tags, 324)) > 1 {
		return true
	}

	if len(p.tagLongArray(tags, 322)) > 1 {
		return true
	}

	return false
}

func (p *tifParser) tileLayout(tags map[uint16]ifdEntry) (offsets, counts []uint32, tileW, tileH int) {
	// Standard TIFF: 322/323 offsets, 324/325 dimensions.
	offsets = p.tagLongArray(tags, 322)
	counts = p.tagLongArray(tags, 323)
	tileW = int(p.tagLong(tags, 324))
	tileH = int(p.tagLong(tags, 325))

	// PROJ GTG: 322/323 hold tile size, 324/325 hold offset tables.
	if len(offsets) <= 1 && len(p.tagLongArray(tags, 324)) > 1 {
		offsets = p.tagLongArray(tags, 324)
		counts = p.tagLongArray(tags, 325)
		tileW = int(p.tagLong(tags, 322))
		tileH = int(p.tagLong(tags, 323))
	}

	return offsets, counts, tileW, tileH
}

func decompressTIFF(raw []byte, compression int) ([]byte, error) {
	switch compression {
	case 1: // none
		return raw, nil
	case 8, 32946: // deflate / adobe deflate
		zr, err := zlib.NewReader(bytes.NewReader(raw))
		if err != nil {
			return nil, fmt.Errorf("tiff: deflate: %w", err)
		}

		defer zr.Close() //nolint:errcheck

		return io.ReadAll(zr)
	default:
		return nil, fmt.Errorf("tiff: unsupported compression %d", compression)
	}
}

// gdalMetadata holds the GDAL_METADATA items of one image directory. Items
// with a sample attribute describe one band.
type gdalMetadata struct {
	dataset map[string]string
	samples map[int]map[string]string
}

var (
	gdalItemRE   = regexp.MustCompile(`<Item\s+name="([^"]+)"([^>]*)>([^<]*)</Item>`)
	gdalSampleRE = regexp.MustCompile(`sample="(\d+)"`)
)

func parseGDALMetadata(s string) gdalMetadata {
	m := gdalMetadata{dataset: map[string]string{}, samples: map[int]map[string]string{}}

	for _, item := range gdalItemRE.FindAllStringSubmatch(s, -1) {
		name, value := item[1], strings.TrimSpace(item[3])

		sm := gdalSampleRE.FindStringSubmatch(item[2])
		if sm == nil {
			m.dataset[name] = value
			continue
		}

		idx, err := strconv.Atoi(sm[1])
		if err != nil {
			continue
		}

		if m.samples[idx] == nil {
			m.samples[idx] = map[string]string{}
		}
		m.samples[idx][name] = value
	}

	return m
}

func (m gdalMetadata) get(name string) string {
	return m.dataset[name]
}

func (m gdalMetadata) sample(idx int, name string) string {
	return m.samples[idx][name]
}

// band returns the sample whose DESCRIPTION is desc, or fallback.
func (m gdalMetadata) band(desc string, fallback int) int {
	for idx, items := range m.samples {
		if items["DESCRIPTION"] == desc {
			return idx
		}
	}

	return fallback
}
