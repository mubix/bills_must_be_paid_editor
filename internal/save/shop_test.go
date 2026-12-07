package save

import (
	"bytes"
	"strings"
	"testing"
)

func TestPrestigeItemStatesAndUnknownPreservation(t *testing.T) {
	raw := strings.Replace(SyntheticGame("10"), `"ownedItems":["damage_ring"]`, `"ownedItems":["damage_ring", "mod_\u0072ing", null]`, 1)
	d := mustDoc(t, raw)
	out, changes, e := GameApply(d, map[string]string{"/prestige-items/loot_bracelet": "2", "/prestige-items/damage_ring": "1"})
	if e != nil || len(changes) != 2 {
		t.Fatal(e, changes)
	}
	next := mustDoc(t, string(out))
	owned, _ := readList(next, "/prestigeShopData/ownedItems", false)
	equipped, _ := readList(next, "/prestigeShopData/equippedItems", false)
	if !owned.Present["loot_bracelet"] || !owned.Present["damage_ring"] || !equipped.Present["loot_bracelet"] || equipped.Present["damage_ring"] {
		t.Fatal("ownership/equipment inconsistent")
	}
	if !bytes.Contains(out, []byte(`"mod_\u0072ing"`)) || !bytes.Contains(out, []byte(`null`)) {
		t.Fatal("unknown element tokens changed")
	}
	if next.Get("/prestigeData/currentPP") != d.Get("/prestigeData/currentPP") || next.Get("/money") != d.Get("/money") {
		t.Fatal("item edits charged currency")
	}
	out, _, e = GameApply(next, map[string]string{"/prestige-items/loot_bracelet": "0"})
	if e != nil {
		t.Fatal(e)
	}
	last := mustDoc(t, string(out))
	o, _ := readList(last, "/prestigeShopData/ownedItems", false)
	q, _ := readList(last, "/prestigeShopData/equippedItems", false)
	if o.Present["loot_bracelet"] || q.Present["loot_bracelet"] {
		t.Fatal("removal left item equipped")
	}
}

func TestShopValidationAndMissingParents(t *testing.T) {
	d := mustDoc(t, SyntheticGame("10"))
	for _, edits := range []map[string]string{{"/prestige-items/unknown": "2"}, {"/prestige-items/damage_ring": "true"}, {"/prestige-items/damage_ring": "3"}, {"/prestigeShopData/ownedItems": `[]`}, {"/gadgets/2": "1"}, {"/gadgets/3": "2"}, {"/gadgetData/laserFirstRunPending": "true"}} {
		if _, _, e := GameApply(d, edits); e == nil {
			t.Fatal("unverified shop write accepted", edits)
		}
	}
	missing := mustDoc(t, strings.Replace(SyntheticGame("10"), `"ownedItems":["damage_ring"]`, `"missingItems":[]`, 1))
	if _, _, e := GameApply(missing, map[string]string{"/prestige-items/loot_ring": "2"}); e == nil {
		t.Fatal("fabricated inventory parent")
	}
	blocked := mustDoc(t, strings.Replace(SyntheticGame("10"), `"isShopDiscovered":true`, `"isShopDiscovered":false`, 1))
	if _, _, e := GameApply(blocked, map[string]string{"/gadgets/3": "1"}); e == nil {
		t.Fatal("bypassed shop discovery")
	}
	if _, _, e := GameApply(missing, map[string]string{"/moneyBig": `"11"`}); e != nil {
		t.Fatal("missing optional inventory blocked unrelated edit", e)
	}
}

func TestGadgetsAndMoaiGuarantee(t *testing.T) {
	raw := strings.Replace(SyntheticGame("10"), `"ownedGadgets":[]`, `"ownedGadgets":[99]`, 1)
	d := mustDoc(t, raw)
	out, c, e := GameApply(d, map[string]string{"/gadgets/1": "1", "/gadgets/3": "1"})
	if e != nil || len(c) != 3 {
		t.Fatal(e, c)
	}
	next := mustDoc(t, string(out))
	list, _ := readList(next, "/gadgetData/ownedGadgets", true)
	if !list.Present["99"] || !list.Present["1"] || !list.Present["3"] || next.Get("/gadgetData/laserFirstRunPending") != "true" {
		t.Fatal("gadget acquisition mismatch")
	}
	out, _, e = GameApply(next, map[string]string{"/gadgets/1": "0"})
	if e != nil {
		t.Fatal(e)
	}
	last := mustDoc(t, string(out))
	if last.Get("/gadgetData/laserFirstRunPending") != "false" {
		t.Fatal("first-run guarantee not cleared")
	}
	if last.Get("/gadgetData/postFtueRunsCompleted") != d.Get("/gadgetData/postFtueRunsCompleted") {
		t.Fatal("discovery progress changed")
	}
}

func TestShopAndSkillsCompoundFailureIsAtomic(t *testing.T) {
	d := mustDoc(t, SyntheticGame("10"))
	original := bytes.Clone(d.Raw)
	if out, _, e := GameApply(d, map[string]string{"/prestige-items/loot_ring": "2", "/skills/endurance_stamina_1": "1"}); e == nil || out != nil {
		t.Fatal("invalid compound request partly applied")
	}
	if !bytes.Equal(d.Raw, original) {
		t.Fatal("original changed")
	}
}
