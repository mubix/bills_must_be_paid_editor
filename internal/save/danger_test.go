package save

import (
	"strings"
	"testing"
)

func TestDangerBypassesOnlyGameplayChecks(t *testing.T) {
	d := mustDoc(t, strings.Replace(SyntheticGame("10"), `"isShopDiscovered":true`, `"isShopDiscovered":false`, 1))
	cases := []map[string]string{
		{"/skills/endurance_stamina_1": "1"},
		{"/skills/limit_break_damage_1": "1"},
		{"/shopData/equippedHammerId": "7"},
		{"/shopData/equippedHammerId": "0"},
		{"/prestige-items/damage_ring": "3"},
		{"/gadgets/1": "1"},
	}
	for _, c := range cardsCatalog {
		if c.ReadOnly || len(c.Requires) > 0 {
			cases = append(cases, map[string]string{"/cards/" + c.ID: "1"})
		}
	}
	for _, edits := range cases {
		if _, _, e := GameApply(d, edits); e == nil {
			t.Fatal("default safeguards missing", edits)
		}
		if _, _, e := GameApply(d, edits, true); e != nil {
			t.Fatal("danger not honored", edits, e)
		}
	}
	pending := mustDoc(t, strings.Replace(SyntheticGame("10"), `"pendingOfferPerkIds":[]`, `"pendingOfferPerkIds":["street_smart_king_piggy_damage"]`, 1))
	edits := map[string]string{"/cards/street_smart_king_piggy_damage": "1"}
	if _, _, e := GameApply(pending, edits); e == nil {
		t.Fatal("pending offer allowed by default")
	}
	if _, _, e := GameApply(pending, edits, true); e != nil {
		t.Fatal(e)
	}
	for _, edits := range []map[string]string{{"/skills/smash_damage_1": "2"}, {"/cards/street_smart_king_piggy_damage": "2"}, {"/gadgets/2": "1"}, {"/prestige-items/fake": "3"}, {"/shopData/equippedHammerId": "99"}, {"/moneyBig": "3"}, {"/piggyLevelData/xpValues/0": "999"}} {
		if _, _, e := GameApply(d, edits, true); e == nil {
			t.Fatal("danger expanded format whitelist", edits)
		}
	}
	plan, e := PlanUpgrades(d, nil, "all", "", true)
	if e != nil || len(plan.Edits) != 211 {
		t.Fatal("danger all", e, len(plan.Edits))
	}
	raw, _, e := GameApply(d, plan.Edits, true)
	if e != nil {
		t.Fatal(e)
	}
	after := mustDoc(t, string(raw))
	off, e := PlanUpgrades(after, nil, "off", "smash_damage_1", true)
	if e != nil || len(off.Edits) != 1 {
		t.Fatal("danger toggles cascaded", e)
	}
}
