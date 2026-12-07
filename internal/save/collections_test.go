package save

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCardsLevelsPrecisionAndDependencies(t *testing.T) {
	d := mustDoc(t, strings.Replace(SyntheticGame("10"), `"perks":[]`, `"perks":[{"id":"street_smart_stamina","level":9,"offerCount":4,"mod":1.2300e-9},{"id":"fictional_mod_card","level":2,"offerCount":1}]`, 1))
	out, c, e := GameApply(d, map[string]string{"/cards/street_smart_attack_speed": "3", "/coins/first_blood": "1"})
	if e != nil || len(c) != 2 {
		t.Fatal(e, c)
	}
	next := mustDoc(t, string(out))
	cards, _ := cardState(next)
	if cards["street_smart_stamina"].Value != "9" || cards["fictional_mod_card"].Value != "2" || cards["street_smart_attack_speed"].Value != "3" || !bytes.Contains(out, []byte(`"mod":1.2300e-9`)) {
		t.Fatal("unrelated card or precision changed")
	}
	if _, _, e := GameApply(d, map[string]string{"/cards/street_smart_stamina": "0"}); e == nil {
		t.Fatal("unknown card dependency ignored")
	}
	base := mustDoc(t, SyntheticGame("10"))
	for _, edits := range []map[string]string{{"/cards/street_smart_attack_speed": "4"}, {"/cards/street_smart_stamina": "true"}, {"/cards/street_smart_stamina": "1.0"}, {"/cards/street_smart_stamina": "-1"}, {"/cards/unknown": "1"}, {"/cards/street_smart_bill_grace_period": "1"}, {"/cards/street_smart_first_smash_berserk": "1"}, {"/coins/first_blood": "true"}, {"/coins/unknown": "1"}, {"/collectionData/totalDropsEarned": "1"}} {
		if raw, _, e := GameApply(base, edits); e == nil || raw != nil {
			t.Fatal("invalid edit accepted", edits, e)
		}
	}
	out, _, e = GameApply(base, map[string]string{"/cards/street_smart_berserk": "1", "/cards/street_smart_first_smash_berserk": "1"})
	if e != nil {
		t.Fatal(e)
	}
	next = mustDoc(t, string(out))
	if _, _, e = GameApply(next, map[string]string{"/cards/street_smart_berserk": "0"}); e == nil {
		t.Fatal("orphaned card")
	}
	if _, _, e = GameApply(next, map[string]string{"/cards/street_smart_berserk": "0", "/cards/street_smart_first_smash_berserk": "0"}); e != nil {
		t.Fatal(e)
	}
	// A known out-of-range level is fixed only by an explicit edit.
	out, _, e = GameApply(d, map[string]string{"/cards/street_smart_stamina": "3"})
	if e != nil {
		t.Fatal(e)
	}
	cards, _ = cardState(mustDoc(t, string(out)))
	if cards["street_smart_stamina"].Value != "3" {
		t.Fatal("explicit fix failed")
	}
}

