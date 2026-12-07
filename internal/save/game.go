package save

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var unsignedInteger = regexp.MustCompile(`^(0|[1-9][0-9]*)$`)
var hammerNames = []string{"None", "Basic Hammer", "Toy Hammer", "Cross Peen Hammer", "Ultra Crit", "Heavy Hammer", "Golden Hammer", "Spiked Hammer"}

// SyntheticGame is hand-authored demonstration data, never copied from a player.
func SyntheticGame(balance string) string {
	return `{"version":5,"timestamp":"2026-01-01T12:00:00.0000000Z","money":` + balance + `,"moneyBig":"` + balance + `","skillTreeNodes":[],"shopData":{"unlockedHammers":[1,2,3],"unlockedAccessories":[],"unlockedPiggies":[],"equippedHammerId":1,"equippedAccessoryIds":[0,0]},"billData":{"totalRunsPlayed":12,"lastDaysPaidEarly":3},"loanSaveData":{},"streetSmartData":{"perks":[],"pendingOfferPerkIds":[],"pendingOfferFirstShown":[],"previousOfferPerkIds":[],"draftsSinceRareSpecial":0},"collectionData":{"foundCoinIds":[],"runsSinceLastDrop":12,"totalDropsEarned":0,"totalRunsCompleted":12,"runWhenFirstPiggyUnlocked":4},"piggyUnlockData":{"currentFill":0.0,"unlockedPiggyIds":[],"runsSinceUnlock":[],"pendingForcedSpawnPiggyIds":[],"everUnlockedPiggyIds":[]},"piggyLevelData":{"piggyIds":["normalito"],"xpValues":[27]},"ftueSaveData":{},"prestigeData":{"currentCycle":1,"currentPP":0,"billsPaidThisCycle":15},"prestigeShopData":{"ownedItems":["damage_ring"],"equippedItems":["damage_ring"]},"gadgetData":{"ownedGadgets":[],"isShopDiscovered":true,"postFtueRunsCompleted":12,"laserFirstRunPending":false},"earlyPaymentData":{"daysEarlyCollected":0.0,"meterStarted":false,"pendingLootBonus":0.0,"pendingLuckBonus":0.0},"statsData":{"lifetimePiggiesSmashed":84},"unrecognized":{"id":9007199254740993,"precision":1.230000e-7,"mod":{"optional":null}}}`
}
func object(d *Document, path string) map[string]json.RawMessage {
	var root map[string]json.RawMessage
	_ = json.Unmarshal(d.Raw, &root)
	for _, key := range strings.Split(strings.TrimPrefix(path, "/"), "/") {
		if key == "" {
			continue
		}
		raw := root[key]
		root = nil
		_ = json.Unmarshal(raw, &root)
	}
	return root
}
func GameCompatible(d *Document) error {
	if d.Get("/version") != "5" {
		return errors.New("only save version 5 is supported")
	}
	root := object(d, "")
	var nodes []json.RawMessage
	if e := json.Unmarshal(root["skillTreeNodes"], &nodes); e != nil || nodes == nil {
		return errors.New("required skill tree data is missing or malformed")
	}
	for _, section := range []string{"shopData", "billData", "loanSaveData", "streetSmartData", "collectionData", "piggyUnlockData", "piggyLevelData", "ftueSaveData", "prestigeData", "prestigeShopData"} {
		if object(d, "/"+section) == nil {
			return fmt.Errorf("required section %s is missing or malformed", section)
		}
	}
	var stamp string
	if json.Unmarshal([]byte(d.Get("/timestamp")), &stamp) != nil {
		return errors.New("missing save timestamp")
	}
	if _, e := time.Parse(time.RFC3339Nano, stamp); e != nil {
		return errors.New("invalid save timestamp")
	}
	_, e := skillState(d)
	return e
}
func owned(d *Document, kind string) map[string]bool {
	out := map[string]bool{}
	raw := object(d, "/shopData")[kind]
	var values []json.Number
	if json.Unmarshal(raw, &values) != nil {
		return out
	}
	for _, n := range values {
		out[n.String()] = true
	}
	return out
}
func dangerous(mode []bool) bool { return len(mode) > 0 && mode[0] }

