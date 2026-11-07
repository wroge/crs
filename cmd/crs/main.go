package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/wroge/crs"
)

const usage = `crs transforms coordinates.

  crs transform [flags] <from> <to>
  crs info <definition>
  crs info datum <name>
  crs info spheroid <name>

<from>, <to>, and <definition> are an EPSG code or a definition string.
Columns are longitude, latitude, height, or easting, northing, height, or X, Y, Z.
Geographic coordinates are longitude first, not latitude first as in cs2cs.

Exit status 2 means a system failed to load. Exit status 1 means at least one
point failed; that line is written as "* * *" and later points still run.
`

const transformUsage = `usage: crs transform [flags] <from> <to>

Read one point per line from stdin. Two numbers are enough; the height is then 0.
Geographic coordinates are longitude first, not latitude first as in cs2cs.

`

const infoUsage = `usage: crs info <definition>
       crs info datum <name>
       crs info spheroid <name>

Print a coordinate reference system, a datum, or a spheroid.
<definition> is an EPSG code or a definition string.
-bbox on a datum keeps transformations whose area intersects minLon,minLat,maxLon,maxLat.
-expand replaces a datum name with its transformations and a spheroid name with a and fi.
-pretty keeps the datum and spheroid names and indents the values that belong to them.
-json prints the library values as objects. -pretty indents that JSON.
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
	)

	fs.Func("epoch", "coordinate epoch as a decimal year", func(s string) error {
		v, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return fmt.Errorf("epoch: %w", err)
		}
		epoch = v
		epochSet = true
		return nil
	})
	fs.Var(&dirs, "grid-dir", "directory of local grid files (repeatable)")
	fs.StringVar(&cdn, "grid-cdn", "", "base URL for grid downloads")
	fs.StringVar(&cache, "cache", "", "directory for grids downloaded from the CDN")
	fs.Func("d", "round output to this many decimal places", func(s string) error {
		v, err := strconv.Atoi(s)
		if err != nil || v < 0 {
			return errors.New("d: want a non-negative integer")
		}
		decimals = v
		roundOut = true
		return nil
	})

	if err := fs.Parse(args); err != nil {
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

	var fn crs.TransformFunc
	if epochSet {
		fn, err = from.AtEpoch(epoch).TransformTo(to.AtEpoch(epoch))
	} else {
		fn, err = from.TransformTo(to)
	}
	if err != nil {
		return finish(2, writef(stderr, "%s -> %s: %v\n", fromArg, toArg, err))
	}
	if roundOut {
		fn = fn.Round(decimals)
	}

	return stream(fn, roundOut, decimals, stdin, stdout, stderr)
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
		if bboxSet {
			return finish(2, writef(stderr, "-bbox applies to a datum\n"))
		}
		return showCRS(fs.Arg(0), expand, pretty, asJSON, stdout, stderr)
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

func showCRS(arg string, expand, pretty, asJSON bool, stdout, stderr io.Writer) int {
	sys, err := load(arg)
	if err != nil {
		return finish(2, writef(stderr, "%s: %v\n", arg, err))
	}
	if asJSON {
		return finish(0, writeJSON(sys, pretty, stdout))
	}

	return finish(0, writef(stdout, "%s\n", renderCRS(sys, expand, pretty)))
}

func showDatum(name string, bbox crs.BoundingBox, bboxSet, expand, pretty, asJSON bool, stdout, stderr io.Writer) int {
	d, err := crs.LoadDatum(name)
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

	text := d.String()
	switch {
	case pretty:
		text = prettyDatum(d, expand, true)
	case expand:
		text = expandedDatumLine(d)
	}
	return finish(0, writef(stdout, "%s\n", text))
}

func showSpheroid(name string, pretty, asJSON bool, stdout, stderr io.Writer) int {
	s, err := crs.LoadSpheroid(name)
	if err != nil {
		return finish(2, writef(stderr, "%s: %v\n", name, err))
	}
	if asJSON {
		return finish(0, writeJSON(s, pretty, stdout))
	}

	text := s.String()
	if pretty {
		text = "spheroid=" + s.Name + "\n  " + strings.Join(strings.Fields(text), "\n  ")
	}
	return finish(0, writef(stdout, "%s\n", text))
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
	fields := strings.Fields(d.Spheroid.String())
	if d.EPSG != 0 {
		fields = append([]string{"epsg=" + strconv.Itoa(d.EPSG)}, fields...)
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
		lines[i] = prettyTransformation(t, pretty)
	}
	if pretty {
		return strings.Join(lines, "\n\n")
	}
	return strings.Join(lines, " ")
}

func prettyTransformation(t crs.Transformation, pretty bool) string {
	op := ""
	if t.Operation != nil {
		op = fmt.Sprint(t.Operation)
	}
	op = strings.TrimPrefix(op, "operation=")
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
	identity := identityTokens(t, pretty)
	meta := []string{
		"target=" + target,
		"accuracy=" + strconv.FormatFloat(t.Accuracy, 'f', -1, 64),
		"bbox=" + t.BoundingBox.String(),
	}
	if !pretty {
		line := "operation=" + name
		if len(identity) > 0 {
			line += " " + strings.Join(identity, " ")
		}
		if len(params) > 0 {
			line += " " + strings.Join(params, " ")
		}
		return line + " " + strings.Join(meta, " ")
	}

	var b strings.Builder
	fmt.Fprintf(&b, "operation=%s", name)
	for _, param := range append(append(identity, params...), meta...) {
		fmt.Fprintf(&b, "\n  %s", param)
	}
	return b.String()
}

func identityTokens(t crs.Transformation, pretty bool) []string {
	var tokens []string
	if t.EPSG != 0 {
		tokens = append(tokens, "epsg="+strconv.Itoa(t.EPSG))
	}
	if t.Name != "" {
		value := t.Name
		if !pretty {
			value = quoteInfoToken(t.Name)
		}
		tokens = append(tokens, "name="+value)
	}
	return tokens
}

func quoteInfoToken(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' || s[i] == '"' {
			b.WriteByte('\\')
		}
		b.WriteByte(s[i])
	}
	b.WriteByte('"')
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

// flagsFirst moves flag arguments in front of positionals so -bbox can follow a name.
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

func stream(fn crs.TransformFunc, roundOut bool, decimals int, stdin io.Reader, stdout, stderr io.Writer) int {
	sc := bufio.NewScanner(stdin)
	code := 0
	lineNo := 0
	for sc.Scan() {
		lineNo++
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}

		a, b, c, err := parsePoint(line)
		if err == nil {
			a, b, c, err = fn(a, b, c)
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
		if err := writef(stdout, "%s\n", formatPoint(a, b, c, roundOut, decimals)); err != nil {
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

type repeatFlag []string

func (f *repeatFlag) String() string {
	return strings.Join(*f, ",")
}

func (f *repeatFlag) Set(s string) error {
	*f = append(*f, s)
	return nil
}
