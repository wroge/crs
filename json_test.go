package crs

import (
	"encoding/json"
	"testing"
)

func TestJSONRestoresPublishedRotation(t *testing.T) {
	raw, err := json.Marshal(CoordinateFrameFullMatrix{Tx: 4, Rx: 1, Ry: -2, Rz: 3})
	if err != nil {
		t.Fatal(err)
	}
	doc := decodeJSON(t, raw)
	if doc["type"] != "coordinate_frame_full_matrix" || doc["tx"] != 4.0 || doc["rx"] != -1.0 || doc["ry"] != 2.0 || doc["rz"] != -3.0 {
		t.Fatalf("coordinate frame %s", raw)
	}

	raw, err = json.Marshal(MolodenskyBadekas{Rx: 1, Px: 5})
	if err != nil {
		t.Fatal(err)
	}
	doc = decodeJSON(t, raw)
	if doc["type"] != "molodensky_badekas" || doc["rx"] != -1.0 || doc["px"] != 5.0 {
		t.Fatalf("molodensky %s", raw)
	}
}

func decodeJSON(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}
