package crs

import (
	"container/heap"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"sync"
)

const maxPathHops = 8

// isHubEquivalent reports whether d may be treated as a free identity hop to/from
// WGS84. WGS 84 itself and a spheroid with no datum name are hubs. A named datum
// is a hub only when it publishes no operation. Restrict can empty a list that
// still has published operations; that datum is not a hub.
func isHubEquivalent(d Datum) bool {
	if d.restricted || len(d.Transformations) > 0 {
		return false
	}
	if d.Name == "" || strings.EqualFold(d.Name, "wgs84") {
		return true
	}

	published, err := LoadDatum(d.Name)
	if err != nil {
		return true
	}

	return len(published.Transformations) == 0
}

type revEdge struct {
	owner string
	index int
}

type edgeKey struct {
	owner   string
	index   int
	inverse bool
}

type graphEdge struct {
	key      edgeKey
	to       string
	accuracy float64
	inverse  bool
	// framed edges evaluate their operation in another datum, which needs an
	// extra path that can be a ballpark one.
	framed bool
}

// pathContext holds the settings of one path search.
type pathContext struct {
	hasEpoch bool
	epoch    float64 // coordinate epoch, decimal year
	// only3D drops operations that move lon and lat but keep the height
	// while the ellipsoid changes. It is set for the height of such a hop.
	only3D bool
}

// allows reports whether op may be used. Time-specific Helmerts need a
// matching coordinate epoch.
func (ctx pathContext) allows(op Operation) bool {
	if !timeSpecificAllowed(op, ctx.hasEpoch, ctx.epoch) {
		return false
	}

	return !ctx.only3D || !horizontalOnly(op)
}

// horizontalOnly reports operations that shift lon and lat between two
// datums and pass the height through unchanged.
func horizontalOnly(op Operation) bool {
	switch o := op.(type) {
	case HorizontalGrid, GeographicOffset:
		return true
	case Inverse:
		return horizontalOnly(o.Operation)
	default:
		return false
	}
}

var (
	reverseMu    sync.Mutex
	reverseReady bool
	reverseIndex map[string][]revEdge
)

func resetReverseIndex() {
	reverseMu.Lock()
	reverseIndex = nil
	reverseReady = false
	reverseMu.Unlock()
}

func reverseEdges() map[string][]revEdge {
	reverseMu.Lock()
	defer reverseMu.Unlock()
	if !reverseReady {
		reverseIndex = buildReverseIndex()
		reverseReady = true
	}
	return reverseIndex
}

func buildReverseIndex() map[string][]revEdge {
	idx := make(map[string][]revEdge)
	seen := make(map[string]bool)

	entries, err := fs.ReadDir(datumDir, "datum")
	if err == nil {
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".txt") {
				continue
			}

			name := strings.TrimSuffix(e.Name(), ".txt")
			d, err := LoadDatum(name)
			if err != nil {
				continue
			}

			addReverseEdges(idx, name, d)
			seen[name] = true
		}
	}

	datumStore.Range(func(key, value any) bool {
		name, ok := key.(string)
		if !ok || seen[name] {
			return true
		}
		d, ok := value.(Datum)
		if !ok {
			return true
		}
		addReverseEdges(idx, name, d)
		return true
	})

	return idx
}

func addReverseEdges(idx map[string][]revEdge, owner string, d Datum) {
	owner = strings.ToLower(owner)
	for i, t := range d.Transformations {
		if t.Target == nil || t.Operation == nil {
			continue
		}

		tgt := strings.ToLower(t.Target.Name)
		idx[tgt] = append(idx[tgt], revEdge{owner: owner, index: i})
	}
}

func datumName(d Datum) string {
	return strings.ToLower(d.Name)
}

