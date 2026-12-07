package save

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

type orderedSkill struct {
	Skill
	Depth int
}

// A topological display order: every prerequisite precedes its dependents.
func orderedSkills() []orderedSkill {
	byID := map[string]Skill{}
	for _, s := range skillsCatalog {
		byID[s.ID] = s
	}
	depths := map[string]int{}
	visiting := map[string]bool{}
	var depth func(string) int
	depth = func(id string) int {
		if n, ok := depths[id]; ok {
			return n
		}
		if visiting[id] {
			panic("cyclic skill catalog")
		}
		visiting[id] = true
		n := 0
		s := byID[id]
		for _, r := range append(append([]Requirement{}, s.All...), s.Any...) {
			if _, ok := byID[r.ID]; !ok {
				panic("missing prerequisite in skill catalog")
			}
			if d := depth(r.ID) + 1; d > n {
				n = d
			}
		}
		visiting[id] = false
		depths[id] = n
		return n
	}
	result := []orderedSkill{}
	for _, s := range skillsCatalog {
		if s.Editable {
			result = append(result, orderedSkill{s, depth(s.ID)})
		}
	}
	sort.Slice(result, func(i, j int) bool {
		a, b := result[i], result[j]
		if a.Group != b.Group {
			return a.Group < b.Group
		}
		if a.Depth != b.Depth {
			return a.Depth < b.Depth
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return a.ID < b.ID
	})
	return result
}

type UpgradePlan struct {
	Edits    map[string]string `json:"edits"`
	Affected int               `json:"affected"`
}

// PlanUpgrades changes a draft only. GameApply remains the authority for all writes.
func PlanUpgrades(d *Document, draft map[string]string, action, node string, mode ...bool) (UpgradePlan, error) {
	if e := GameCompatible(d); e != nil {
		return UpgradePlan{}, e
	}
	cardDraft := map[string]string{}
	for id, v := range draft {
		if strings.HasPrefix(id, "/cards/") {
			cardDraft[id] = v
		}
	}
	context := d
	if len(cardDraft) > 0 {
		raw, _, e := applyCollections(d, cardDraft, mode...)
		if e != nil {
			return UpgradePlan{}, e
		}
		context, e = Parse(raw)
		if e != nil {
			return UpgradePlan{}, e
		}
	}
	king := hasKing(context)
	current, e := skillState(d)
	if e != nil {
		return UpgradePlan{}, e
	}
	catalog := map[string]Skill{}
	for _, s := range skillsCatalog {
		catalog[s.ID] = s
	}
	planned := map[string]string{}
	levels := map[string]skillValue{}
	for id, v := range current {
		levels[id] = v
	}
	for id, v := range draft {
		planned[id] = v
		if strings.HasPrefix(id, "/skills/") {
			key := strings.TrimPrefix(id, "/skills/")
			s, ok := catalog[key]
			if !ok || !s.Editable || (v != "0" && v != "1") {
				return UpgradePlan{}, errors.New("unapproved upgrade draft")
			}
			levels[key] = skillValue{Value: v}
		}
	}
	before := map[string]string{}
	for _, s := range orderedSkills() {
		v := levels[s.ID].Value
		if v == "" {
			v = "0"
		}
		before[s.ID] = v
	}
	if action != "all" && action != "none" && action != "king-none" {
		s, ok := catalog[node]
		if !ok || !s.Editable {
			return UpgradePlan{}, errors.New("choose a supported upgrade")
		}
	}
	set := func(id, v string) { levels[id] = skillValue{Value: v} }
	visiting := map[string]bool{}
	var enable func(string) error
	enable = func(id string) error {
		s, ok := catalog[id]
		if !ok || !s.Editable {
			return fmt.Errorf("%s has an unverified prerequisite; this path cannot be completed", skillName(id))
		}
		if s.Group == 1 && !king && !dangerous(mode) {
			return errors.New("add a King Piggy card to your hand before completing King upgrades")
		}
		if visiting[id] {
			return errors.New("cyclic upgrade prerequisites")
		}
		visiting[id] = true
		defer delete(visiting, id)
		for _, r := range s.All {
			if e := enable(r.ID); e != nil {
				return e
			}
		}
		satisfied := len(s.Any) == 0
		for _, r := range s.Any {
			n, _ := strconv.Atoi(levels[r.ID].Value)
			if n >= r.Level {
				satisfied = true
				break
			}
		}
		if !satisfied {
			choices := append([]Requirement{}, s.Any...)
			sort.Slice(choices, func(i, j int) bool { return choices[i].ID < choices[j].ID })
			found := false
			for _, r := range choices {
				if catalog[r.ID].Editable {
					if e := enable(r.ID); e != nil {
						return e
					}
					found = true
					break
				}
			}
			if !found {
				return errors.New("this path requires an unsupported alternative prerequisite")
			}
		}
		set(id, "1")
		return nil
	}
	switch action {
	case "on":
		if !dangerous(mode) && !meets(catalog[node], levels) {
			return UpgradePlan{}, errors.New("complete this upgrade's prerequisites first")
		}
		set(node, "1")
	case "off":
		set(node, "0")
		// Cascade only through nodes whose prerequisite support this action actually removes.
		prior := map[string]skillValue{}
		for id, v := range current {
			prior[id] = v
		}
		for id, v := range before {
			prior[id] = skillValue{Value: v}
		}
		for changed := !dangerous(mode); changed; {
			changed = false
			for _, s := range orderedSkills() {
				n, _ := strconv.Atoi(levels[s.ID].Value)
				if n > 0 && meets(s.Skill, prior) && !meets(s.Skill, levels) {
					set(s.ID, "0")
					changed = true
				}
			}
		}
	case "prerequisites":
		if e := enable(node); e != nil {
			return UpgradePlan{}, e
		}
	case "branch":
		descendants := map[string]bool{node: true}
		for changed := true; changed; {
			changed = false
			for _, s := range orderedSkills() {
				if descendants[s.ID] {
					continue
				}
				for _, r := range append(append([]Requirement{}, s.All...), s.Any...) {
					if descendants[r.ID] {
						descendants[s.ID] = true
						changed = true
						break
					}
				}
			}
		}
		for _, s := range orderedSkills() {
			if descendants[s.ID] {
				if e := enable(s.ID); e != nil {
					return UpgradePlan{}, e
				}
			}
		}
	case "all":
		for _, s := range orderedSkills() {
			if s.Group == 1 && !king && !dangerous(mode) {
				continue
			}
			if e := enable(s.ID); e != nil {
				return UpgradePlan{}, e
			}
		}
	case "king-none":
		for _, s := range orderedSkills() {
			if s.Group == 1 {
				set(s.ID, "0")
			}
		}
	case "none":
		for _, s := range orderedSkills() {
			set(s.ID, "0")
		}
	default:
		return UpgradePlan{}, errors.New("unknown upgrade action")
	}
	affected := 0
	for _, s := range orderedSkills() {
		v := levels[s.ID].Value
		if v == "" {
			v = "0"
		}
		if v != before[s.ID] {
			affected++
		}
		saved := current[s.ID].Value
		if saved == "" {
			saved = "0"
		}
		key := "/skills/" + s.ID
		delete(planned, key)
		if v != saved {
			planned[key] = v
		}
	}
	if _, _, e = GameApply(d, planned, mode...); e != nil {
		return UpgradePlan{}, fmt.Errorf("upgrades were not changed: %w", e)
	}
	return UpgradePlan{Edits: planned, Affected: affected}, nil
}

func (s *Store) PlanUpgrades(id, rev string, draft map[string]string, action, node string, mode ...bool) (UpgradePlan, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, e := s.load(id)
	if e != nil {
		return UpgradePlan{}, e
	}
	if !l.Supported {
		return UpgradePlan{}, errors.New(l.Message)
	}
	if rev != l.Revision {
		return UpgradePlan{}, errors.New("files changed; reload before changing upgrades")
	}
	return PlanUpgrades(l.Document, draft, action, node, mode...)
}
