package crs

import (
	"encoding/json"
	"strings"
	"testing"
)

type plainOperation struct{}

func (plainOperation) ToTarget(Spheroid, Spheroid, float64, float64, float64) (float64, float64, float64, error) {
	return 0, 0, 0, nil
}

func (plainOperation) FromTarget(Spheroid, Spheroid, float64, float64, float64) (float64, float64, float64, error) {
	return 0, 0, 0, nil
}

func TestJSONRejectsOperationWithoutMarshaler(t *testing.T) {
	_, err := json.Marshal(Transformation{
		Target:    &Datum{Name: "wgs84"},
		Operation: plainOperation{},
	})
	if err == nil || !strings.Contains(err.Error(), "plainOperation") || !strings.Contains(err.Error(), "json.Marshaler") {
		t.Fatalf("err %v", err)
	}
}