// outgoingEdges returns graph edges from node that cover (glon, lat), excluding keys in excluded.
// glon is east of Greenwich. The search does not move the point, so a longitude
// relative to the start datum's prime meridian would be wrong at every other node.
// Forward and inverse candidates are already ordered by the owner's transformation sort
// (accuracy, then area); we emit one best edge per neighbor for Dijkstra, but
// edgesBetween returns all candidates for apply.
// ctx decides which operations may be used, see pathContext.allows.
func outgoingEdges(node string, glon, lat float64, excluded map[edgeKey]bool, ctx pathContext) []graphEdge {
	revIndex := reverseEdges()

	d, err := LoadDatum(node)
	if err != nil {
		return nil
	}

	best := make(map[string]graphEdge) // neighbor -> best edge

	consider := func(e graphEdge) {
		if excluded[e.key] {
			return
		}
		cur, ok := best[e.to]
		if !ok || e.accuracy < cur.accuracy {
			best[e.to] = e
		}
	}

	for i, t := range d.Transformations {
		if t.Target == nil || t.Operation == nil || !selectableOperation(t.Operation) {
			continue
		}

		if !ctx.allows(t.Operation) {
			continue
		}

		if !t.BoundingBox.Contains(glon, lat) {
			continue
		}

		tgt := strings.ToLower(t.Target.Name)
		if tgt == "" || tgt == node {
			continue
		}

		consider(graphEdge{
			key:      edgeKey{owner: node, index: i, inverse: false},
			to:       tgt,
			accuracy: t.Accuracy,
			inverse:  false,
		})
	}

	for _, rev := range revIndex[node] {
		owner, err := LoadDatum(rev.owner)
		if err != nil || rev.index < 0 || rev.index >= len(owner.Transformations) {
			continue
		}

		t := owner.Transformations[rev.index]
		if t.Target == nil || t.Operation == nil || !selectableOperation(t.Operation) {
			continue
		}

		if !ctx.allows(t.Operation) {
			continue
		}

		if !t.BoundingBox.Contains(glon, lat) {
			continue
		}

		consider(graphEdge{
			key:      edgeKey{owner: rev.owner, index: rev.index, inverse: true},
			to:       rev.owner,
			accuracy: t.Accuracy,
			inverse:  true,
		})
	}

	out := make([]graphEdge, 0, len(best))
	for _, e := range best {
		out = append(out, e)
	}

	return out
}

// edgesBetween returns all covering edges from→to (forward and inverse), in
// owner transformation order (accuracy ascending within each owner list).
func edgesBetween(from, to string, lon, lat float64, excluded map[edgeKey]bool, ctx pathContext) []graphEdge {
	from = strings.ToLower(from)
	to = strings.ToLower(to)

	var out []graphEdge

	glon := lon
	if fromDatum, err := LoadDatum(from); err == nil {
		glon = lon + fromDatum.primeMeridianLongitude()
		for i, t := range fromDatum.Transformations {
			if t.Target == nil || t.Operation == nil {
				continue
			}

			if !ctx.allows(t.Operation) {
				continue
			}

			if !selectableOperation(t.Operation) {
				continue
			}

			if !strings.EqualFold(t.Target.Name, to) {
				continue
			}

			if !t.BoundingBox.Contains(glon, lat) {
				continue
			}

			k := edgeKey{owner: from, index: i, inverse: false}
			if excluded[k] {
				continue
			}

			out = append(out, graphEdge{key: k, to: to, accuracy: t.Accuracy, inverse: false, framed: t.Frame != ""})
		}
	}

	if toDatum, err := LoadDatum(to); err == nil {
		// Inverse edge: coordinates remain in `from`'s frame (Greenwich AoU check).
		for i, t := range toDatum.Transformations {
			if t.Target == nil || t.Operation == nil {
				continue
			}

			if !ctx.allows(t.Operation) {
				continue
			}

			if !selectableOperation(t.Operation) {
				continue
			}

			if !strings.EqualFold(t.Target.Name, from) {
				continue
			}

			if !t.BoundingBox.Contains(glon, lat) {
				continue
			}

			k := edgeKey{owner: to, index: i, inverse: true}
			if excluded[k] {
				continue
			}

			out = append(out, graphEdge{key: k, to: to, accuracy: t.Accuracy, inverse: true, framed: t.Frame != ""})
		}
	}

	slices.SortStableFunc(out, func(a, b graphEdge) int {
		switch {
		case a.framed == b.framed:
			return 0
		case a.framed:
			return 1
		default:
			return -1
		}
	})

	return out
}

