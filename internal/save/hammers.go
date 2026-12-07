package save

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// These descriptions are original summaries of verified gameplay facts.
//
//go:embed effects.json
var effectsJSON []byte
var effects = func() map[string]string {
	v := map[string]string{}
	if e := json.Unmarshal(effectsJSON, &v); e != nil {
		panic(e)
	}
	return v
}()

func hammerState(id string, owned savedList, equipped string) string {
	if equipped == id {
		if owned.Present[id] {
			return "2"
		}
		return "3"
	}
	if owned.Present[id] {
		return "1"
	}
	return "0"
}
func hammerData(d *Document) (savedList, string, error) {
	owned, e := readList(d, "/shopData/unlockedHammers", true)
	if e != nil {
		return owned, "", e
	}
	seen := map[string]bool{}
	for _, id := range owned.Keys {
		if seen[id] {
			return owned, "", errors.New("duplicate hammer ownership IDs; save once in the game first")
		}
		seen[id] = true
	}
	equipped := d.Get("/shopData/equippedHammerId")
	if _, e = strconv.ParseInt(equipped, 10, 32); e != nil {
		return owned, "", errors.New("equipped hammer must be a 32-bit integer")
	}
	return owned, equipped, nil
}
func HammerFields(d *Document, mode ...bool) []FieldValue {
	owned, equipped, e := hammerData(d)
	if e != nil {
		return []FieldValue{{Field: Field{ID: "/hammers-unavailable", Name: "Hammer controls unavailable", Section: "Equipment", Kind: "readonly", Hint: e.Error()}, Value: "Read-only"}}
	}
	fields := []FieldValue{}
	if n, _ := strconv.Atoi(equipped); n < 1 || n > 7 {
		fields = append(fields, FieldValue{Field: Field{ID: "/hammer-current", Name: "Saved hammer ID", Section: "Equipment", Kind: "readonly", Hint: "No known hammer is selected. This saved ID is preserved until you explicitly equip a replacement."}, Value: equipped})
	}
	for i, name := range hammerNames[1:] {
		id := strconv.Itoa(i + 1)
		hint := "Unlock in any order. Only one hammer can be equipped. No currency is charged or refunded."
		if id == "1" {
			hint += " The game always restores Basic Hammer ownership on load."
		}
		if dangerous(mode) {
			hint += " Equipping without ownership is allowed here, but the game falls back to Basic Hammer when loading an unowned selection."
		}
		fields = append(fields, FieldValue{Field{ID: "/hammers/" + id, Name: name, Section: "Equipment", Kind: "hammer", Hint: hint, Options: []Option{{Value: "0", Label: "Locked"}, {Value: "1", Label: "Unlocked"}, {Value: "2", Label: "Equipped"}, {Value: "3", Label: "Equipped without ownership (unsafe)"}}}, hammerState(id, owned, equipped)})
	}
	return fields
}
func applyHammers(d *Document, edits map[string]string, mode ...bool) ([]byte, []Change, error) {
	if len(edits) == 0 {
		return bytes.Clone(d.Raw), nil, nil
	}
	owned, eq, e := hammerData(d)
	if e != nil {
		return nil, nil, e
	}
	want := map[string]bool{}
	nextEq := eq
	selected := ""
	clearCurrent := false
	for path, v := range edits {
		id := strings.TrimPrefix(path, "/hammers/")
		n, err := strconv.Atoi(id)
		if err != nil || n < 1 || n > 7 || strconv.Itoa(n) != id || !strings.HasPrefix(path, "/hammers/") {
			return nil, nil, errors.New("choose a known hammer")
		}
		if v != "0" && v != "1" && v != "2" && !(v == "3" && dangerous(mode)) {
			return nil, nil, errors.New("invalid hammer ownership/equipment state")
		}
		if v == "2" || v == "3" {
			if selected != "" {
				return nil, nil, errors.New("only one hammer can be equipped")
			}
			selected = id
		}
		if v == hammerState(id, owned, eq) {
			continue
		}
		if id == "1" && (v == "0" || v == "3") && !dangerous(mode) {
			return nil, nil, errors.New("Basic Hammer is always unlocked by the game")
		}
		want[id] = v == "1" || v == "2"
		if id == eq && (v == "0" || v == "1") {
			clearCurrent = true
		}
	}
	if selected != "" {
		nextEq = selected
	} else if clearCurrent {
		if !dangerous(mode) {
			return nil, nil, errors.New("equip another hammer before locking or unequipping the current one")
		}
		nextEq = "0"
	}
	raw, e := replaceMembership(d, "/shopData/unlockedHammers", true, want)
	if e != nil {
		return nil, nil, e
	}
	after, _ := Parse(raw)
	if nextEq != eq {
		raw, _, e = gameScalarApply(after, map[string]string{"/shopData/equippedHammerId": nextEq}, mode...)
		if e != nil {
			return nil, nil, e
		}
	}
	after, _ = Parse(raw)
	now, _, e := hammerData(after)
	if e != nil {
		return nil, nil, e
	}
	changes := []Change{}
	for i, name := range hammerNames[1:] {
		id := strconv.Itoa(i + 1)
		before, v := hammerState(id, owned, eq), hammerState(id, now, nextEq)
		if before != v {
			changes = append(changes, Change{"/hammers/" + id, name, before, v})
		}
	}
	if nextEq == "0" && eq != "0" {
		changes = append(changes, Change{"/shopData/equippedHammerId", "Equipped hammer", eq, "0"})
	}
	if !dangerous(mode) && nextEq == eq && want[eq] == false {
		if _, changed := want[eq]; changed && owned.Present[eq] {
			return nil, nil, fmt.Errorf("%s must remain owned while equipped", hammerNames[mustHammerIndex(eq)])
		}
	}
	return raw, changes, nil
}
func mustHammerIndex(id string) int {
	n, _ := strconv.Atoi(id)
	if n < 0 || n >= len(hammerNames) {
		return 0
	}
	return n
}
