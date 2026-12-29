package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"

	"github.com/wroge/crs"
)

const usage = `crs transforms coordinates.

  crs transform [flags] <from> <to>
  crs info <definition>
  crs info datum <name|code>
  crs info spheroid <name|code>

<from> and <to> are a CRS code (4326 or EPSG:4326) or a definition string.
crs info also accepts an ellipsoid, datum, or operation code, such as 7022,
6326, or 15869. Flags may come before or after the arguments.
Columns are longitude, latitude, height, or easting, northing, height, or X, Y, Z.
Geographic coordinates are longitude first, not latitude first as in cs2cs.

Exit status 2 means a system failed to load. Exit status 1 means at least one
point failed; that line is written as "* * *" and later points still run.
`

const transformUsage = `usage: crs transform [flags] <from> <to>

Read one point per line from stdin. Two numbers are enough; the height is then 0.
Geographic coordinates are longitude first, not latitude first as in cs2cs.
-accuracy appends the summed published accuracy of the datum operations in metres,
or "ballpark" where a datum without a published transformation is treated as
identical to its neighbour. Such points can be off by hundreds of metres.
-strict fails them instead.

`

const infoUsage = `usage: crs info <definition>
       crs info datum <name|code>
       crs info spheroid <name|code>

Print a coordinate reference system, a datum, or a spheroid.
<definition> is a CRS code (4326 or EPSG:4326), an ellipsoid, datum, or
operation code (7022, 6326, 15869), or a definition string.
A datum file's epsg is the datum code. A spheroid file's epsg is the ellipsoid
code. A transformation's epsg is the operation code. The one-line form names the
record: spheroid=international1924, datum=wgs84, and the operation's name.
-pretty prints each on its own line.
-bbox keeps transformations whose area intersects minLon,minLat,maxLon,maxLat.
It applies to a datum name, a datum code, and an operation code. A spheroid or a
coordinate reference system alone has no such area.
-expand replaces a spheroid name with a and fi. On a CRS line it also replaces
the datum name with that datum's values. A datum or operation line keeps datum=
and the operation name. The CRS line keeps a single epsg, the datum code.
-pretty -expand also prints the ellipsoid code under the spheroid.
-pretty keeps the datum and spheroid names and indents the values that belong to them.
-json prints the library values as objects. A bare code is an object with crs,
spheroid, datum, and operations; empty fields are left out. datum and spheroid
lookups stay the record itself. -pretty indents that JSON.
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return finish(2, writef(stderr, "%s", usage))
	}

	switch args[0] {
	case "help", "-h", "--help":
		return finish(0, writef(stdout, "%s", usage))
	case "transform":
		return cmdTransform(args[1:], stdin, stdout, stderr)
	case "info":
		return cmdInfo(args[1:], stdout, stderr)
	default:
		return finish(2, writef(stderr, "unknown command %q\n\n%s", args[0], usage))
	}
}

func cmdTransform(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("transform", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		_ = writef(fs.Output(), "%s", transformUsage)
		fs.PrintDefaults()
	}

	var (
		epoch    float64
		epochSet bool
		cdn      string
		cache    string
		decimals int
		roundOut bool
		dirs     repeatFlag
		showAcc  bool
		strict   bool
	)

	fs.Func("epoch", "coordinate epoch as a decimal year", func(s string) error {
		v, err := strconv.ParseFloat(s, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return errors.New("want a decimal year")
		}
		epoch = v
		epochSet = true
		return nil
	})
	fs.Var(&dirs, "grid-dir", "directory of local grid files (repeatable)")
	fs.StringVar(&cdn, "grid-cdn", "", "base URL for grid downloads")
	fs.StringVar(&cache, "cache", "", "directory for grids downloaded from the CDN")
	fs.Func("d", fmt.Sprintf("round output to this many decimal places (0-%d)", crs.MaxDecimals), func(s string) error {
		v, err := strconv.Atoi(s)
		if err != nil || v < 0 || v > crs.MaxDecimals {
			return fmt.Errorf("want an integer from 0 to %d", crs.MaxDecimals)
		}
		decimals = v
		roundOut = true
		return nil
	})
	fs.BoolVar(&showAcc, "accuracy", false, "append the datum accuracy in metres, or ballpark")
	fs.BoolVar(&strict, "strict", false, "fail points that need a datum hop without a published transformation")

	if err := fs.Parse(flagsFirst(args)); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 2 {
		fs.Usage()
		return 2
	}

	registerGrids(dirs, cdn, cache)

	fromArg, toArg := fs.Arg(0), fs.Arg(1)
	from, err := load(fromArg)
	if err != nil {
		return finish(2, writef(stderr, "%s: %v\n", fromArg, err))
	}
	to, err := load(toArg)
	if err != nil {
		return finish(2, writef(stderr, "%s: %v\n", toArg, err))
	}

	if epochSet {
		from, to = from.AtEpoch(epoch), to.AtEpoch(epoch)
	}
	fn, err := from.TransformToWithAccuracy(to)
	if err != nil {
		return finish(2, writef(stderr, "%s -> %s: %v\n", fromArg, toArg, err))
	}
	if roundOut {
		fn = fn.Round(decimals)
	}

	return stream(fn, output{round: roundOut, decimals: decimals, accuracy: showAcc, strict: strict}, stdin, stdout, stderr)
}

type output struct {
	round    bool
	decimals int
	accuracy bool
	strict   bool
}

func cmdInfo(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("info", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		_ = writef(fs.Output(), "%s", infoUsage)
		fs.PrintDefaults()
	}

	var (
		bbox    crs.BoundingBox
		bboxSet bool
		expand  bool
		pretty  bool
		asJSON  bool
	)
	addBBoxFlag(fs, &bbox, &bboxSet)
	fs.BoolVar(&expand, "expand", false, "replace datum and spheroid names with their values")
	fs.BoolVar(&pretty, "pretty", false, "keep datum and spheroid names and indent the values that belong to them")
	fs.BoolVar(&asJSON, "json", false, "format the output as json")

	if err := fs.Parse(flagsFirst(args)); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	switch fs.NArg() {
	case 1:
		return showCRS(fs.Arg(0), bbox, bboxSet, expand, pretty, asJSON, stdout, stderr)
	case 2:
		switch fs.Arg(0) {
		case "datum":
			return showDatum(fs.Arg(1), bbox, bboxSet, expand, pretty, asJSON, stdout, stderr)
		case "spheroid":
			if bboxSet {
				return finish(2, writef(stderr, "-bbox does not apply to a spheroid\n"))
			}
			return showSpheroid(fs.Arg(1), pretty, asJSON, stdout, stderr)
		default:
			fs.Usage()
			return 2
		}
	default:
		fs.Usage()
		return 2
	}
}

func showCRS(arg string, bbox crs.BoundingBox, bboxSet, expand, pretty, asJSON bool, stdout, stderr io.Writer) int {
	if code, ok := catalogCode(arg); ok {
		return showCatalog(code, bbox, bboxSet, expand, pretty, asJSON, stdout, stderr)
	}
	if bboxSet {
		return finish(2, writef(stderr, "-bbox applies to a datum\n"))
	}

	sys, err := load(arg)
	if err != nil {
		return finish(2, writef(stderr, "%s: %v\n", arg, err))
	}
	if asJSON {
		return finish(0, writeJSON(sys, pretty, stdout))
	}

	return finish(0, writef(stdout, "%s\n", renderCRS(sys, expand, pretty)))
}

// catalogCode accepts 7022 and EPSG:7022. A definition string is not a code.
func catalogCode(s string) (int, bool) {
	s = strings.TrimSpace(s)
	if n, err := strconv.Atoi(s); err == nil {
		return n, true
	}
	prefix, num, ok := strings.Cut(s, ":")
	if !ok || !strings.EqualFold(prefix, "epsg") {
		return 0, false
	}
	n, err := strconv.Atoi(num)
	if err != nil {
		return 0, false
	}
	return n, true
}

// showCatalog prints every record that carries code. Text for a single kind
// matches a named lookup. JSON for a code is always an envelope, so 31300 and
// 7022 decode the same way as a code that is more than one record.
func showCatalog(code int, bbox crs.BoundingBox, bboxSet, expand, pretty, asJSON bool, stdout, stderr io.Writer) int {
	hit, ok := crs.DescribeEPSG(code)
	if !ok {
		return finish(2, writef(stderr, "%d: epsg not found: %d\n", code, code))
	}
	if bboxSet && hit.Datum == nil && len(hit.Operations) == 0 {
		if hit.CRS == nil && hit.Spheroid != nil {
			return finish(2, writef(stderr, "-bbox does not apply to a spheroid\n"))
		}
		return finish(2, writef(stderr, "-bbox applies to a datum\n"))
	}
	if bboxSet {
		if hit.Datum != nil {
			d, err := hit.Datum.Restrict(bbox)
			if err != nil {
				return finish(2, writef(stderr, "%d: %v\n", code, err))
			}
			hit.Datum = &d
		}
		ops, err := restrictOperations(hit.Operations, bbox)
		if err != nil {
			return finish(2, writef(stderr, "%d: %v\n", code, err))
		}
		hit.Operations = ops
		if hit.Datum == nil && len(hit.Operations) == 0 && hit.CRS == nil {
			return finish(2, writef(stderr, "%d: no transformation in the area of use\n", code))
		}
	}
	if hit.Datum != nil && len(hit.Operations) > 0 {
		kept := make([]crs.Datum, 0, len(hit.Operations))
		for _, d := range hit.Operations {
			if d.Name != hit.Datum.Name {
				kept = append(kept, d)
			}
		}
		hit.Operations = kept
	}

	if asJSON {
		return finish(0, writeJSON(catalogDoc(hit), pretty, stdout))
	}
	if hit.CRS == nil && hit.Spheroid != nil && hit.Datum == nil && len(hit.Operations) == 0 {
		return finish(0, writef(stdout, "%s\n", spheroidText(*hit.Spheroid, pretty)))
	}
	if hit.CRS == nil && hit.Datum != nil && hit.Spheroid == nil && len(hit.Operations) == 0 {
		return finish(0, writef(stdout, "%s\n", datumText(*hit.Datum, expand, pretty)))
	}
	if hit.CRS != nil && hit.Spheroid == nil && hit.Datum == nil && len(hit.Operations) == 0 {
		return finish(0, writef(stdout, "%s\n", renderCRS(*hit.CRS, expand, pretty)))
	}

	var parts []string
	if hit.CRS != nil {
		parts = append(parts, renderCRS(*hit.CRS, expand, pretty))
	}
	if hit.Spheroid != nil {
		parts = append(parts, spheroidText(*hit.Spheroid, pretty))
	}
	if hit.Datum != nil {
		parts = append(parts, datumText(*hit.Datum, expand, pretty))
	}
	if len(hit.Operations) > 0 {
		parts = append(parts, formatOperations(hit.Operations, expand, pretty))
	}
	return finish(0, writef(stdout, "%s\n", strings.Join(parts, "\n\n")))
}

func restrictOperations(datums []crs.Datum, bbox crs.BoundingBox) ([]crs.Datum, error) {
	kept := make([]crs.Datum, 0, len(datums))
	for _, d := range datums {
		d, err := d.Restrict(bbox)
		if err != nil {
			return nil, err
		}
		if len(d.Transformations) == 0 {
			continue
		}
		kept = append(kept, d)
	}
	return kept, nil
}

func catalogDoc(hit crs.EPSGHit) map[string]any {
	doc := map[string]any{}
	if hit.CRS != nil {
		doc["crs"] = *hit.CRS
	}
	if hit.Spheroid != nil {
		doc["spheroid"] = *hit.Spheroid
	}
	if hit.Datum != nil {
		doc["datum"] = *hit.Datum
	}
	if len(hit.Operations) > 0 {
		doc["operations"] = hit.Operations
	}
	return doc
}

func formatOperations(datums []crs.Datum, expand, pretty bool) string {
	parts := make([]string, len(datums))
	for i, d := range datums {
		parts[i] = datumText(d, expand, pretty)
	}
	sep := "\n"
	if pretty {
		sep = "\n\n"
	}
	return strings.Join(parts, sep)
}

func loadDatumArg(arg string) (crs.Datum, error) {
	if code, ok := catalogCode(arg); ok {
		hit, ok := crs.DescribeEPSG(code)
		if !ok || hit.Datum == nil {
			return crs.Datum{}, fmt.Errorf("datum not found: %s", arg)
		}
		return *hit.Datum, nil
	}
	return crs.LoadDatum(arg)
}

func loadSpheroidArg(arg string) (crs.Spheroid, error) {
	if code, ok := catalogCode(arg); ok {
		hit, ok := crs.DescribeEPSG(code)
		if !ok || hit.Spheroid == nil {
			return crs.Spheroid{}, fmt.Errorf("spheroid not found: %s", arg)
		}
		return *hit.Spheroid, nil
	}
	return crs.LoadSpheroid(arg)
}

func showDatum(name string, bbox crs.BoundingBox, bboxSet, expand, pretty, asJSON bool, stdout, stderr io.Writer) int {
	d, err := loadDatumArg(name)
	if err != nil {
		return finish(2, writef(stderr, "%s: %v\n", name, err))
	}
	if bboxSet {
		d, err = d.Restrict(bbox)
		if err != nil {
			return finish(2, writef(stderr, "%s: %v\n", name, err))
		}
	}

	if asJSON {
		return finish(0, writeJSON(d, pretty, stdout))
	}

	return finish(0, writef(stdout, "%s\n", datumText(d, expand, pretty)))
}

func showSpheroid(name string, pretty, asJSON bool, stdout, stderr io.Writer) int {
	s, err := loadSpheroidArg(name)
	if err != nil {
		return finish(2, writef(stderr, "%s: %v\n", name, err))
	}
	if asJSON {
		return finish(0, writeJSON(s, pretty, stdout))
	}

	return finish(0, writef(stdout, "%s\n", spheroidText(s, pretty)))
}

// spheroidText names the ellipsoid. The parameter string is the spheroid file
// and has no name of its own, so a code lookup such as 7022 would otherwise
// show only a, fi, and epsg.
func spheroidText(s crs.Spheroid, pretty bool) string {
	if pretty {
		return "spheroid=" + s.Name + "\n  " + strings.Join(strings.Fields(s.String()), "\n  ")
	}
	if s.Name == "" {
		return s.String()
	}
	return "spheroid=" + s.Name + " " + s.String()
}

// datumText names the datum. -expand replaces the spheroid name with a and fi
// and keeps the datum name, so a code lookup still says which datum it is.
// -pretty prints the datum, the spheroid, and each operation name on their own lines.
func datumText(d crs.Datum, expand, pretty bool) string {
	switch {
	case pretty:
		return prettyDatum(d, expand, true)
	case expand:
		line := expandedDatumLine(d)
		if d.Name == "" {
			return line
		}
		return "datum=" + d.Name + " " + line
	}
	if d.Name == "" {
		return d.String()
	}
	return "datum=" + d.Name + " " + d.String()
}

func renderCRS(sys crs.CRS, expand, pretty bool) string {
	if !pretty {
		if !expand {
			return sys.String()
		}
		fields := strings.Fields(sys.String())
		datumField := "datum=" + sys.Datum.Name
		parts := make([]string, 0, len(fields))
		for _, field := range fields {
			if field == datumField {
				parts = append(parts, expandedDatumLine(sys.Datum))
				continue
			}
			parts = append(parts, field)
		}
		return strings.Join(parts, " ")
	}
	return prettyCRS(sys, expand)
}

func prettyCRS(sys crs.CRS, expand bool) string {
	fields := strings.Fields(sys.String())
	var b strings.Builder
	i := 0
	if i < len(fields) && strings.HasPrefix(fields[i], "conversion=") {
		b.WriteString(fields[i])
		i++
		for i < len(fields) && !isTopLevelCRSField(fields[i]) {
			fmt.Fprintf(&b, "\n  %s", fields[i])
			i++
		}
	}
	for i < len(fields) {
		field := fields[i]
		i++
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		if strings.HasPrefix(field, "datum=") {
			b.WriteString(prettyDatum(sys.Datum, expand, expand))
			continue
		}
		b.WriteString(field)
	}
	return b.String()
}

func isTopLevelCRSField(field string) bool {
	return strings.HasPrefix(field, "bbox=") || strings.HasPrefix(field, "datum=") || strings.HasPrefix(field, "unit=")
}

func expandedDatumLine(d crs.Datum) string {
	// One epsg token: the datum code. The ellipsoid code uses the same token
	// and would be indistinguishable on this line. a and fi define the ellipsoid.
	var fields []string
	if d.EPSG != 0 {
		fields = append(fields, "epsg="+strconv.Itoa(d.EPSG))
	}
	for _, field := range strings.Fields(d.Spheroid.String()) {
		if strings.HasPrefix(field, "epsg=") {
			continue
		}
		fields = append(fields, field)
	}
	if d.PrimeMeridian != 0 {
		fields = append(fields, "pm="+strconv.FormatFloat(d.PrimeMeridian, 'f', -1, 64))
	}
	head := strings.Join(fields, " ")
	ops := transformationText(d, false)
	if ops == "" {
		return head
	}
	return head + " " + ops
}

func prettyDatum(d crs.Datum, expand, operations bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "datum=%s", d.Name)
	if d.EPSG != 0 {
		fmt.Fprintf(&b, "\n  epsg=%d", d.EPSG)
	}
	if d.PrimeMeridian != 0 {
		fmt.Fprintf(&b, "\n  pm=%s", strconv.FormatFloat(d.PrimeMeridian, 'f', -1, 64))
	}
	fmt.Fprintf(&b, "\n  spheroid=%s", d.Spheroid.Name)
	if expand {
		for _, value := range strings.Fields(d.Spheroid.String()) {
			fmt.Fprintf(&b, "\n    %s", value)
		}
	}
	if !operations {
		return b.String()
	}
	ops := transformationText(d, true)
	if ops == "" {
		return b.String()
	}
	b.WriteString("\n\n")
	b.WriteString(indentBlock(ops, "  "))
	return b.String()
}

func indentBlock(s, pad string) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		if line != "" {
			lines[i] = pad + line
		}
	}
	return strings.Join(lines, "\n")
}

func transformationText(d crs.Datum, pretty bool) string {
	if len(d.Transformations) == 0 {
		return ""
	}
	lines := make([]string, len(d.Transformations))
	for i, t := range d.Transformations {
		if pretty {
			lines[i] = prettyTransformation(t)
			continue
		}
		lines[i] = t.String()
	}
	if pretty {
		return strings.Join(lines, "\n\n")
	}
	return strings.Join(lines, " ")
}

func prettyTransformation(t crs.Transformation) string {
	op := ""
	if t.Operation != nil {
		op = fmt.Sprint(t.Operation)
	}
	fields := strings.Fields(op)
	name := ""
	params := fields
	if len(fields) > 0 {
		name = fields[0]
		params = fields[1:]
	}
	target := ""
	if t.Target != nil {
		target = t.Target.Name
	}
	var lines []string
	if t.EPSG != 0 {
		lines = append(lines, "epsg="+strconv.Itoa(t.EPSG))
	}
	if t.Name != "" {
		lines = append(lines, "name="+t.Name)
	}
	lines = append(lines, params...)
	if t.Ballpark {
		lines = append(lines, "ballpark=true")
	}
	if t.Frame != "" {
		lines = append(lines, "frame="+t.Frame)
	}
	lines = append(lines,
		"target="+target,
		"accuracy="+strconv.FormatFloat(t.Accuracy, 'f', -1, 64),
		"bbox="+t.BoundingBox.String(),
	)

	var b strings.Builder
	fmt.Fprintf(&b, "operation=%s", name)
	for _, line := range lines {
		fmt.Fprintf(&b, "\n  %s", line)
	}
	return b.String()
}

func registerGrids(dirs []string, cdn, cache string) {
	for _, dir := range dirs {
		crs.RegisterGridDir(dir)
	}
	if cdn == "" && cache == "" {
		return
	}
	if cdn == "" {
		cdn = "https://cdn.proj.org/"
	}
	if cache != "" {
		crs.SetGridCDN(cdn, cache)
		return
	}
	crs.SetGridCDN(cdn)
}

func addBBoxFlag(fs *flag.FlagSet, dst *crs.BoundingBox, set *bool) {
	fs.Func("bbox", "minLon,minLat,maxLon,maxLat; keep datum transformations that intersect this area", func(s string) error {
		box, err := parseBBox(s)
		if err != nil {
			return err
		}
		*dst = box
		*set = true
		return nil
	})
}

func parseBBox(s string) (crs.BoundingBox, error) {
	parts := strings.Split(s, ",")
	if len(parts) != 4 {
		return crs.BoundingBox{}, errors.New("bbox: want minLon,minLat,maxLon,maxLat")
	}

	vals := make([]float64, 4)
	for i, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil {
			return crs.BoundingBox{}, fmt.Errorf("bbox: %w", err)
		}
		vals[i] = v
	}

	return crs.BoundingBox{
		MinLon: vals[0],
		MinLat: vals[1],
		MaxLon: vals[2],
		MaxLat: vals[3],
	}, nil
}

// flagsFirst moves flag arguments in front of positionals so flags may follow
// the systems or a datum name.
func flagsFirst(args []string) []string {
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(a, "-") || a == "-" {
			pos = append(pos, a)
			continue
		}
		flags = append(flags, a)
		name := strings.TrimLeft(a, "-")
		if eq := strings.IndexByte(name, '='); eq >= 0 {
			name = name[:eq]
		}
		if strings.Contains(a, "=") || !flagTakesValue(name) || i+1 >= len(args) {
			continue
		}
		i++
		flags = append(flags, args[i])
	}
	return append(flags, pos...)
}

func flagTakesValue(name string) bool {
	switch name {
	case "epoch", "grid-dir", "grid-cdn", "cache", "d", "bbox":
		return true
	default:
		return false
	}
}

func load(s string) (crs.CRS, error) {
	if n, err := strconv.Atoi(s); err == nil {
		return crs.Load(n)
	}
	return crs.Load(s)
}

func stream(fn crs.AccuracyFunc, out output, stdin io.Reader, stdout, stderr io.Writer) int {
	sc := bufio.NewScanner(stdin)
	code := 0
	lineNo := 0
	for sc.Scan() {
		lineNo++
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}

		var acc crs.Accuracy
		a, b, c, err := parsePoint(line)
		if err == nil {
			a, b, c, acc, err = fn(a, b, c)
		}
		if err == nil && out.strict && acc.Ballpark {
			err = crs.ErrBallpark
		}
		if err != nil {
			if err := writef(stderr, "line %d: %v\n", lineNo, err); err != nil {
				return 1
			}
			if err := writef(stdout, "* * *\n"); err != nil {
				return 1
			}
			code = 1
			continue
		}
		text := formatPoint(a, b, c, out.round, out.decimals)
		if out.accuracy {
			text += " " + formatAccuracy(acc)
		}
		if err := writef(stdout, "%s\n", text); err != nil {
			return 1
		}
	}
	if err := sc.Err(); err != nil {
		return finish(1, writef(stderr, "stdin: %v\n", err))
	}
	return code
}

func writef(w io.Writer, format string, args ...any) error {
	_, err := fmt.Fprintf(w, format, args...)
	return err
}

func finish(code int, err error) int {
	if err != nil {
		return 1
	}
	return code
}

func parsePoint(line string) (float64, float64, float64, error) {
	fields := strings.Fields(line)
	if len(fields) < 2 || len(fields) > 3 {
		return 0, 0, 0, errors.New("want 2 or 3 numbers")
	}

	vals := make([]float64, 3)
	for i, field := range fields {
		v, err := strconv.ParseFloat(field, 64)
		if err != nil {
			return 0, 0, 0, fmt.Errorf("column %d: %w", i+1, err)
		}
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return 0, 0, 0, fmt.Errorf("column %d: %q is not a finite number", i+1, field)
		}
		vals[i] = v
	}
	return vals[0], vals[1], vals[2], nil
}

func formatPoint(a, b, c float64, roundOut bool, decimals int) string {
	prec := -1
	if roundOut {
		prec = decimals
	}
	return strconv.FormatFloat(a, 'f', prec, 64) + " " +
		strconv.FormatFloat(b, 'f', prec, 64) + " " +
		strconv.FormatFloat(c, 'f', prec, 64)
}

func formatAccuracy(acc crs.Accuracy) string {
	if acc.Ballpark {
		return "ballpark"
	}
	return strconv.FormatFloat(acc.Metres, 'f', -1, 64)
}

type repeatFlag []string

func (f *repeatFlag) String() string {
	return strings.Join(*f, ",")
}

func (f *repeatFlag) Set(s string) error {
	*f = append(*f, s)
	return nil
}