type pathNode struct {
	name   string
	cost   float64
	hops   int
	viaHub bool // true if wgs84 appears as a non-terminal intermediate so far
	prev   int  // index in settled slice; -1 for start
	edge   graphEdge
}

type pqItem struct {
	idx  int
	cost float64
	hops int
	hub  bool
}

type pathPQ []pqItem

func (p pathPQ) Len() int {
	return len(p)
}

func (p pathPQ) Less(i, j int) bool {
	if p[i].cost != p[j].cost {
		return p[i].cost < p[j].cost
	}

	if p[i].hops != p[j].hops {
		return p[i].hops < p[j].hops
	}

	if p[i].hub != p[j].hub {
		return !p[i].hub && p[j].hub
	}

	return p[i].idx < p[j].idx
}
func (p pathPQ) Swap(i, j int) {
	p[i], p[j] = p[j], p[i]
}

func (p *pathPQ) Push(x any) {
	*p = append(*p, x.(pqItem))
}

func (p *pathPQ) Pop() any {
	old := *p
	n := len(old)
	item := old[n-1]
	*p = old[:n-1]

	return item
}

func betterPath(aCost float64, aHops int, aHub bool, bCost float64, bHops int, bHub bool) bool {
	if aCost != bCost {
		return aCost < bCost
	}

	if aHops != bHops {
		return aHops < bHops
	}

	if aHub != bHub {
		return !aHub && bHub
	}

	return false
}

// findBestPath finds a minimum accumulated-accuracy path from→to covering (lon,lat).
func findBestPath(from, to Datum, lon, lat float64, excluded map[edgeKey]bool, ctx pathContext) ([]string, error) {
	start := datumName(from)
	goal := datumName(to)

	if start == "" || goal == "" {
		return nil, UnsupportedError{Err: errors.New("missing datum name")}
	}

	if start == goal {
		return []string{start}, nil
	}

	if excluded == nil {
		excluded = map[edgeKey]bool{}
	}

	// Datums with no published ops are treated as WGS84-equivalent (identity hops).
	searchFrom, searchTo := from, to
	prefix, suffix := "", ""

	if start != "wgs84" && isHubEquivalent(from) {
		prefix = start
		searchFrom = WGS84
	}

	if goal != "wgs84" && isHubEquivalent(to) {
		suffix = goal
		searchTo = WGS84
	}

	coreStart := datumName(searchFrom)
	coreGoal := datumName(searchTo)

	var core []string

	if coreStart == coreGoal {
		core = []string{coreStart}
	} else {
		var err error
		glon := lon + from.primeMeridianLongitude()
		core, err = findBestPathCore(coreStart, coreGoal, glon, lat, excluded, ctx)
		if err != nil {
			return nil, err
		}
	}

	path := make([]string, 0, len(core)+2)
	if prefix != "" {
		path = append(path, prefix)
	}

	path = append(path, core...)
	if suffix != "" {
		path = append(path, suffix)
	}

	return dedupeConsecutive(path), nil
}

func dedupeConsecutive(path []string) []string {
	if len(path) == 0 {
		return path
	}

	out := []string{path[0]}
	for _, n := range path[1:] {
		if n != out[len(out)-1] {
			out = append(out, n)
		}
	}

	return out
}

