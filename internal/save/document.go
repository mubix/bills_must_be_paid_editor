// Package save preserves JSON bytes and permits only explicitly described edits.
package save

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

const MaxFile = 8 << 20 // Editor resource limit, not a game limit.
type Span struct{ Start, End int }
type Document struct {
	Raw        []byte
	Values     map[string]Span
	Containers map[string]Span
}
type parser struct {
	b          []byte
	i          int
	values     map[string]Span
	containers map[string]Span
}

func Parse(b []byte) (*Document, error) {
	if len(b) > MaxFile || !utf8.Valid(b) || !json.Valid(b) {
		return nil, errors.New("unsupported data: expected UTF-8 JSON of at most 8 MiB")
	}
	p := parser{b: b, values: map[string]Span{}, containers: map[string]Span{}}
	if err := p.value("", 0); err != nil {
		return nil, err
	}
	return &Document{Raw: bytes.Clone(b), Values: p.values, Containers: p.containers}, nil
}
func (p *parser) space() {
	for p.i < len(p.b) && strings.ContainsRune(" \t\r\n", rune(p.b[p.i])) {
		p.i++
	}
}
func (p *parser) quoted() string {
	start := p.i
	p.i++
	for p.i < len(p.b) {
		c := p.b[p.i]
		p.i++
		if c == '\\' {
			p.i++
		} else if c == '"' {
			break
		}
	}
	var s string
	_ = json.Unmarshal(p.b[start:p.i], &s)
	return s
}
func pointer(s string) string { return strings.ReplaceAll(strings.ReplaceAll(s, "~", "~0"), "/", "~1") }
func (p *parser) value(path string, depth int) error {
	if depth > 64 {
		return errors.New("JSON nesting exceeds the editor's safety limit")
	}
	p.space()
	start := p.i
	switch p.b[p.i] {
	case '{':
		p.i++
		p.space()
		seen := map[string]bool{}
		for p.b[p.i] != '}' {
			key := p.quoted()
			if seen[key] {
				return fmt.Errorf("ambiguous duplicate key at %s", path)
			}
			seen[key] = true
			p.space()
			p.i++
			if err := p.value(path+"/"+pointer(key), depth+1); err != nil {
				return err
			}
			p.space()
			if p.b[p.i] != ',' {
				break
			}
			p.i++
			p.space()
		}
		p.i++
	case '[':
		p.i++
		p.space()
		n := 0
		for p.b[p.i] != ']' {
			if err := p.value(path+"/"+strconv.Itoa(n), depth+1); err != nil {
				return err
			}
			n++
			p.space()
			if p.b[p.i] != ',' {
				break
			}
			p.i++
			p.space()
		}
		p.i++
	case '"':
		p.quoted()
		p.values[path] = Span{start, p.i}
	default:
		for p.i < len(p.b) && !strings.ContainsRune(" \t\r\n,]}", rune(p.b[p.i])) {
			p.i++
		}
		p.values[path] = Span{start, p.i}
	}
	if p.b[start] == '[' || p.b[start] == '{' {
		p.containers[path] = Span{start, p.i}
	}
	return nil
}
func (d *Document) Get(path string) string {
	s, ok := d.Values[path]
	if !ok {
		return ""
	}
	return string(d.Raw[s.Start:s.End])
}

type Field struct {
	Effect  string        `json:"effect,omitempty"`
	King    bool          `json:"king,omitempty"`
	ID      string        `json:"id"`
	Name    string        `json:"name"`
	Section string        `json:"section"`
	Kind    string        `json:"kind"`
	Hint    string        `json:"hint"`
	Min     string        `json:"min,omitempty"`
	Max     string        `json:"max,omitempty"`
	Options []Option      `json:"options,omitempty"`
	All     []Requirement `json:"all,omitempty"`
	Any     []Requirement `json:"any,omitempty"`
	Depth   int           `json:"depth,omitempty"`
}
type Option struct {
	Value    string `json:"value"`
	Label    string `json:"label"`
	Disabled bool   `json:"disabled,omitempty"`
	Reason   string `json:"reason,omitempty"`
}
type Change struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Before string `json:"before"`
	After  string `json:"after"`
}
type Schema struct {
	Fields []Field
	Check  func(*Document, map[string]string) error
}

