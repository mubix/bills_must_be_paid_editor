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

type shopItem struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Cost int    `json:"cost"`
}

//go:embed prestige_items.json
var prestigeJSON []byte

//go:embed gadgets.json
var gadgetsJSON []byte

func itemCatalog(raw []byte) []shopItem {
	var v []shopItem
	if e := json.Unmarshal(raw, &v); e != nil {
		panic(e)
	}
	return v
}

var prestigeItems = itemCatalog(prestigeJSON)
var gadgets = itemCatalog(gadgetsJSON)

func meterItem(id string) bool {
	return id == "early_payment_damage_ring" || id == "early_payment_speed_ring" || id == "extra_time_ring"
}

type savedList struct {
	Raw     []json.RawMessage
	Keys    []string
	Present map[string]bool
}

func readList(d *Document, path string, numeric bool) (savedList, error) {
	v := savedList{Present: map[string]bool{}}
	span, ok := d.Containers[path]
	if !ok || d.Raw[span.Start] != '[' {
		return v, fmt.Errorf("%s must already be an array", path)
	}
	if e := json.Unmarshal(d.Raw[span.Start:span.End], &v.Raw); e != nil {
		return v, e
	}
	for _, r := range v.Raw {
		key := ""
		if numeric {
			if _, e := strconv.ParseInt(string(r), 10, 32); e != nil {
				return v, errors.New("gadget IDs must be serialized 32-bit integers")
			}
			key = string(r)
		} else {
			if string(r) != "null" {
				if e := json.Unmarshal(r, &key); e != nil {
					return v, errors.New("prestige item IDs must be strings")
				}
			}
		}
		v.Keys = append(v.Keys, key)
		v.Present[key] = true
	}
	return v, nil
}
func replaceMembership(d *Document, path string, numeric bool, want map[string]bool) ([]byte, error) {
	list, e := readList(d, path, numeric)
	if e != nil {
		return nil, e
	}
	parts := []string{}
	seen := map[string]bool{}
	for i, key := range list.Keys {
		desired, touched := want[key]
		if touched && !desired {
			continue
		}
		parts = append(parts, string(list.Raw[i]))
		seen[key] = true
	}
	keys := []string{}
	for key, v := range want {
		if v && !seen[key] {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	for _, key := range keys {
		encoded := []byte(key)
		if !numeric {
			encoded, _ = json.Marshal(key)
		}
		parts = append(parts, string(encoded))
	}
	// Untouched arrays stay byte-identical; edited arrays retain every untouched element's exact token.
	unchanged := len(parts) == len(list.Raw)
	if unchanged {
		for i, p := range parts {
			if p != string(list.Raw[i]) {
				unchanged = false
				break
			}
		}
	}
	if unchanged {
		return bytes.Clone(d.Raw), nil
	}
	replacement := "[" + strings.Join(parts, ",") + "]"
	span := d.Containers[path]
	out := append([]byte{}, d.Raw[:span.Start]...)
	out = append(out, replacement...)
	out = append(out, d.Raw[span.End:]...)
	return out, nil
}
func itemState(id string, owned, equipped savedList) string {
	if equipped.Present[id] {
		if !owned.Present[id] {
			return "3"
		}
		return "2"
	}
	if owned.Present[id] {
		return "1"
	}
	return "0"
}
func stateLabel(v string) string {
	switch v {
	case "0":
		return "Not owned"
	case "1":
		return "Owned · unequipped"
	case "2":
		return "Equipped"
	default:
		return "Equipped without ownership"
	}
}
func ShopFields(d *Document, mode ...bool) []FieldValue {
	fields := []FieldValue{}
	owned, oe := readList(d, "/prestigeShopData/ownedItems", false)
	equipped, ee := readList(d, "/prestigeShopData/equippedItems", false)
	if oe == nil && ee == nil {
		for _, item := range prestigeItems {
			v := itemState(item.ID, owned, equipped)
			f := Field{ID: "/prestige-items/" + item.ID, Name: item.Name, Section: "Rings & bracelets", Kind: "enum", Options: []Option{{Value: "0", Label: "Not owned"}, {Value: "1", Label: "Owned · unequipped"}, {Value: "2", Label: "Equipped"}}, Hint: "Shop price: " + strconv.Itoa(item.Cost) + " prestige points. Editing does not charge or refund points. Equipped items are always owned."}
			if meterItem(item.ID) {
				f.Hint += " Equipping starts the early-payment meter if needed. Removing the last early-payment ring resets its days; the review includes this change."
				if e := meterSafe(d); e != nil && !dangerous(mode) {
					f.Kind = "readonly"
					f.Hint = e.Error()
					v = stateLabel(v)
				}
			}
			if dangerous(mode) {
				f.Options = append(f.Options, Option{Value: "3", Label: "Equipped without ownership (unsafe)"})
				f.Hint = "Live dangerously: ownership checks are disabled. Early-payment meters are left unchanged."
			}
			fields = append(fields, FieldValue{f, v})
		}
	}
	list, e := readList(d, "/gadgetData/ownedGadgets", true)
	if e == nil {
		for _, item := range gadgets {
			v := "0"
			if list.Present[item.ID] {
				v = "1"
			}
			f := Field{ID: "/gadgets/" + item.ID, Name: item.Name, Section: "Gadgets", Kind: "toggle", Options: []Option{{Value: "0", Label: "Not owned"}, {Value: "1", Label: "Owned"}}, Hint: "Shop price: " + strconv.Itoa(item.Cost) + " dollars. Ownership activates the gadget; no money is charged or refunded."}
			if d.Get("/gadgetData/isShopDiscovered") != "true" && !dangerous(mode) {
				f.Kind = "readonly"
				f.Hint = "Discover the gadget shop in the game first."
				if v == "1" {
					v = "Owned (shop not discovered)"
				} else {
					v = "Not owned"
				}
			}
			if dangerous(mode) {
				f.Hint = "Live dangerously: gadget-shop discovery is not required. Editing does not charge or refund money."
			}
			if item.ID == "1" && f.Kind != "readonly" {
				f.Hint += " Adding Moai enables its first-run guarantee; removing it clears that guarantee."
			}
			fields = append(fields, FieldValue{f, v})
		}
	}
	return fields
}

func shopApply(d *Document, edits map[string]string, mode ...bool) ([]byte, []Change, error) {
	core, items := map[string]string{}, map[string]string{}
	for id, v := range edits {
		if strings.HasPrefix(id, "/prestige-items/") || strings.HasPrefix(id, "/gadgets/") {
			items[id] = v
		} else {
			core[id] = v
		}
	}
	raw, changes, e := gameCoreApply(d, core, mode...)
	if e != nil {
		return nil, nil, e
	}
	if len(items) == 0 {
		return raw, changes, nil
	}
	allowed := map[string]FieldValue{}
	for _, f := range ShopFields(d, mode...) {
		allowed[f.ID] = f
	}
	ownedWant, equippedWant, gadgetWant := map[string]bool{}, map[string]bool{}, map[string]bool{}
	meterChanged := false
	extra := map[string]string{}
	ids := []string{}
	for id := range items {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		v := items[id]
		f, ok := allowed[id]
		if !ok || f.Kind == "readonly" {
			return nil, nil, fmt.Errorf("%s is unavailable or has unverified dependencies", id)
		}
		if v != "0" && v != "1" && !((v == "2" || (v == "3" && dangerous(mode))) && strings.HasPrefix(id, "/prestige-items/")) {
			return nil, nil, errors.New("use the displayed item state")
		}
		if v == f.Value {
			continue
		}
		changes = append(changes, Change{id, f.Name, f.Value, v})
		if strings.HasPrefix(id, "/prestige-items/") {
			key := strings.TrimPrefix(id, "/prestige-items/")
			ownedWant[key] = v == "1" || v == "2"
			equippedWant[key] = v == "2" || v == "3"
			if meterItem(key) && (f.Value == "2" || v == "2") {
				meterChanged = true
			}
		} else {
			key := strings.TrimPrefix(id, "/gadgets/")
			gadgetWant[key] = v == "1"
			if key == "1" {
				old := d.Get("/gadgetData/laserFirstRunPending")
				if old != "true" && old != "false" {
					return nil, nil, errors.New("Moai's saved first-run flag is missing or malformed")
				}
				extra["/gadgetData/laserFirstRunPending"] = strconv.FormatBool(v == "1")
			}
		}
	}
	for _, x := range []struct {
		path    string
		numeric bool
		want    map[string]bool
	}{{"/prestigeShopData/ownedItems", false, ownedWant}, {"/prestigeShopData/equippedItems", false, equippedWant}, {"/gadgetData/ownedGadgets", true, gadgetWant}} {
		if len(x.want) == 0 {
			continue
		}
		doc, e := Parse(raw)
		if e != nil {
			return nil, nil, e
		}
		raw, e = replaceMembership(doc, x.path, x.numeric, x.want)
		if e != nil {
			return nil, nil, e
		}
	}
	if len(extra) > 0 {
		doc, e := Parse(raw)
		if e != nil {
			return nil, nil, e
		}
		schema := Schema{Fields: []Field{{ID: "/gadgetData/laserFirstRunPending", Name: "Moai first-run guarantee", Kind: "switch"}}}
		var derived []Change
		raw, derived, e = schema.Apply(doc, extra)
		if e != nil {
			return nil, nil, e
		}
		changes = append(changes, derived...)
	}
	if meterChanged && !dangerous(mode) {
		doc, e := Parse(raw)
		if e != nil {
			return nil, nil, e
		}
		var derived []Change
		raw, derived, e = applyMeter(d, doc)
		if e != nil {
			return nil, nil, e
		}
		changes = append(changes, derived...)
	}
	if _, e = Parse(raw); e != nil {
		return nil, nil, e
	}
	return raw, changes, nil
}
