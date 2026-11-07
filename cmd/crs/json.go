package main

import (
	"encoding/json"
	"io"
)

func writeJSON(v any, pretty bool, stdout io.Writer) error {
	var (
		buf []byte
		err error
	)
	if pretty {
		buf, err = json.MarshalIndent(v, "", "  ")
	} else {
		buf, err = json.Marshal(v)
	}
	if err != nil {
		return err
	}
	return writef(stdout, "%s\n", buf)
}
