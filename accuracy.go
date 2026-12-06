package crs

import (
	"errors"
	"fmt"
	"strconv"
)

// Accuracy describes the datum operations a transformation applied to one point.
type Accuracy struct {
	// Metres sums the published accuracies of the applied operations. An
	// operation that publishes none counts as 999 m.
	Metres float64 `json:"metres"`
	// Ballpark reports a hop without a published transformation, where the
	// datums are treated as identical. The result can be off by hundreds of
	// metres, and Metres does not include that hop.
	Ballpark bool `json:"ballpark"`
}

func (a Accuracy) String() string {
	s := strconv.FormatFloat(a.Metres, 'f', -1, 64) + " m"
	if a.Ballpark {
		s += " (ballpark)"
	}

	return s
}

func (a Accuracy) add(t Transformation) Accuracy {
	if t.Ballpark {
		a.Ballpark = true
	} else {
		a.Metres += t.Accuracy
	}

	return a
}

// plus adds a further path that was applied to the same point.
func (a Accuracy) plus(b Accuracy) Accuracy {
	a.Metres += b.Metres
	if b.Ballpark {
		a.Ballpark = true
	}

	return a
}

// cover keeps the less precise of two descriptions of one frame tie.
// A round trip uses a transformation and its inverse, so summing both would
// count that tie twice.
func (a Accuracy) cover(b Accuracy) Accuracy {
	if b.Metres > a.Metres {
		a.Metres = b.Metres
	}
	if b.Ballpark {
		a.Ballpark = true
	}

	return a
}

// ErrBallpark is returned by AccuracyFunc.Strict for a ballpark result.
var ErrBallpark = errors.New("ballpark transformation: no published datum operation")

// AccuracyFunc is a TransformFunc that also reports the accuracy of each point.
type AccuracyFunc func(float64, float64, float64) (float64, float64, float64, Accuracy, error)

func (f AccuracyFunc) Round(dec int) AccuracyFunc {
	return func(a, b, c float64) (float64, float64, float64, Accuracy, error) {
		a, b, c, acc, err := f(a, b, c)

		return round(a, dec), round(b, dec), round(c, dec), acc, err
	}
}

// Func drops the accuracy.
func (f AccuracyFunc) Func() TransformFunc {
	return func(a, b, c float64) (float64, float64, float64, error) {
		a, b, c, _, err := f(a, b, c)

		return a, b, c, err
	}
}

// Strict drops the accuracy and fails with ErrBallpark where a point needs a
// hop without a published transformation.
func (f AccuracyFunc) Strict() TransformFunc {
	return func(a, b, c float64) (float64, float64, float64, error) {
		a, b, c, acc, err := f(a, b, c)
		if err != nil {
			return 0, 0, 0, err
		}
		if acc.Ballpark {
			return 0, 0, 0, fmt.Errorf("%w (%s)", ErrBallpark, acc)
		}

		return a, b, c, nil
	}
}

// TransformWithAccuracy is Transform that also reports the accuracy of each point.
func TransformWithAccuracy[F, T Definition](from F, to T) (AccuracyFunc, error) {
	fromCRS, err := Load(from)
	if err != nil {
		return nil, err
	}

	toCRS, err := Load(to)
	if err != nil {
		return nil, err
	}

	return fromCRS.TransformToWithAccuracy(toCRS)
}
