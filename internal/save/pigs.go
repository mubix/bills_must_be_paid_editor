package save

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Factual IDs, order and bill gates from PiggyFillUnlockConfig. No game assets.
type pig struct {
	ID, Name   string
	Bills      int
	UnlockOnly bool
}

var pigs = []pig{
	{"normalito", "Normalito", 0, false}, {"el_gringo", "The Tourist", 0, false},
	{"woody", "Woody", 0, false}, {"pinata", "Piñata", 2, false},
	{"angry", "Angry Piggy", 4, false}, {"goblin", "Goblig", 5, false},
	{"brutalito", "Brotalito", 6, false}, {"sentinel_shellgame", "Gambolito", 7, true},
	{"rocky", "Rocky", 8, false}, {"sgt._oink", "Sgt. Oink", 9, false},
	{"bomb", "Bomb Piggy", 10, false}, {"spiky", "Spiky", 11, false},
	{"el_misterioso", "Rainbow Piggy", 12, false}, {"Viking", "Viking", 13, false},
	{"schwarzgeld", "Toni's Pig", 14, false}, {"goldie", "Goldie", 15, false},
	{"sentinel_trophy", "Trophy", 0, true},
}

// PiggyLevelConfig contains incremental costs, not absolute thresholds.
var pigXP = []int{0, 20, 55, 115, 215, 375, 625, 1025, 1625, 2525, 4025}

const pigUnlock = "/piggyUnlockData/"
const pigLevels = "/piggyLevelData/"

type pairedPigs struct {
	IDs    savedList
	Values []string
	ByID   map[string]string
}

func strictPigList(d *Document, path string) (savedList, error) {
	v, e := readList(d, path, false)
	if e != nil {
		return v, e
	}
	seen := map[string]bool{}
	for _, id := range v.Keys {
		if id == "" || seen[id] {
			return v, fmt.Errorf("%s contains empty or duplicate IDs; save once in the game first", path)
		}
		seen[id] = true
	}
	return v, nil
}
func pigPair(d *Document, idsPath, valuesPath string) (pairedPigs, error) {
	p := pairedPigs{ByID: map[string]string{}}
	var e error
	p.IDs, e = strictPigList(d, idsPath)
	if e != nil {
		return p, e
	}
	span, ok := d.Containers[valuesPath]
	if !ok || d.Raw[span.Start] != '[' {
		return p, fmt.Errorf("%s must already be an array", valuesPath)
	}
	var values []json.RawMessage
	if e = json.Unmarshal(d.Raw[span.Start:span.End], &values); e != nil {
		return p, e
	}
	if len(values) != len(p.IDs.Keys) {
		return p, errors.New("pig IDs and their paired values have different lengths; save once in the game first")
	}
	for i, r := range values {
		v := string(r)
		if _, e = strconv.ParseInt(v, 10, 32); e != nil {
			return p, errors.New("pig XP and run counters must be 32-bit integers")
		}
		p.Values = append(p.Values, v)
		p.ByID[p.IDs.Keys[i]] = v
	}
	return p, nil
}

type pigState struct {
	Unlock, XP    pairedPigs
	Pending, Ever savedList
	Bills         int
}

