package crs

import (
	"io"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// EPSGHit is every record that carries an EPSG code. Compounds that reuse a
// horizontal datum's code are not a second datum: Datum is that horizontal datum.
type EPSGHit struct {
	CRS      *CRS
	Spheroid *Spheroid
	Datum    *Datum
	// Operations are the datums that publish a transformation with this code,
	// each reduced to those transformations.
	Operations []Datum
}

func (h EPSGHit) empty() bool {
	return h.CRS == nil && h.Spheroid == nil && h.Datum == nil && len(h.Operations) == 0
}

type epsgKind int

const (
	epsgSpheroid epsgKind = iota
	epsgDatum
	epsgOperation
)

type epsgRef struct {
	kind epsgKind
	name string
}

var (
	epsgCatalogOnce sync.Once
	epsgCatalog     map[int][]epsgRef
)

// DescribeEPSG reports the coordinate reference system, ellipsoid, datum, and
// transformations published under code. ok is false when nothing carries it.
func DescribeEPSG(code int) (EPSGHit, bool) {
	epsgCatalogOnce.Do(buildEPSGCatalog)

	var hit EPSGHit
	if sys, err := Load(code); err == nil {
		hit.CRS = &sys
	}
	var datumNames []string
	opDatums := map[string]struct{}{}
	for _, ref := range epsgCatalog[code] {
		switch ref.kind {
		case epsgSpheroid:
			if hit.Spheroid != nil {
				continue
			}
			s, err := LoadSpheroid(ref.name)
			if err != nil {
				continue
			}
			hit.Spheroid = &s
		case epsgDatum:
			datumNames = append(datumNames, ref.name)
		case epsgOperation:
			opDatums[ref.name] = struct{}{}
		}
	}

	if name := primaryDatum(datumNames); name != "" {
		d, err := LoadDatum(name)
		if err == nil {
			hit.Datum = &d
		}
	}

	opNames := make([]string, 0, len(opDatums))
	for name := range opDatums {
		opNames = append(opNames, name)
	}
	slices.Sort(opNames)
	for _, name := range opNames {
		d, err := LoadDatum(name)
		if err != nil {
			continue
		}
		kept := make([]Transformation, 0, 1)
		for _, t := range d.Transformations {
			if t.EPSG == code {
				kept = append(kept, t)
			}
		}
		if len(kept) == 0 {
			continue
		}
		d.Transformations = kept
		hit.Operations = append(hit.Operations, d)
	}

	return hit, !hit.empty()
}

// primaryDatum is the horizontal datum when several files reuse its code.
// Every other name is that name plus an underscore and a vertical datum.
func primaryDatum(names []string) string {
	if len(names) == 0 {
		return ""
	}
	best := ""
	for _, name := range names {
		if !datumCovers(name, names) {
			continue
		}
		if best == "" || len(name) < len(best) {
			best = name
		}
	}
	if best != "" {
		return best
	}
	best = names[0]
	for _, name := range names[1:] {
		if len(name) < len(best) {
			best = name
		}
	}
	return best
}

func datumCovers(name string, names []string) bool {
	for _, other := range names {
		if other == name {
			continue
		}
		if !strings.HasPrefix(other, name+"_") {
			return false
		}
	}
	return true
}

func buildEPSGCatalog() {
	epsgCatalog = make(map[int][]epsgRef)
	readCatalog(spheroidDir, "spheroid", func(name, text string) {
		if code, ok := lineEPSG(text); ok {
			epsgCatalog[code] = append(epsgCatalog[code], epsgRef{kind: epsgSpheroid, name: name})
		}
	})
	readCatalog(datumDir, "datum", func(name, text string) {
		header := true
		for _, line := range strings.Split(text, "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			code, ok := lineEPSG(line)
			if header {
				if ok {
					epsgCatalog[code] = append(epsgCatalog[code], epsgRef{kind: epsgDatum, name: name})
				}
				header = false
				continue
			}
			if ok {
				epsgCatalog[code] = append(epsgCatalog[code], epsgRef{kind: epsgOperation, name: name})
			}
		}
	})
}

func readCatalog(fsys fs.FS, dir string, visit func(name, text string)) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".txt") {
			continue
		}
		file, err := fsys.Open(path.Join(dir, entry.Name()))
		if err != nil {
			continue
		}
		data, err := io.ReadAll(file)
		_ = file.Close()
		if err != nil {
			continue
		}
		visit(strings.TrimSuffix(entry.Name(), ".txt"), string(data))
	}
}

func lineEPSG(line string) (int, bool) {
	for _, field := range strings.Fields(line) {
		key, value, ok := strings.Cut(field, "=")
		if !ok || key != "epsg" {
			continue
		}
		code, err := strconv.Atoi(value)
		if err != nil {
			return 0, false
		}
		return code, true
	}
	return 0, false
}