func TestKingCardsAndUpgradesAtomic(t *testing.T) {
	d := mustDoc(t, SyntheticGame("10"))
	king := "/cards/" + kingCards[0]
	p, e := PlanUpgrades(d, map[string]string{king: "1"}, "all", "")
	if e != nil || len(p.Edits) != 212 {
		t.Fatal(e, len(p.Edits))
	}
	out, _, e := GameApply(d, p.Edits)
	if e != nil {
		t.Fatal(e)
	}
	full := mustDoc(t, string(out))
	if raw, _, e := GameApply(full, map[string]string{king: "0"}); e == nil || raw != nil {
		t.Fatal("removed last King card")
	}
	if _, _, e := GameApply(full, map[string]string{king: "0", "/cards/" + kingCards[1]: "1"}); e != nil {
		t.Fatal("King replacement depends on request order", e)
	}
	off, e := PlanUpgrades(full, map[string]string{king: "0"}, "king-none", "")
	if e != nil || len(off.Edits) != 13 {
		t.Fatal(e, len(off.Edits))
	}
	out, _, e = GameApply(full, off.Edits)
	if e != nil {
		t.Fatal(e)
	}
	after := mustDoc(t, string(out))
	if hasKing(after) {
		t.Fatal("King remains")
	}
	levels, _ := skillState(after)
	for _, s := range skillsCatalog {
		want := "1"
		if s.Group == 1 {
			want = "0"
		}
		if levels[s.ID].Value != want {
			t.Fatal("King-only removal touched regular upgrade", s.ID)
		}
	}
	if _, e = PlanUpgrades(d, nil, "prerequisites", "limit_break_damage_3"); e == nil {
		t.Fatal("King path bypassed card")
	}
	legacy := mustDoc(t, strings.Replace(SyntheticGame("10"), `"perks":[]`, `"perks":[{"id":"street_smart_finale_damage","level":1,"offerCount":5}]`, 1))
	if !hasKing(legacy) {
		t.Fatal("legacy King gate")
	}
	out, _, e = GameApply(legacy, map[string]string{king: "0"})
	if e != nil || !bytes.Contains(out, []byte(`"id":"street_smart_finale_damage","level":0,"offerCount":5`)) {
		t.Fatal("legacy ID rewritten", e)
	}
}

func TestCardHandMissingMalformedPendingAndNoOp(t *testing.T) {
	for _, replacement := range []string{`"perks":null`, `"perks":[{"id":"street_smart_stamina","level":1.0}]`, `"perks":[{"id":"street_smart_stamina","level":1},{"id":"street_smart_stamina","level":2}]`, `"perks":[{"id":"street_smart_finale_damage","level":1},{"id":"street_smart_king_piggy_damage","level":1}]`} {
		d := mustDoc(t, strings.Replace(SyntheticGame("10"), `"perks":[]`, replacement, 1))
		if _, _, e := GameApply(d, map[string]string{"/cards/street_smart_stamina": "1"}); e == nil {
			t.Fatal("malformed hand edited")
		}
		if _, _, e := GameApply(d, map[string]string{"/moneyBig": `"11"`}); e != nil {
			t.Fatal("unrelated edit rejected", e)
		}
	}
	d := mustDoc(t, strings.Replace(SyntheticGame("10"), `"pendingOfferPerkIds":[]`, `"pendingOfferPerkIds":["street_smart_stamina"]`, 1))
	if _, _, e := GameApply(d, map[string]string{"/cards/street_smart_stamina": "1"}); e == nil {
		t.Fatal("pending offer hand edited")
	}
	raw, c, e := GameApply(d, nil)
	if e != nil || len(c) != 0 || !bytes.Equal(raw, d.Raw) {
		t.Fatal("no-op changed bytes", e)
	}
}

func TestCoinsHistoryAndUnknownTokens(t *testing.T) {
	d := mustDoc(t, strings.Replace(SyntheticGame("10"), `"foundCoinIds":[]`, `"foundCoinIds":["mod_\u0063oin", "first_blood"]`, 1))
	out, _, e := GameApply(d, map[string]string{"/coins/first_blood": "0", "/coins/heads_or_tails": "1"})
	if e != nil {
		t.Fatal(e)
	}
	after := mustDoc(t, string(out))
	coins, _ := readList(after, "/collectionData/foundCoinIds", false)
	if coins.Present["first_blood"] || !coins.Present["heads_or_tails"] || !bytes.Contains(out, []byte(`"mod_\u0063oin"`)) {
		t.Fatal("coin membership or unknown token")
	}
	for _, p := range []string{"runsSinceLastDrop", "totalDropsEarned", "totalRunsCompleted", "runWhenFirstPiggyUnlocked"} {
		path := "/collectionData/" + p
		if after.Get(path) != d.Get(path) {
			t.Fatal("historical counter changed")
		}
	}
}

