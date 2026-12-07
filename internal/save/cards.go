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

type Card struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Max      int      `json:"max"`
	Requires []string `json:"requires"`
	ReadOnly bool     `json:"readOnly"`
}

//go:embed cards.json
var cardsJSON []byte

//go:embed coins.json
var coinsJSON []byte
var cardsCatalog = func() []Card {
	var v []Card
	if e := json.Unmarshal(cardsJSON, &v); e != nil {
		panic(e)
	}
	return v
}()
var coinsCatalog = itemCatalog(coinsJSON)
var kingCards = []string{"street_smart_king_piggy_damage", "street_smart_king_piggy_speed", "street_smart_king_piggy_stamina"}

func canonicalCard(id string) string {
	switch id {
	case "street_smart_finale_damage":
		return kingCards[0]
	case "street_smart_finale_attack_speed":
		return kingCards[1]
	case "street_smart_finale_stamina":
		return kingCards[2]
	}
	return id
}
func cardState(d *Document) (map[string]skillValue, error) {
	values := map[string]skillValue{}
	span, ok := d.Containers["/streetSmartData/perks"]
	if !ok || d.Raw[span.Start] != '[' {
		return nil, errors.New("the saved card hand is missing or malformed")
	}
	var entries []json.RawMessage
	if e := json.Unmarshal(d.Raw[span.Start:span.End], &entries); e != nil {
		return nil, e
	}
	for i := range entries {
		path := "/streetSmartData/perks/" + strconv.Itoa(i)
		var id string
		if json.Unmarshal([]byte(d.Get(path+"/id")), &id) != nil || id == "" {
			return nil, errors.New("a saved card has no valid ID")
		}
		id = canonicalCard(id)
		if _, ok := values[id]; ok {
			return nil, errors.New("duplicate card ID or legacy alias; load and save this file in the game first")
		}
		v := d.Get(path + "/level")
		if _, e := strconv.ParseInt(v, 10, 32); e != nil {
			return nil, errors.New("card levels must be serialized 32-bit integers")
		}
		values[id] = skillValue{v, path + "/level"}
	}
	return values, nil
}
func hasKing(d *Document) bool {
	v, e := cardState(d)
	if e != nil {
		return false
	}
	for _, id := range kingCards {
		n, _ := strconv.Atoi(v[id].Value)
		if n > 0 {
			return true
		}
	}
	return false
}
func cardsPending(d *Document) bool {
	v, e := readList(d, "/streetSmartData/pendingOfferPerkIds", false)
	return e != nil || len(v.Keys) > 0
}
func CollectionFields(d *Document, mode ...bool) []FieldValue {
	fields := []FieldValue{}
	values, e := cardState(d)
	if e == nil {
		for _, c := range cardsCatalog {
			v := values[c.ID].Value
			if v == "" {
				v = "0"
			}
			f := Field{ID: "/cards/" + c.ID, Name: c.Name, Section: "Cards", Kind: "card", Min: "0", Max: strconv.Itoa(c.Max), Hint: fmt.Sprintf("Level 0 removes this card from your hand. Maximum level: %d.", c.Max)}
			for _, r := range c.Requires {
				f.All = append(f.All, Requirement{r, 1})
				for _, p := range cardsCatalog {
					if p.ID == r {
						f.Hint += " Requires " + p.Name + " in your hand."
					}
				}
			}
			if strings.HasPrefix(c.ID, "street_smart_king_piggy_") {
				f.Hint += " Any King Piggy card unlocks the 12 King upgrades. Keep at least one while those upgrades are on."
			}
			if c.ReadOnly && !dangerous(mode) {
				f.Kind = "readonly"
				f.Hint = "Read-only: this card changes active bill amounts or deadlines. Existing levels are preserved."
			} else if cardsPending(d) && !dangerous(mode) {
				f.Kind = "readonly"
				f.Hint = "Finish the pending card choice in the game and save before editing your hand."
			}
			if dangerous(mode) {
				f.Hint = "Live dangerously: prerequisite and pending-offer checks are disabled. Active bills and offer history are left unchanged. Maximum level: " + f.Max + "."
			}
			fields = append(fields, FieldValue{f, v})
		}
	}
	coins, e := readList(d, "/collectionData/foundCoinIds", false)
	if e == nil {
		for _, c := range coinsCatalog {
			v := "0"
			if coins.Present[c.ID] {
				v = "1"
			}
			fields = append(fields, FieldValue{Field{ID: "/coins/" + c.ID, Name: c.Name, Section: "Coins", Kind: "toggle", Options: []Option{{Value: "0", Label: "Locked"}, {Value: "1", Label: "Unlocked"}}, Hint: "Unlocks this collectible coin and its effect. Drop history and run counters are preserved."}, v})
		}
	}
	return fields
}
func applyCollections(d *Document, edits map[string]string, mode ...bool) ([]byte, []Change, error) {
	allowed := map[string]FieldValue{}
	for _, f := range CollectionFields(d, mode...) {
		allowed[f.ID] = f
	}
	raw := bytes.Clone(d.Raw)
	changes := []Change{}
	schema := Schema{}
	patch := map[string]string{}
	add := []string{}
	coinWant := map[string]bool{}
	current, _ := cardState(d)
	proposed := map[string]skillValue{}
	for id, v := range current {
		proposed[id] = v
	}
	ids := []string{}
	for id := range edits {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		v := edits[id]
		f, ok := allowed[id]
		if !ok || f.Kind == "readonly" {
			return nil, nil, fmt.Errorf("%s is unavailable: finish any pending card choice; bill-changing cards remain read-only", id)
		}
		n, e := strconv.ParseInt(v, 10, 32)
		if e != nil || strconv.FormatInt(n, 10) != v || n < 0 {
			return nil, nil, errors.New("use a whole-number card level or numeric 0/1 coin state")
		}
		max := int64(1)
		if f.Kind == "card" {
			max, _ = strconv.ParseInt(f.Max, 10, 32)
		}
		if n > max {
			return nil, nil, fmt.Errorf("%s has a maximum of %d", f.Name, max)
		}
		if v == f.Value {
			continue
		}
		changes = append(changes, Change{id, f.Name, f.Value, v})
		if strings.HasPrefix(id, "/coins/") {
			coinWant[strings.TrimPrefix(id, "/coins/")] = v == "1"
			continue
		}
		key := strings.TrimPrefix(id, "/cards/")
		old := current[key]
		if n == 0 && !dangerous(mode) {
			was, _ := strconv.Atoi(old.Value)
			if was > 0 {
				known := map[string]bool{}
				for _, card := range cardsCatalog {
					known[card.ID] = true
				}
				for id, state := range current {
					level, _ := strconv.Atoi(state.Value)
					if level > 0 && !known[id] {
						return nil, nil, errors.New("cannot remove cards while unrecognized active card IDs are present; their dependencies are unknown")
					}
				}
			}
		}
		proposed[key] = skillValue{Value: v}
		if old.Path != "" {
			schema.Fields = append(schema.Fields, Field{ID: old.Path, Name: f.Name, Kind: "integer", Min: "0", Max: f.Max})
			patch[old.Path] = v
		} else if n > 0 {
			encoded, _ := json.Marshal(key)
			add = append(add, `{"id":`+string(encoded)+`,"level":`+v+`,"offerCount":0}`)
		}
	}
	for _, c := range cardsCatalog {
		n, _ := strconv.Atoi(proposed[c.ID].Value)
		if n <= 0 {
			continue
		}
		for _, r := range c.Requires {
			after, _ := strconv.Atoi(proposed[r].Value)
			before, _ := strconv.Atoi(current[r].Value)
			_, touched := edits["/cards/"+c.ID]
			if !dangerous(mode) && after <= 0 && (touched || before > 0) {
				return nil, nil, fmt.Errorf("%s requires its prerequisite card; remove both together or keep the prerequisite", c.Name)
			}
		}
	}
	var e error
	raw, _, e = schema.Apply(d, patch)
	if e != nil {
		return nil, nil, e
	}
	if len(add) > 0 {
		doc, e := Parse(raw)
		if e != nil {
			return nil, nil, e
		}
		span := doc.Containers["/streetSmartData/perks"]
		sep := ""
		if len(current) > 0 {
			sep = ","
		}
		out := append([]byte{}, raw[:span.End-1]...)
		out = append(out, sep+strings.Join(add, ",")...)
		out = append(out, raw[span.End-1:]...)
		raw = out
	}
	if len(coinWant) > 0 {
		doc, e := Parse(raw)
		if e != nil {
			return nil, nil, e
		}
		raw, e = replaceMembership(doc, "/collectionData/foundCoinIds", false, coinWant)
		if e != nil {
			return nil, nil, e
		}
	}
	return raw, changes, nil
}

