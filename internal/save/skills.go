package save

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

type Requirement struct {
	ID    string `json:"id"`
	Level int    `json:"level"`
}
type Skill struct {
	ID       string        `json:"id"`
	Name     string        `json:"name"`
	Max      int           `json:"max"`
	Type     int           `json:"type"`
	Group    int           `json:"group"`
	All      []Requirement `json:"all"`
	Any      []Requirement `json:"any"`
	Editable bool          `json:"editable"`
}

//go:embed skills.json
var skillsJSON []byte
var skillsCatalog = func() []Skill {
	var v []Skill
	if e := json.Unmarshal(skillsJSON, &v); e != nil {
		panic(e)
	}
	return v
}()

type skillValue struct{ Value, Path string }

func skillName(id string) string {
	for _, s := range skillsCatalog {
		if s.ID == id {
			return s.Name
		}
	}
	return id
}
func skillState(d *Document) (map[string]skillValue, error) {
	result := map[string]skillValue{}
	var nodes []json.RawMessage
	if e := json.Unmarshal(object(d, "")["skillTreeNodes"], &nodes); e != nil || nodes == nil {
		return result, errors.New("skill tree must be an array")
	}
	for i := range nodes {
		path := "/skillTreeNodes/" + strconv.Itoa(i)
		var id string
		if json.Unmarshal([]byte(d.Get(path+"/id")), &id) != nil || id == "" {
			return result, errors.New("skill entry has no valid ID")
		}
		if _, exists := result[id]; exists {
			return result, errors.New("duplicate skill ID; resolve this save in the game before editing")
		}
		level := d.Get(path + "/level")
		if _, e := strconv.ParseInt(level, 10, 32); e != nil {
			return result, errors.New("skill level must be a serialized 32-bit integer")
		}
		result[id] = skillValue{level, path + "/level"}
	}
	return result, nil
}
func meets(s Skill, levels map[string]skillValue) bool {
	pass := func(r Requirement) bool { n, _ := strconv.Atoi(levels[r.ID].Value); return n >= r.Level }
	for _, r := range s.All {
		if !pass(r) {
			return false
		}
	}
	if len(s.Any) == 0 {
		return true
	}
	for _, r := range s.Any {
		if pass(r) {
			return true
		}
	}
	return false
}
func gameCoreApply(d *Document, edits map[string]string, mode ...bool) ([]byte, []Change, error) {
	scalar := map[string]string{}
	skillEdits := map[string]string{}
	catalog := map[string]Skill{}
	for _, s := range skillsCatalog {
		catalog[s.ID] = s
	}
	for id, v := range edits {
		if strings.HasPrefix(id, "/skills/") {
			key := strings.TrimPrefix(id, "/skills/")
			s, ok := catalog[key]
			if !ok || !s.Editable {
				return nil, nil, errors.New("this upgrade has unverified progression dependencies and is read-only")
			}
			if v != "0" && v != "1" {
				return nil, nil, errors.New("upgrade levels must be numeric 0 or 1")
			}
			if v == "1" && s.Group == 1 && !hasKing(d) && !dangerous(mode) {
				return nil, nil, errors.New("King upgrades require at least one King Piggy card in your proposed hand")
			}
			skillEdits[key] = v
		} else {
			scalar[id] = v
		}
	}
	raw, changes, e := gameScalarApply(d, scalar, mode...)
	if e != nil {
		return nil, nil, e
	}
	if len(skillEdits) == 0 {
		return raw, changes, nil
	}
	current, e := skillState(d)
	if e != nil {
		return nil, nil, e
	}
	proposed := map[string]skillValue{}
	for id, v := range current {
		proposed[id] = v
	}
	for id, v := range skillEdits {
		old := proposed[id]
		old.Value = v
		proposed[id] = old
	}
	for _, s := range skillsCatalog {
		v, _ := strconv.Atoi(proposed[s.ID].Value)
		_, touched := skillEdits[s.ID]
		if !dangerous(mode) && v > 0 && !meets(s, proposed) && (touched || meets(s, current)) {
			return nil, nil, fmt.Errorf("%s requires its prerequisite upgrades; include those changes in the same review", s.Name)
		}
	}
	for id, v := range skillEdits {
		old, _ := strconv.Atoi(current[id].Value)
		if v == "0" && old > 0 && !dangerous(mode) {
			for saved := range current {
				if _, known := catalog[saved]; !known {
					return nil, nil, errors.New("cannot remove upgrades while unrecognized skill IDs are present; their dependencies are unknown")
				}
			}
		}
	}
	doc, e := Parse(raw)
	if e != nil {
		return nil, nil, e
	}
	patch := Schema{}
	patchEdits := map[string]string{}
	add := []string{}
	ids := []string{}
	for id := range skillEdits {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		v := skillEdits[id]
		old := current[id]
		before := old.Value
		if before == "" {
			before = "0"
		}
		if before == v {
			continue
		}
		changes = append(changes, Change{"/skills/" + id, skillName(id), before, v})
		if old.Path != "" {
			patch.Fields = append(patch.Fields, Field{ID: old.Path, Name: skillName(id), Kind: "integer", Min: "0", Max: "1"})
			patchEdits[old.Path] = v
		} else if v == "1" {
			key, _ := json.Marshal(id)
			add = append(add, `{"id":`+string(key)+`,"level":1}`)
		}
	}
	raw, _, e = patch.Apply(doc, patchEdits)
	if e != nil {
		return nil, nil, e
	}
	if len(add) > 0 {
		doc, e = Parse(raw)
		if e != nil {
			return nil, nil, e
		}
		span, ok := doc.Containers["/skillTreeNodes"]
		if !ok {
			return nil, nil, errors.New("missing skill array")
		}
		separator := ""
		if len(current) > 0 {
			separator = ","
		}
		var out bytes.Buffer
		out.Write(raw[:span.End-1])
		out.WriteString(separator + strings.Join(add, ","))
		out.Write(raw[span.End-1:])
		raw = out.Bytes()
	}
	if _, e = Parse(raw); e != nil {
		return nil, nil, e
	}
	return raw, changes, nil
}
