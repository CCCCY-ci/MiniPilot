// Package snapshot extracts bounded, comparable page observations from WXML.
package snapshot

import (
	"encoding/xml"
	"errors"
	"io"
	"regexp"
	"strings"
)

const MaxNodes = 4096

type Node struct {
	Ref      string `json:"ref,omitempty"`
	Role     string `json:"role"`
	Label    string `json:"label,omitempty"`
	Selector string `json:"selector,omitempty"`
	Disabled bool   `json:"disabled,omitempty"`
	Checked  bool   `json:"checked,omitempty"`
	Hidden   bool   `json:"hidden,omitempty"`
}

// DevTools emits component paths as XML tag names, including slashes.
var componentTag = regexp.MustCompile(`<(/?)[a-zA-Z0-9_.-]+(?:/[a-zA-Z0-9_.-]+)+([\s>])`)
var simpleID = regexp.MustCompile("^[a-zA-Z_][a-zA-Z0-9_-]*$")

func Parse(wxml string) ([]Node, error) {
	if len(wxml) > 2<<20 {
		return nil, errors.New("WXML exceeds 2 MiB")
	}
	wxml = componentTag.ReplaceAllString(wxml, "<${1}component${2}")
	d := xml.NewDecoder(strings.NewReader(wxml))
	d.Strict = false
	var nodes []Node
	var stack []int
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if len(nodes) >= MaxNodes || len(stack) > 128 {
				return nil, errors.New("snapshot too large")
			}
			n := Node{Role: t.Name.Local}
			if len(stack) > 0 {
				n.Hidden = nodes[stack[len(stack)-1]].Hidden
			}
			for _, a := range t.Attr {
				on := a.Value != "false" && a.Value != "0"
				switch a.Name.Local {
				case "id":
					if simpleID.MatchString(a.Value) {
						n.Selector = "#" + a.Value
					}
				case "aria-label":
					n.Label = a.Value
				case "placeholder", "alt":
					if n.Label == "" {
						n.Label = a.Value
					}
				case "disabled":
					n.Disabled = on
				case "checked":
					n.Checked = on
				case "hidden":
					n.Hidden = n.Hidden || on
				}
			}
			stack = append(stack, len(nodes))
			nodes = append(nodes, n)
		case xml.CharData:
			if len(stack) > 0 {
				i := stack[len(stack)-1]
				if len(nodes[i].Label) < 512 {
					nodes[i].Label += string(t)
				}
			}
		case xml.EndElement:
			if len(stack) == 0 {
				return nil, errors.New("unexpected closing tag")
			}
			i := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			label := strings.Join(strings.Fields(nodes[i].Label), " ")
			// A card button can wrap several views around its title.
			if nodes[i].Role == "button" && label == "" {
				for _, child := range nodes[i+1:] {
					if !child.Hidden && child.Role == "text" && child.Label != "" {
						label = child.Label
						break
					}
				}
			}
			if len(label) > 320 {
				r := []rune(label)
				label = string(r[:min(160, len(r))]) + "…"
			}
			nodes[i].Label = label
			if len(stack) > 0 {
				p := &nodes[stack[len(stack)-1]]
				if p.Role == "button" && !nodes[i].Hidden && strings.TrimSpace(p.Label) == "" {
					p.Label = label
				}
			}
		}
	}
	if len(nodes) == 0 || len(stack) != 0 {
		return nil, errors.New("empty or incomplete WXML")
	}
	return nodes, nil
}
