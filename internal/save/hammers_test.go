package save

import (
	"bytes"
	"strings"
	"testing"
)

func TestHammerOwnershipAndSingleEquipment(t *testing.T) {
	d := mustDoc(t, SyntheticGame("10"))
	raw, _, e := GameApply(d, map[string]string{"/hammers/7": "1"})
	if e != nil {
		t.Fatal(e)
	}
	next := mustDoc(t, string(raw))
	if next.Get("/shopData/equippedHammerId") != "1" || !owned(next, "unlockedHammers")["7"] {
		t.Fatal("unlock changed equipment or required earlier purchases")
	}
	raw, changes, e := GameApply(next, map[string]string{"/hammers/7": "2", "/hammers/3": "0"})
	if e != nil {
		t.Fatal(e)
	}
	next = mustDoc(t, string(raw))
	if next.Get("/shopData/equippedHammerId") != "7" || len(changes) != 3 {
		t.Fatal("equip/lock did not update compound state", changes)
	}
	for _, edits := range []map[string]string{{"/hammers/7": "0"}, {"/hammers/7": "1"}, {"/hammers/1": "0"}, {"/hammers/1": "2", "/hammers/2": "2"}, {"/hammers/8": "1"}, {"/hammers/4": "true"}, {"/hammers/4": "1", "/shopData/equippedHammerId": "4"}} {
		if _, _, e := GameApply(next, edits); e == nil {
			t.Fatal("invalid hammer state", edits)
		}
	}
	raw, _, e = GameApply(next, map[string]string{"/hammers/7": "0", "/hammers/6": "2"})
	if e != nil {
		t.Fatal(e)
	}
	next = mustDoc(t, string(raw))
	if !owned(next, "unlockedHammers")["6"] || owned(next, "unlockedHammers")["7"] {
		t.Fatal("replacement ownership")
	}
	raw, _, e = GameApply(next, map[string]string{"/hammers/4": "3"}, true)
	if e != nil {
		t.Fatal(e)
	}
	next = mustDoc(t, string(raw))
	if owned(next, "unlockedHammers")["4"] || next.Get("/shopData/equippedHammerId") != "4" {
		t.Fatal("danger grants ownership unexpectedly")
	}
	if _, _, e = GameApply(next, map[string]string{"/hammers/5": "2", "/hammers/7": "2"}, true); e == nil {
		t.Fatal("danger allowed two equipped hammers")
	}
}
func TestHammerUnknownAndDescriptionCoverage(t *testing.T) {
	d := mustDoc(t, strings.Replace(SyntheticGame("10"), `"unlockedHammers":[1,2,3]`, `"unlockedHammers":[1,2,3,987654],"extraHammerData":{"n":1.200e-5}`, 1))
	raw, _, e := GameApply(d, map[string]string{"/hammers/7": "2"})
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Contains(raw, []byte(`987654`)) || !bytes.Contains(raw, []byte(`1.200e-5`)) {
		t.Fatal("unknown hammer data lost")
	}
	count := 0
	for _, f := range GameFields(d) {
		if f.Kind == "readonly" || f.ID == "/moneyBig" {
			continue
		}
		if f.Effect == "" || strings.ContainsAny(f.Effect, "{}<>") {
			t.Fatal("missing or unresolved explanation", f.ID)
		}
		count++
	}
	if count != 336 {
		t.Fatal("unexpected editable explanation coverage", count)
	} // 340 includes four protected bill cards.
}
