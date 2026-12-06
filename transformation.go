package crs

import (
	"encoding/json"
	"fmt"
	"strconv"
)

type Operation interface {
	ToTarget(source, target Spheroid, lon, lat, h float64) (float64, float64, float64, error)
	FromTarget(source, target Spheroid, lon0, lat0, h0 float64) (float64, float64, float64, error)
}

type Transformation struct {
	Name string `json:"name,omitempty"`
	// EPSG is the operation code, for example 15869 for "DHDN to WGS 84 (3)".
	// Zero means EPSG published no single code for this hop. A ballpark hop has none.
	EPSG     int     `json:"epsg,omitempty"`
	Target   *Datum  `json:"target"`
	Accuracy float64 `json:"accuracy"`
	// Ballpark marks a stand-in without a published transformation, such as
	// PROJ's prime meridian shift to WGS 84. Accuracy is then only a path cost.
	Ballpark bool `json:"ballpark,omitempty"`
	// Frame names the geodetic datum whose ellipsoidal heights a vertical
	// operation is defined on, when that is not the target. A compound datum
	// such as DB_REF + GNTRANS2016 uses a geoid published for ETRS89.
	Frame       string      `json:"frame,omitempty"`
	BoundingBox BoundingBox `json:"bbox"`
	Operation   Operation   `json:"operation"`
}

func (t Transformation) requireTarget() error {
	if t.Target == nil || t.Target.Name == "" {
		return UnsupportedError{
			Err: fmt.Errorf("no target"),
		}
	}

	return nil
}

// String uses the datum file order. The parser starts a transformation at
// accuracy=, so every other key must follow it.
func (t Transformation) String() string {
	b := build("").add("accuracy", formatFloat(t.Accuracy)).add("bbox", t.BoundingBox)
	if t.EPSG != 0 {
		b = b.add("epsg", strconv.Itoa(t.EPSG))
	}
	if t.Ballpark {
		b = b.add("ballpark", "true")
	}
	if t.Name != "" {
		b = b.add("name", quoteToken(t.Name))
	}
	if t.Target != nil {
		b = b.add("target", t.Target.Name)
	}
	if t.Frame != "" {
		b = b.add("frame", t.Frame)
	}
	return b.add("operation", t.Operation).String()
}

// MarshalJSON encodes one hop. Target is the datum name, not the datum value,
// so encoding does not follow the datum graph.
func (t Transformation) MarshalJSON() ([]byte, error) {
	target := ""
	if t.Target != nil {
		target = t.Target.Name
	}
	return json.Marshal(struct {
		Name        string      `json:"name,omitempty"`
		EPSG        int         `json:"epsg,omitempty"`
		Target      string      `json:"target"`
		Accuracy    float64     `json:"accuracy"`
		Ballpark    bool        `json:"ballpark,omitempty"`
		Frame       string      `json:"frame,omitempty"`
		BoundingBox BoundingBox `json:"bbox"`
		Operation   Operation   `json:"operation"`
	}{
		Name:        t.Name,
		EPSG:        t.EPSG,
		Target:      target,
		Accuracy:    t.Accuracy,
		Ballpark:    t.Ballpark,
		Frame:       t.Frame,
		BoundingBox: t.BoundingBox,
		Operation:   t.Operation,
	})
}

func (t Transformation) ToWGS84(source Spheroid, lon, lat, h float64) (float64, float64, float64, error) {
	return t.toWGS84Visited(source, lon, lat, h, nil, 0)
}

// toWGS84Visited applies this hop toward WGS 84. greenwichLon is lon expressed east
// of Greenwich for area-of-use checks; lon itself may be relative to a local PM.
func (t Transformation) toWGS84Visited(source Spheroid, lon, lat, h float64, visited map[string]bool, greenwichLon float64) (float64, float64, float64, error) {
	if err := t.requireTarget(); err != nil {
		return 0, 0, 0, err
	}

	if !t.BoundingBox.Contains(greenwichLon, lat) {
		return 0, 0, 0, OutOfBoundsError{
			Err: fmt.Errorf("[%f,%f]: %s", greenwichLon, lat, t.BoundingBox),
		}
	}

	lon, lat, h, err := t.Operation.ToTarget(source, t.Target.Spheroid, lon, lat, h)
	if err != nil {
		return 0, 0, 0, err
	}

	return t.Target.toWGS84Visited(lon, lat, h, visited)
}

func (t Transformation) ToDatum(source Spheroid, lon, lat, h float64) (float64, float64, float64, error) {
	if err := t.requireTarget(); err != nil {
		return 0, 0, 0, err
	}

	return t.Operation.ToTarget(source, t.Target.Spheroid, lon, lat, h)
}

func (t Transformation) FromDatum(owner Spheroid, lon, lat, h float64) (float64, float64, float64, error) {
	if err := t.requireTarget(); err != nil {
		return 0, 0, 0, err
	}

	return t.Operation.FromTarget(t.Target.Spheroid, owner, lon, lat, h)
}

func (t Transformation) FromWGS84(source Spheroid, lon0, lat0, h0 float64) (float64, float64, float64, error) {
	return t.fromWGS84Visited(source, lon0, lat0, h0, nil)
}

func (t Transformation) fromWGS84Visited(source Spheroid, lon0, lat0, h0 float64, visited map[string]bool) (float64, float64, float64, error) {
	if err := t.requireTarget(); err != nil {
		return 0, 0, 0, err
	}

	if !t.BoundingBox.Contains(lon0, lat0) {
		return 0, 0, 0, OutOfBoundsError{
			Err: fmt.Errorf("[%f,%f]: %s", lon0, lat0, t.BoundingBox),
		}
	}

	lon0, lat0, h0, err := t.Target.fromWGS84Visited(lon0, lat0, h0, visited)
	if err != nil {
		return 0, 0, 0, err
	}

	return t.Operation.FromTarget(t.Target.Spheroid, source, lon0, lat0, h0)
}