// All subsystems are validated against one proposed document before any disk write.
func GameApply(d *Document, edits map[string]string, mode ...bool) ([]byte, []Change, error) {
	if e := GameCompatible(d); e != nil {
		return nil, nil, e
	}
	collections, other, pigEdits, hammers := map[string]string{}, map[string]string{}, map[string]string{}, map[string]string{}
	for id, v := range edits {
		if strings.HasPrefix(id, "/hammers/") {
			hammers[id] = v
		} else if strings.HasPrefix(id, "/pigs/") {
			pigEdits[id] = v
		} else if strings.HasPrefix(id, "/cards/") || strings.HasPrefix(id, "/coins/") {
			collections[id] = v
		} else {
			other[id] = v
		}
	}
	raw := bytes.Clone(d.Raw)
	changes := []Change{}
	var e error
	if len(collections) > 0 {
		raw, changes, e = applyCollections(d, collections, mode...)
		if e != nil {
			return nil, nil, e
		}
	}
	proposed, e := Parse(raw)
	if e != nil {
		return nil, nil, e
	}
	if len(hammers) > 0 {
		if _, mixed := other["/shopData/equippedHammerId"]; mixed {
			return nil, nil, errors.New("use hammer controls together; do not mix them with a direct equipped-ID edit")
		}
		var c []Change
		raw, c, e = applyHammers(proposed, hammers, mode...)
		if e != nil {
			return nil, nil, e
		}
		changes = append(changes, c...)
		proposed, _ = Parse(raw)
	}
	raw, rest, e := shopApply(proposed, other, mode...)
	if e != nil {
		return nil, nil, e
	}
	changes = append(changes, rest...)
	if len(pigEdits) > 0 {
		next, err := Parse(raw)
		if err != nil {
			return nil, nil, err
		}
		var c []Change
		raw, c, e = applyPigs(next, pigEdits, mode...)
		if e != nil {
			return nil, nil, e
		}
		changes = append(changes, c...)
	}
	after, e := Parse(raw)
	if e != nil {
		return nil, nil, e
	}
	if !dangerous(mode) && hasKing(d) && !hasKing(after) {
		levels, e := skillState(after)
		if e != nil {
			return nil, nil, e
		}
		for _, s := range skillsCatalog {
			n, _ := strconv.Atoi(levels[s.ID].Value)
			if s.Group == 1 && n > 0 {
				return nil, nil, errors.New("keep a King Piggy card, or turn off all King upgrades before removing the last one")
			}
		}
	}
	return raw, changes, nil
}