func GameSchema(d *Document, mode ...bool) Schema {
	fields := []Field{}
	var money string
	if json.Unmarshal([]byte(d.Get("/moneyBig")), &money) == nil && d.Get("/money") != "" {
		fields = append(fields, Field{ID: "/moneyBig", Name: "Money", Section: "Balance", Kind: "bigint", Min: "0", Hint: "Whole dollars. The legacy numeric balance is updated together. No game maximum is known; the editor accepts up to 126 digits."})
	}
	options := func(names []string, ownership map[string]bool, empty bool) []Option {
		out := []Option{}
		for n, name := range names {
			if n == 0 && !empty {
				continue
			}
			key := strconv.Itoa(n)
			o := Option{Value: key, Label: name}
			if n != 0 && !ownership[key] && !dangerous(mode) {
				o.Disabled = true
				o.Reason = "Not owned"
			}
			out = append(out, o)
		}
		return out
	}
	if d.Get("/shopData/equippedHammerId") != "" {
		fields = append(fields, Field{ID: "/shopData/equippedHammerId", Name: "Equipped hammer", Section: "Equipment", Kind: "enum", Options: options(hammerNames, owned(d, "unlockedHammers"), dangerous(mode)), Hint: "Choose a hammer you already own. Ownership is preserved."})
	}
	if dangerous(mode) {
		for i := range fields {
			if fields[i].ID == "/shopData/equippedHammerId" {
				fields[i].Hint = "Live dangerously: any known hammer may be equipped, including an unowned hammer or None. Ownership is left unchanged."
			}
		}
	}
	// Rings and bracelets use the separate prestige shop; legacy accessory slots are preserved.
	return Schema{Fields: fields, Check: func(after *Document, edits map[string]string) error {
		if _, ok := edits["/shopData/equippedHammerId"]; ok && !dangerous(mode) {
			v := after.Get("/shopData/equippedHammerId")
			if v == "0" || !owned(after, "unlockedHammers")[v] {
				return errors.New("the selected hammer is not owned")
			}
		}
		return nil
	}}
}
func gameScalarApply(d *Document, edits map[string]string, mode ...bool) ([]byte, []Change, error) {
	if err := GameCompatible(d); err != nil {
		return nil, nil, err
	}
	schema := GameSchema(d, mode...)
	allowed := map[string]bool{}
	for _, f := range schema.Fields {
		allowed[f.ID] = true
	}
	copyEdits := map[string]string{}
	for id, v := range edits {
		if !allowed[id] {
			return nil, nil, fmt.Errorf("field %s is not approved for editing", id)
		}
		copyEdits[id] = v
	}
	if v, ok := edits["/moneyBig"]; ok && v != d.Get("/moneyBig") {
		var text string
		if json.Unmarshal([]byte(v), &text) != nil || !unsignedInteger.MatchString(text) || len(text) > 126 {
			return nil, nil, errors.New("money must be a nonnegative whole number, at most 126 digits")
		}
		n, _ := new(big.Int).SetString(text, 10)
		max := big.NewInt(9223372036854775807)
		if n.Cmp(max) > 0 {
			n = max
		}
		copyEdits["/money"] = n.String()
		schema.Fields = append(schema.Fields, Field{ID: "/money", Name: "Money compatibility copy", Kind: "integer", Min: "0", Max: "9223372036854775807"})
	}
	return schema.Apply(d, copyEdits)
}
func GameFields(d *Document, mode ...bool) []FieldValue {
	fields := []FieldValue{}
	for _, f := range GameSchema(d, mode...).Fields {
		if f.ID == "/shopData/equippedHammerId" {
			continue
		}
		fields = append(fields, FieldValue{f, d.Get(f.ID)})
	}
	fields = append(fields, HammerFields(d, mode...)...)
	progress := []FieldValue{}
	for _, f := range []struct{ id, name, section string }{{"/prestigeData/currentCycle", "Current cycle", "Progress"}, {"/prestigeData/currentPP", "Prestige points", "Progress"}, {"/billData/totalRunsPlayed", "Runs played", "Progress"}, {"/statsData/lifetimePiggiesSmashed", "Lifetime piggies smashed", "Statistics"}} {
		if v := d.Get(f.id); v != "" {
			progress = append(progress, FieldValue{Field{ID: f.id, Name: f.name, Section: f.section, Kind: "readonly", Hint: "Read-only. Story and achievement-related progression is preserved."}, v})
		}
	}
	skills, _ := skillState(d)
	for _, skill := range orderedSkills() {
		hint := "One upgrade level available. "
		names := []string{}
		for _, dep := range skill.All {
			names = append(names, skillName(dep.ID))
		}
		if len(names) > 0 {
			hint += "Requires " + strings.Join(names, ", ") + "."
		} else {
			hint += "No skill prerequisites."
		}
		f := Field{ID: "/skills/" + skill.ID, Name: skill.Name, Section: "Upgrades", Kind: "upgrade", Options: []Option{{Value: "0", Label: "Off"}, {Value: "1", Label: "On"}}, Hint: hint, All: skill.All, Any: skill.Any, Depth: skill.Depth, King: skill.Group == 1}
		v := skills[skill.ID].Value
		if v == "" {
			v = "0"
		}
		if skill.Group == 1 {
			f.Hint += " Requires any King Piggy card in your hand."
		}
		fields = append(fields, FieldValue{f, v})
	}
	fields = append(fields, CollectionFields(d, mode...)...)
	fields = append(fields, ShopFields(d, mode...)...)
	fields = append(fields, PigFields(d, mode...)...)
	fields = append(fields, progress...)
	for i := range fields {
		fields[i].Effect = effects[fields[i].ID]
	}
	return fields
}
func (s *Store) apply(d *Document, edits map[string]string, mode ...bool) ([]byte, []Change, error) {
	if s.Practice && d.Get("/format") == `"bills-editor-practice-v1"` {
		return PracticeSchema().Apply(d, edits)
	}
	return GameApply(d, edits, mode...)
}