func readPigs(d *Document) (pigState, error) {
	s := pigState{Bills: -1}
	var e error
	if s.Unlock, e = pigPair(d, pigUnlock+"unlockedPiggyIds", pigUnlock+"runsSinceUnlock"); e != nil {
		return s, e
	}
	if s.XP, e = pigPair(d, pigLevels+"piggyIds", pigLevels+"xpValues"); e != nil {
		return s, e
	}
	if s.Pending, e = strictPigList(d, pigUnlock+"pendingForcedSpawnPiggyIds"); e != nil {
		return s, e
	}
	if s.Ever, e = strictPigList(d, pigUnlock+"everUnlockedPiggyIds"); e != nil {
		return s, e
	}
	fill, e := strconv.ParseFloat(d.Get(pigUnlock+"currentFill"), 32)
	if e != nil || math.IsInf(fill, 0) || math.IsNaN(fill) {
		return s, errors.New("pig unlock progress is missing or malformed")
	}
	if n, e := strconv.ParseInt(d.Get("/prestigeData/billsPaidThisCycle"), 10, 32); e == nil && n >= 0 {
		s.Bills = int(n)
	}
	return s, nil
}
func pigLevel(xp string) int {
	n, _ := strconv.Atoi(xp)
	level := 0
	for i, v := range pigXP {
		if n >= v {
			level = i
		}
	}
	return level
}
func pigValue(p pig, s pigState) string {
	if p.ID != "normalito" && !s.Unlock.IDs.Present[p.ID] {
		return "0"
	}
	if p.UnlockOnly {
		return "1"
	}
	xp := s.XP.ByID[p.ID]
	if n, _ := strconv.Atoi(xp); n < 0 {
		return "xp:" + xp
	}
	level := pigLevel(xp)
	if level == 0 && p.ID != "normalito" {
		return "base"
	}
	return strconv.Itoa(level)
}
func pigOn(p pig, v string) bool { return p.ID == "normalito" || v != "0" }
func PigFields(d *Document, mode ...bool) []FieldValue {
	s, e := readPigs(d)
	if e != nil {
		return []FieldValue{{Field: Field{ID: "/pigs-unavailable", Name: "Pig controls unavailable", Section: "Pigs", Kind: "readonly", Hint: e.Error()}, Value: "Read-only"}}
	}
	fields := []FieldValue{}
	for i, p := range pigs {
		f := Field{ID: "/pigs/" + p.ID, Name: p.Name, Section: "Pigs", Kind: "pig", Min: "0", Max: "10", Depth: i}
		f.Hint = "0 locks this pig; 1–10 sets its game level. Locking keeps its XP and lifetime unlock history."
		if i == 0 {
			f.Hint = "Always available in the game. 0 is its base level; it cannot be locked."
		} else if !dangerous(mode) {
			f.Hint += " Earlier pigs must be unlocked."
		}
		if p.UnlockOnly {
			f.Kind = "pig-unlock"
			f.Max = "1"
			f.Hint = "Unlock milestone only: this entry has no XP levels."
		}
		if p.Bills > 0 && !dangerous(mode) {
			f.Hint += fmt.Sprintf(" New unlock requires %d paid bills this cycle (saved: %d).", p.Bills, s.Bills)
		}
		if dangerous(mode) {
			f.Hint += " Live dangerously: order and paid-bill checks are disabled."
		}
		if !p.UnlockOnly {
			xp := s.XP.ByID[p.ID]
			if xp == "" {
				xp = "0"
			}
			f.Hint += " Saved XP: " + xp + ". Choosing a different level sets its minimum XP."
		}
		fields = append(fields, FieldValue{f, pigValue(p, s)})
	}
	return fields
}
func replacePigArray(raw []byte, path string, parts []string) ([]byte, error) {
	d, e := Parse(raw)
	if e != nil {
		return nil, e
	}
	span, ok := d.Containers[path]
	if !ok || raw[span.Start] != '[' {
		return nil, errors.New("required pig array is missing")
	}
	var old []json.RawMessage
	_ = json.Unmarshal(raw[span.Start:span.End], &old)
	same := len(old) == len(parts)
	if same {
		for i, v := range old {
			if string(v) != parts[i] {
				same = false
				break
			}
		}
	}
	if same {
		return raw, nil
	}
	out := append([]byte{}, raw[:span.Start]...)
	out = append(out, "["+strings.Join(parts, ",")+"]"...)
	out = append(out, raw[span.End:]...)
	return out, nil
}