func TestEarlyPaymentRingTransitions(t *testing.T) {
	d := mustDoc(t, SyntheticGame("10"))
	out, c, e := GameApply(d, map[string]string{"/prestige-items/early_payment_speed_ring": "2"})
	if e != nil || len(c) != 3 {
		t.Fatal(e, c)
	}
	started := mustDoc(t, string(out))
	if started.Get("/earlyPaymentData/daysEarlyCollected") != "3" || started.Get("/earlyPaymentData/meterStarted") != "true" {
		t.Fatal("meter not initialized from last early payment")
	}
	out, _, e = GameApply(started, map[string]string{"/prestige-items/early_payment_speed_ring": "0", "/prestige-items/early_payment_damage_ring": "2"})
	if e != nil {
		t.Fatal(e)
	}
	swapped := mustDoc(t, string(out))
	if swapped.Get("/earlyPaymentData/daysEarlyCollected") != "3" {
		t.Fatal("compound swap reset meter")
	}
	out, c, e = GameApply(swapped, map[string]string{"/prestige-items/early_payment_damage_ring": "1"})
	if e != nil || len(c) != 3 {
		t.Fatal(e, c)
	}
	after := mustDoc(t, string(out))
	if after.Get("/earlyPaymentData/daysEarlyCollected") != "0" || after.Get("/earlyPaymentData/meterStarted") != "false" || after.Get("/earlyPaymentData/pendingLootBonus") != "0.0" {
		t.Fatal("meter reset or precision")
	}
	missing := mustDoc(t, strings.Replace(SyntheticGame("10"), `"earlyPaymentData"`, `"unrecognizedMeter"`, 1))
	if _, _, e := GameApply(missing, map[string]string{"/prestige-items/extra_time_ring": "2"}); e == nil {
		t.Fatal("missing meter fabricated")
	}
	unknown := mustDoc(t, strings.Replace(SyntheticGame("10"), `"perks":[]`, `"perks":[{"id":"mod_card","level":1}]`, 1))
	if _, _, e := GameApply(unknown, map[string]string{"/prestige-items/extra_time_ring": "2"}); e == nil {
		t.Fatal("unknown meter dependency ignored")
	}
}

func TestFullCollectionWriteBackupRestore(t *testing.T) {
	s := &Store{Folder: t.TempDir(), Backups: t.TempDir()}
	path := filepath.Join(s.Folder, "save.json")
	original := []byte(SyntheticGame("10"))
	if e := os.WriteFile(path, original, 0600); e != nil {
		t.Fatal(e)
	}
	l := loaded(t, s)
	edits := map[string]string{"/cards/" + kingCards[0]: "1", "/skills/limit_break_damage_1": "1", "/coins/first_blood": "1", "/prestige-items/loot_bracelet": "2", "/gadgets/1": "1"}
	if _, e := s.Write(l.Candidate.ID, l.Revision, edits, false); e == nil {
		t.Fatal("confirmation bypassed")
	}
	bad := map[string]string{}
	for k, v := range edits {
		bad[k] = v
	}
	bad["/cards/street_smart_stamina"] = "4"
	if _, e := s.Write(l.Candidate.ID, l.Revision, bad, true); e == nil {
		t.Fatal("invalid compound write")
	}
	got, _ := os.ReadFile(path)
	if !bytes.Equal(got, original) {
		t.Fatal("failed write changed original")
	}
	backup, e := s.Write(l.Candidate.ID, l.Revision, edits, true)
	if e != nil {
		t.Fatal(e)
	}
	l = loaded(t, s)
	if !hasKing(l.Document) {
		t.Fatal("write missing hand")
	}
	if _, e = s.Restore(l.Candidate.ID, backup, l.Revision, true); e != nil {
		t.Fatal(e)
	}
	got, _ = os.ReadFile(path)
	if !bytes.Equal(got, original) {
		t.Fatal("restore not byte-identical")
	}
}