// isVerticalDatum reports whether every operation of the datum only changes
// the height. Such datums are height references, not horizontal frames.
func isVerticalDatum(name string) bool {
	d, err := LoadDatum(name)
	if err != nil {
		return false
	}

	vertical := false
	for _, t := range d.Transformations {
		switch t.Operation.(type) {
		case VerticalGrid, VerticalOffset, VerticalOffsetAndSlope:
			vertical = true
		default:
			return false
		}
	}

	return vertical
}

func findBestPathCore(start, goal string, glon, lat float64, excluded map[edgeKey]bool, ctx pathContext) ([]string, error) {
	// Height-only edges keep lon and lat and cost a few centimetres, so a
	// vertical datum tied to several frames would join them for free. Between
	// two horizontal datums it must not be a stepping stone.
	throughVertical := isVerticalDatum(start) || isVerticalDatum(goal)

	nodes := []pathNode{{
		name: start,
		cost: 0,
		hops: 0,
		prev: -1,
	}}
	best := map[string]int{start: 0}

	pq := &pathPQ{{idx: 0, cost: 0, hops: 0, hub: false}}
	heap.Init(pq)

	for pq.Len() > 0 {
		item := heap.Pop(pq).(pqItem)
		cur := nodes[item.idx]
		if bestIdx, ok := best[cur.name]; ok && bestIdx != item.idx {
			continue
		}
		if cur.name == goal {
			return reconstructPath(nodes, item.idx), nil
		}
		if cur.hops >= maxPathHops {
			continue
		}
		if cur.name != start && !throughVertical && isVerticalDatum(cur.name) {
			continue
		}

		for _, e := range outgoingEdges(cur.name, glon, lat, excluded, ctx) {
			nextCost := cur.cost + e.accuracy
			nextHops := cur.hops + 1
			viaHub := cur.viaHub
			if cur.name == "wgs84" && start != "wgs84" {
				viaHub = true
			}

			if prevIdx, ok := best[e.to]; ok {
				prev := nodes[prevIdx]
				if !betterPath(nextCost, nextHops, viaHub, prev.cost, prev.hops, prev.viaHub) {
					continue
				}
			}

			idx := len(nodes)
			nodes = append(nodes, pathNode{
				name:   e.to,
				cost:   nextCost,
				hops:   nextHops,
				viaHub: viaHub,
				prev:   item.idx,
				edge:   e,
			})
			best[e.to] = idx
			heap.Push(pq, pqItem{idx: idx, cost: nextCost, hops: nextHops, hub: viaHub})
		}
	}

	return nil, UnsupportedError{Err: fmt.Errorf("no transformation path from %s to %s", start, goal)}
}

func reconstructPath(nodes []pathNode, idx int) []string {
	var rev []string
	for idx >= 0 {
		rev = append(rev, nodes[idx].name)
		idx = nodes[idx].prev
	}
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	return rev
}