func (s Schema) Apply(d *Document, edits map[string]string) ([]byte, []Change, error) {
	fields := map[string]Field{}
	for _, f := range s.Fields {
		fields[f.ID] = f
	}
	changes := []Change{}
	for id, after := range edits {
		f, ok := fields[id]
		if !ok {
			return nil, nil, fmt.Errorf("field %s is not approved for editing", id)
		}
		before := d.Get(id)
		if before == "" {
			return nil, nil, fmt.Errorf("%s is missing; the editor cannot create it", f.Name)
		}
		if after == before {
			continue
		}
		if err := validate(f, before, after); err != nil {
			return nil, nil, err
		}
		changes = append(changes, Change{id, f.Name, before, after})
	}
	sort.Slice(changes, func(i, j int) bool { return d.Values[changes[i].ID].Start < d.Values[changes[j].ID].Start })
	var out bytes.Buffer
	prev := 0
	for _, c := range changes {
		p := d.Values[c.ID]
		out.Write(d.Raw[prev:p.Start])
		out.WriteString(c.After)
		prev = p.End
	}
	out.Write(d.Raw[prev:])
	result, err := Parse(out.Bytes())
	if err != nil {
		return nil, nil, err
	}
	if len(changes) > 0 && s.Check != nil {
		if err = s.Check(result, edits); err != nil {
			return nil, nil, err
		}
	}
	return out.Bytes(), changes, nil
}
func validate(f Field, before, after string) error {
	bad := func() error { return fmt.Errorf("%s: use the displayed type and allowed range", f.Name) }
	if len(after) > 128 || strings.TrimSpace(after) != after || !json.Valid([]byte(after)) {
		return bad()
	}
	switch f.Kind {
	case "switch":
		if (before != "true" && before != "false") || (after != "true" && after != "false") {
			return bad()
		}
	case "bigint":
		var b, a string
		if json.Unmarshal([]byte(before), &b) != nil || json.Unmarshal([]byte(after), &a) != nil || !unsignedInteger.MatchString(a) {
			return bad()
		}
	case "number", "integer", "slider", "enum":
		if f.Kind == "enum" {
			found := false
			for _, o := range f.Options {
				if after == o.Value && !o.Disabled {
					found = true
				}
			}
			if !found {
				return bad()
			}
			if (before[0] == '"') != (after[0] == '"') {
				return bad()
			}
			return nil
		}
		if before[0] == '"' || after[0] == '"' {
			return bad()
		}
		a, ok := safeNumber(after)
		if !ok {
			return bad()
		}
		if _, ok = safeNumber(before); !ok {
			return bad()
		}
		if (f.Kind == "slider" || f.Kind == "integer") && (!a.IsInt() || strings.ContainsAny(after, ".eE")) {
			return bad()
		}
		for _, v := range []struct {
			s   string
			low bool
		}{{f.Min, true}, {f.Max, false}} {
			if v.s != "" {
				bound, _ := new(big.Rat).SetString(v.s)
				cmp := a.Cmp(bound)
				if (v.low && cmp < 0) || (!v.low && cmp > 0) {
					return bad()
				}
			}
		}
	default:
		return errors.New("unsupported control type")
	}
	return nil
}

func safeNumber(s string) (*big.Rat, bool) {
	if len(s) > 4096 {
		return nil, false
	}
	if i := strings.IndexAny(s, "eE"); i >= 0 {
		exp, e := strconv.Atoi(s[i+1:])
		if e != nil || exp > 1000 || exp < -1000 {
			return nil, false
		}
	}
	return new(big.Rat).SetString(s)
}

// PracticeSchema is an editor-owned format. It is NEVER a game format adapter.
func PracticeSchema() Schema {
	return Schema{Fields: []Field{
		{ID: "/practice/credits", Name: "Practice balance", Section: "Balance", Kind: "number", Min: "0", Hint: "Fictional units. This is not a verified game currency field."},
		{ID: "/practice/strength", Name: "Practice strength", Section: "Workshop", Kind: "slider", Min: "0", Max: "10", Hint: "Practice range: 0–10."},
		{ID: "/practice/steelOwned", Name: "Steel tool owned", Section: "Workshop", Kind: "switch", Hint: "Practice dependency: own the steel tool before equipping it."},
		{ID: "/practice/tool", Name: "Practice tool", Section: "Workshop", Kind: "enum", Hint: "These are fictional tool IDs, not game IDs.", Options: []Option{{Value: `"wood"`, Label: "Wood"}, {Value: `"steel"`, Label: "Steel"}}},
		{ID: "/practice/mode", Name: "Practice pace", Section: "Preferences", Kind: "enum", Hint: "Three states stored as numbers, preserved as numbers.", Options: []Option{{Value: "0", Label: "Unhurried"}, {Value: "1", Label: "Steady"}, {Value: "2", Label: "Brisk"}}},
	}, Check: func(d *Document, edits map[string]string) error {
		_, tool := edits["/practice/tool"]
		_, owned := edits["/practice/steelOwned"]
		if (tool || owned) && d.Get("/practice/tool") == `"steel"` && d.Get("/practice/steelOwned") != "true" {
			return errors.New("own the steel tool before equipping it; change both together")
		}
		return nil
	}}
}