// Modify paired arrays together, retaining exact tokens for every untouched entry.
func writePigPair(raw []byte, idsPath, valuesPath string, p pairedPigs, want map[string]*string) ([]byte, error) {
	ids, values := []string{}, []string{}
	seen := map[string]bool{}
	for i, id := range p.IDs.Keys {
		v, touched := want[id]
		seen[id] = true
		if touched && v == nil {
			continue
		}
		ids = append(ids, string(p.IDs.Raw[i]))
		if touched {
			values = append(values, *v)
		} else {
			values = append(values, p.Values[i])
		}
	}
	for _, p := range pigs {
		v, touched := want[p.ID]
		if !touched || v == nil || seen[p.ID] {
			continue
		}
		b, _ := json.Marshal(p.ID)
		ids = append(ids, string(b))
		values = append(values, *v)
	}
	var e error
	raw, e = replacePigArray(raw, idsPath, ids)
	if e != nil {
		return nil, e
	}
	return replacePigArray(raw, valuesPath, values)
}
func applyPigs(d *Document, edits map[string]string, mode ...bool) ([]byte, []Change, error) {
	if len(edits) == 0 {
		return bytes.Clone(d.Raw), nil, nil
	}
	s, e := readPigs(d)
	if e != nil {
		return nil, nil, e
	}
	known := map[string]pig{}
	before, after := map[string]string{}, map[string]string{}
	for _, p := range pigs {
		known[p.ID] = p
		before[p.ID] = pigValue(p, s)
		after[p.ID] = before[p.ID]
	}
	for path, v := range edits {
		p, ok := known[strings.TrimPrefix(path, "/pigs/")]
		if !ok || !strings.HasPrefix(path, "/pigs/") {
			return nil, nil, errors.New("unknown pig ID")
		}
		if v == before[p.ID] {
			continue
		}
		n, err := strconv.Atoi(v)
		valid := err == nil && strconv.Itoa(n) == v && n >= 0 && n <= 10
		if p.UnlockOnly {
			valid = v == "0" || v == "1"
		}
		if v == "base" && !p.UnlockOnly && p.ID != "normalito" {
			valid = true
		}
		if !valid {
			return nil, nil, errors.New("choose a pig level from 0 to 10, or a milestone unlock state")
		}
		after[p.ID] = v
	}
	if !dangerous(mode) {
		for i, p := range pigs {
			if i == 0 || !pigOn(p, after[p.ID]) {
				continue
			}
			newUnlock := !pigOn(p, before[p.ID])
			changed := after[p.ID] != before[p.ID]
			if newUnlock && p.Bills > 0 && (s.Bills < 0 || s.Bills < p.Bills) {
				return nil, nil, fmt.Errorf("%s requires %d paid bills this cycle; Live dangerously can bypass this prerequisite", p.Name, p.Bills)
			}
			for _, prior := range pigs[1:i] {
				if !pigOn(prior, after[prior.ID]) && (changed || pigOn(prior, before[prior.ID])) {
					return nil, nil, fmt.Errorf("%s requires %s first; unlock the earlier pigs or lock this pig too", p.Name, prior.Name)
				}
			}
		}
	}
	raw := bytes.Clone(d.Raw)
	changes := []Change{}
	unlock, xps := map[string]*string{}, map[string]*string{}
	ever, pending := map[string]bool{}, map[string]bool{}
	membershipChanged := false
	for _, p := range pigs {
		v := after[p.ID]
		if v == before[p.ID] {
			continue
		}
		changes = append(changes, Change{"/pigs/" + p.ID, p.Name, before[p.ID], v})
		was, on := pigOn(p, before[p.ID]), pigOn(p, v)
		if was != on {
			membershipChanged = true
			if on {
				zero := "0"
				unlock[p.ID] = &zero
				ever[p.ID] = true
				if !p.UnlockOnly {
					pending[p.ID] = true
				}
				changes = append(changes, Change{pigUnlock + "runs/" + p.ID, p.Name + " runs since unlock", "Not unlocked", "0"})
				if !s.Ever.Present[p.ID] {
					changes = append(changes, Change{pigUnlock + "ever/" + p.ID, p.Name + " lifetime unlock record", "Not recorded", "Recorded"})
				}
			} else {
				unlock[p.ID] = nil
				pending[p.ID] = false
				changes = append(changes, Change{pigUnlock + "runs/" + p.ID, p.Name + " runs since unlock", s.Unlock.ByID[p.ID], "Removed with unlock"})
			}
			if pending[p.ID] != s.Pending.Present[p.ID] {
				changes = append(changes, Change{pigUnlock + "pending/" + p.ID, p.Name + " first appearance queued", strconv.FormatBool(s.Pending.Present[p.ID]), strconv.FormatBool(pending[p.ID])})
			}
		}
		if !p.UnlockOnly && on {
			level := 0
			if v != "base" {
				level, _ = strconv.Atoi(v)
			}
			xp := s.XP.ByID[p.ID]
			n, _ := strconv.Atoi(xp)
			if pigLevel(xp) != level || n < 0 {
				next := strconv.Itoa(pigXP[level])
				xps[p.ID] = &next
				old := xp
				if old == "" {
					old = "0"
				}
				changes = append(changes, Change{pigLevels + "xp/" + p.ID, p.Name + " XP", old, next})
			}
		}
	}
	if len(unlock) > 0 {
		raw, e = writePigPair(raw, pigUnlock+"unlockedPiggyIds", pigUnlock+"runsSinceUnlock", s.Unlock, unlock)
		if e != nil {
			return nil, nil, e
		}
	}
	if len(xps) > 0 {
		raw, e = writePigPair(raw, pigLevels+"piggyIds", pigLevels+"xpValues", s.XP, xps)
		if e != nil {
			return nil, nil, e
		}
	}
	for _, item := range []struct {
		path string
		want map[string]bool
	}{{pigUnlock + "everUnlockedPiggyIds", ever}, {pigUnlock + "pendingForcedSpawnPiggyIds", pending}} {
		if len(item.want) > 0 {
			next, _ := Parse(raw)
			list, err := strictPigList(next, item.path)
			if err != nil {
				return nil, nil, err
			}
			parts := []string{}
			seen := map[string]bool{}
			for i, id := range list.Keys {
				v, touched := item.want[id]
				if touched && !v {
					continue
				}
				parts = append(parts, string(list.Raw[i]))
				seen[id] = true
			}
			for _, p := range pigs {
				if item.want[p.ID] && !seen[p.ID] {
					encoded, _ := json.Marshal(p.ID)
					parts = append(parts, string(encoded))
				}
			}
			raw, e = replacePigArray(raw, item.path, parts)
			if e != nil {
				return nil, nil, e
			}
		}
	}
	if membershipChanged && d.Get(pigUnlock+"currentFill") != "0" && d.Get(pigUnlock+"currentFill") != "0.0" {
		next, _ := Parse(raw)
		schema := Schema{Fields: []Field{{ID: pigUnlock + "currentFill", Name: "Pig unlock progress (new sequence position)", Kind: "number"}}}
		var c []Change
		raw, c, e = schema.Apply(next, map[string]string{pigUnlock + "currentFill": "0.0"})
		if e != nil {
			return nil, nil, e
		}
		changes = append(changes, c...)
	}
	return raw, changes, nil
}