// applyEdge applies e and returns the accuracy of the operation it used. The
// owner is loaded by name, so time-dependent operations are evaluated at the
// coordinate epoch here; Datum.AtEpoch only reaches the end points of a path.
func applyEdge(e graphEdge, lon, lat, h float64, ctx pathContext) (float64, float64, float64, Accuracy, error) {
	owner, err := LoadDatum(e.key.owner)
	if err != nil {
		return 0, 0, 0, Accuracy{}, err
	}
	if e.key.index < 0 || e.key.index >= len(owner.Transformations) {
		return 0, 0, 0, Accuracy{}, UnsupportedError{Err: errors.New("invalid transformation index")}
	}
	t := owner.Transformations[e.key.index]
	if ctx.hasEpoch {
		t.Operation = operationAtEpoch(t.Operation, ctx.epoch)
	}
	t = owner.withMeridian(t)
	acc := Accuracy{}.add(t)

	if t.Frame != "" && t.Target != nil && t.Frame != strings.ToLower(t.Target.Name) {
		hF, frameAcc, ok, err := applyInFrame(t, e.inverse, lon, lat, h, ctx)
		if err != nil {
			return 0, 0, 0, Accuracy{}, err
		}
		if ok {
			return lon, lat, hF, acc.plus(frameAcc), nil
		}
		// The geoid belongs to another ellipsoid. Applying it here can miss
		// the height by tens of metres, so the published accuracy does not hold.
		acc.Ballpark = true
	}

	src, dst := e.key.owner, ""
	if t.Target != nil {
		dst = strings.ToLower(t.Target.Name)
	}
	if e.inverse {
		src, dst = dst, src
	}

	lon0, lat0, h0 := lon, lat, h
	if e.inverse {
		lon, lat, h, err = t.FromDatum(owner.Spheroid, lon, lat, h)
	} else {
		lon, lat, h, err = t.ToDatum(owner.Spheroid, lon, lat, h)
	}
	if err != nil {
		return 0, 0, 0, Accuracy{}, err
	}
	if ctx.only3D || !horizontalOnly(t.Operation) {
		return lon, lat, h, acc, nil
	}

	if h3, hAcc, ok := heightAcross(src, dst, lon0, lat0, h0, ctx); ok {
		return lon, lat, h3, acc.plus(hAcc), nil
	}
	if differentEllipsoid(src, dst) {
		acc.Ballpark = true
	}

	return lon, lat, h, acc, nil
}

// applyInFrame applies the vertical operation of t on the ellipsoidal heights
// of t.Frame instead of those of t.Target. lon and lat stay in the target
// datum. Forward turns a height of the owner into a target ellipsoidal
// height; inverse does the opposite. A ballpark path to the frame is still
// used: a geoid on the wrong ellipsoid is off by tens of metres. ok is false
// when there is no path at all; the caller then applies t on the target's
// heights and marks the result ballpark.
func applyInFrame(t Transformation, inverse bool, lon, lat, h float64, ctx pathContext) (float64, Accuracy, bool, error) {
	x, err := LoadDatum(t.Target.Name)
	if err != nil {
		return 0, Accuracy{}, false, nil
	}

	f, err := LoadDatum(t.Frame)
	if err != nil {
		return 0, Accuracy{}, false, nil
	}

	if inverse {
		lonF, latF, hF, acc, err := transformPath(x, f, lon, lat, h, ctx)
		if err != nil {
			return 0, Accuracy{}, false, nil
		}

		_, _, height, err := t.Operation.FromTarget(f.Spheroid, f.Spheroid, lonF, latF, hF)

		return height, acc, err == nil, err
	}

	lonF, latF, _, acc, err := transformPath(x, f, lon, lat, 0, ctx)
	if err != nil {
		return 0, Accuracy{}, false, nil
	}

	_, _, hF, err := t.Operation.ToTarget(f.Spheroid, f.Spheroid, lonF, latF, h)
	if err != nil {
		return 0, Accuracy{}, false, err
	}

	_, _, hX, back, err := transformPath(f, x, lonF, latF, hF, ctx)
	if err != nil {
		return 0, Accuracy{}, false, nil
	}

	return hX, acc.cover(back), true, nil
}

// heightAcross returns the ellipsoidal height in dst for a point in src from
// the best path without horizontal-only operations, and the accuracy of that
// path. A grid shift such as NTv2 moves lon and lat but keeps the height on
// the source ellipsoid, which can be tens of metres off on the target
// ellipsoid. ok is false when no such path exists.
func heightAcross(src, dst string, lon, lat, h float64, ctx pathContext) (float64, Accuracy, bool) {
	from, err := LoadDatum(src)
	if err != nil {
		return 0, Accuracy{}, false
	}

	to, err := LoadDatum(dst)
	if err != nil {
		return 0, Accuracy{}, false
	}

	ctx.only3D = true

	_, _, h, acc, err := transformPath(from, to, lon, lat, h, ctx)

	return h, acc, err == nil
}

