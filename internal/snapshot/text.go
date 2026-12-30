package snapshot

import (
	"encoding/xml"
	"errors"
	"io"
	"strings"
)

// Text compares rendered WXML text nodes, not attributes or input placeholders.
func Text(raw, want string) (bool, error) {
	if len(raw) == 0 || len(raw) > 2<<20 {
		return false, errors.New("empty or oversized WXML")
	}
	d := xml.NewDecoder(strings.NewReader(componentTag.ReplaceAllString(raw, "<${1}component${2}")))
	d.Strict = false
	var b strings.Builder
	root := false
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return false, err
		}
		switch v := tok.(type) {
		case xml.StartElement:
			root = true
		case xml.CharData:
			b.Write(v)
		}
	}
	if !root {
		return false, errors.New("missing WXML root")
	}
	return strings.Join(strings.Fields(b.String()), " ") == strings.Join(strings.Fields(want), " "), nil
}