// Plans are drafts: all combined edits are validated again before any write.
func PlanPigs(d *Document, draft map[string]string, action, node, level string, mode ...bool) (UpgradePlan, error) {
	s, e := readPigs(d)
	if e != nil {
		return UpgradePlan{}, e
	}
	planned := map[string]string{}
	values := map[string]string{}
	old := map[string]string{}
	for k, v := range draft {
		planned[k] = v
	}
	for _, p := range pigs {
		values[p.ID] = pigValue(p, s)
		if v, ok := draft["/pigs/"+p.ID]; ok {
			values[p.ID] = v
		}
		old[p.ID] = values[p.ID]
	}
	index := -1
	unlockValue := func(p pig) (string, error) {
		if p.UnlockOnly {
			return "1", nil
		}
		xp := s.XP.ByID[p.ID]
		if n, _ := strconv.Atoi(xp); n < 0 {
			return "", fmt.Errorf("%s has negative saved XP; choose an explicit level before unlocking all", p.Name)
		}
		if n := pigLevel(xp); n > 0 {
			return strconv.Itoa(n), nil
		}
		return "base", nil
	}
	for i, p := range pigs {
		if p.ID == node {
			index = i
		}
	}
	switch action {
	case "set":
		if index < 0 {
			return UpgradePlan{}, errors.New("choose a supported pig")
		}
		values[node] = level
		if !dangerous(mode) && index > 0 {
			if level == "0" {
				for _, p := range pigs[index+1:] {
					values[p.ID] = "0"
				}
			} else {
				for _, p := range pigs[1:index] {
					if values[p.ID] == "0" {
						v, err := unlockValue(p)
						if err != nil {
							return UpgradePlan{}, err
						}
						values[p.ID] = v
					}
				}
			}
		}
	case "all":
		for _, p := range pigs[1:] {
			if values[p.ID] == "0" {
				v, err := unlockValue(p)
				if err != nil {
					return UpgradePlan{}, err
				}
				values[p.ID] = v
			}
		}
	case "none":
		for _, p := range pigs[1:] {
			values[p.ID] = "0"
		}
	case "level":
		n, err := strconv.Atoi(level)
		if err != nil || n < 0 || n > 10 || strconv.Itoa(n) != level {
			return UpgradePlan{}, errors.New("bulk pig level must be a whole number from 0 to 10")
		}
		for _, p := range pigs {
			values[p.ID] = level
			if p.UnlockOnly && n > 0 {
				values[p.ID] = "1"
			}
		}
	default:
		return UpgradePlan{}, errors.New("unknown pig action")
	}
	affected := 0
	for _, p := range pigs {
		v := values[p.ID]
		if v != old[p.ID] {
			affected++
		}
		if v == pigValue(p, s) {
			delete(planned, "/pigs/"+p.ID)
		} else {
			planned["/pigs/"+p.ID] = v
		}
	}
	if _, _, e = GameApply(d, planned, mode...); e != nil {
		return UpgradePlan{}, e
	}
	return UpgradePlan{planned, affected}, nil
}
func (s *Store) PlanPigs(id, rev string, draft map[string]string, action, node, level string, mode ...bool) (UpgradePlan, error) {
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
		return UpgradePlan{}, errors.New("files changed; reload before changing pigs")
	}
	return PlanPigs(l.Document, draft, action, node, level, mode...)
}