func differentEllipsoid(src, dst string) bool {
	a, errA := LoadDatum(src)
	b, errB := LoadDatum(dst)
	if errA != nil || errB != nil {
		return true
	}

	return a.Spheroid.A != b.Spheroid.A || a.Spheroid.Fi != b.Spheroid.Fi
}

// transformPath transforms along the best path from→to. When an edge fails,
// for example because a grid is missing, it is excluded and the search runs
// again.
func transformPath(from, to Datum, lon, lat, h float64, ctx pathContext) (float64, float64, float64, Accuracy, error) {
	excluded := make(map[edgeKey]bool)
	var lastErr error

	for {
		path, err := findBestPath(from, to, lon, lat, excluded, ctx)
		if err != nil {
			if lastErr != nil {
				return 0, 0, 0, Accuracy{}, lastErr
			}
			return 0, 0, 0, Accuracy{}, err
		}

		outLon, outLat, outH, acc, failed, err := applyPath(path, lon, lat, h, excluded, ctx)
		if err == nil {
			return outLon, outLat, outH, acc, nil
		}

		lastErr = err
		grew := false
		for _, k := range failed {
			if !excluded[k] {
				excluded[k] = true
				grew = true
			}
		}

		if !grew {
			return 0, 0, 0, Accuracy{}, lastErr
		}
	}
}

// applyHop returns the accuracy of the operation it applied. The identity hop
// to a datum without published operations is a ballpark transformation.
func applyHop(fromName, toName string, lon, lat, h float64, excluded map[edgeKey]bool, ctx pathContext) (float64, float64, float64, Accuracy, []edgeKey, error) {
	from, err := LoadDatum(fromName)
	if err != nil {
		return 0, 0, 0, Accuracy{}, nil, err
	}
	toDatum, toErr := LoadDatum(toName)

	cands := edgesBetween(fromName, toName, lon, lat, excluded, ctx)
	if len(cands) == 0 {
		if toErr == nil && identityHopAllowed(from, toDatum, fromName, toName) {
			return lon, lat, h, Accuracy{Ballpark: true}, nil, nil
		}
		return 0, 0, 0, Accuracy{}, nil, UnsupportedError{
			Err: fmt.Errorf("no transformation from %s to %s", fromName, toName),
		}
	}

	var lastErr error
	tried := make([]edgeKey, 0, len(cands))
	for _, e := range cands {
		tried = append(tried, e.key)
		outLon, outLat, outH, acc, err := applyEdge(e, lon, lat, h, ctx)
		if err != nil {
			lastErr = err
			continue
		}
		return outLon, outLat, outH, acc, tried, nil
	}
	if lastErr == nil {
		lastErr = UnsupportedError{Err: errors.New("no valid transformation found")}
	}
	return 0, 0, 0, Accuracy{}, tried, lastErr
}

func identityHopAllowed(from, to Datum, fromName, toName string) bool {
	fromEq := fromName == "wgs84" || isHubEquivalent(from)
	toEq := toName == "wgs84" || isHubEquivalent(to)
	return fromEq && toEq
}

func applyPath(nodes []string, lon, lat, h float64, excluded map[edgeKey]bool, ctx pathContext) (float64, float64, float64, Accuracy, []edgeKey, error) {
	var (
		acc    Accuracy
		failed []edgeKey
	)

	for i := 0; i < len(nodes)-1; i++ {
		var (
			hop   Accuracy
			tried []edgeKey
			err   error
		)

		lon, lat, h, hop, tried, err = applyHop(nodes[i], nodes[i+1], lon, lat, h, excluded, ctx)

		failed = append(failed, tried...)
		if err != nil {
			return 0, 0, 0, Accuracy{}, failed, err
		}
		acc.Metres += hop.Metres
		acc.Ballpark = acc.Ballpark || hop.Ballpark
	}

	return lon, lat, h, acc, nil, nil
}
