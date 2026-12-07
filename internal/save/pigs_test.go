package save

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestPigThresholdsAndOrdering(t *testing.T) {
	for i, xp := range pigXP {
		if got := pigLevel(stringInt(xp)); got != i {
			t.Fatalf("XP %d level %d", xp, got)
		}
		if i > 0 && pigLevel(stringInt(xp-1)) != i-1 {
			t.Fatal("threshold boundary")
		}
	}
	d := mustDoc(t, SyntheticGame("10"))
	plan, e := PlanPigs(d, nil, "set", "pinata", "4")
	if e != nil {
		t.Fatal(e)
	}
	if plan.Edits["/pigs/el_gringo"] != "base" || plan.Edits["/pigs/woody"] != "base" {
		t.Fatal("missing earlier unlocks", plan)
	}
	raw, _, e := GameApply(d, plan.Edits)
	if e != nil {
		t.Fatal(e)
	}
	after := mustDoc(t, string(raw))
	s, e := readPigs(after)
	if e != nil {
		t.Fatal(e)
	}
	if s.XP.ByID["pinata"] != "215" || pigValue(pigs[1], s) != "base" || strings.Join(s.Pending.Keys, ",") != "el_gringo,woody,pinata" {
		t.Fatal("incorrect pig serialization", s)
	}
	all, e := PlanPigs(after, nil, "level", "", "10")
	if e != nil {
		t.Fatal(e)
	}
	raw, _, e = GameApply(after, all.Edits)
	if e != nil {
		t.Fatal(e)
	}
	after = mustDoc(t, string(raw))
	s, _ = readPigs(after)
	if len(s.Unlock.IDs.Keys) != 16 || len(s.XP.IDs.Keys) != 15 || s.XP.ByID["goldie"] != "4025" || s.Pending.Present["sentinel_trophy"] {
		t.Fatal("bulk maximum / milestone error")
	}
	none, e := PlanPigs(after, nil, "none", "", "")
	if e != nil {
		t.Fatal(e)
	}
	raw, _, e = GameApply(after, none.Edits)
	if e != nil {
		t.Fatal(e)
	}
	s, _ = readPigs(mustDoc(t, string(raw)))
	if len(s.Unlock.IDs.Keys) != 0 || len(s.Ever.Keys) != 16 || s.XP.ByID["goldie"] != "4025" || s.XP.ByID["normalito"] != "4025" {
		t.Fatal("locking destroyed history or default pig")
	}
}
func stringInt(n int) string { return strconv.Itoa(n) }

func TestPigGatesCompoundAndDanger(t *testing.T) {
	d := mustDoc(t, strings.Replace(SyntheticGame("10"), `"billsPaidThisCycle":15`, `"billsPaidThisCycle":0`, 1))
	if _, e := PlanPigs(d, nil, "all", "", ""); e == nil {
		t.Fatal("bill gates bypassed")
	}
	if _, _, e := GameApply(d, map[string]string{"/pigs/woody": "2"}); e == nil {
		t.Fatal("order bypassed")
	}
	if _, _, e := GameApply(d, map[string]string{"/pigs/el_gringo": "1", "/pigs/woody": "2"}); e != nil {
		t.Fatal("valid compound rejected", e)
	}
	raw, _, e := GameApply(d, map[string]string{"/pigs/goldie": "10"}, true)
	if e != nil {
		t.Fatal(e)
	}
	s, _ := readPigs(mustDoc(t, string(raw)))
	if !s.Unlock.IDs.Present["goldie"] || s.Unlock.IDs.Present["el_gringo"] {
		t.Fatal("danger should not fill prerequisites")
	}
	for _, v := range []string{"11", "-1", "true", "1.0", "01", "9999999999999999"} {
		if _, _, e := GameApply(d, map[string]string{"/pigs/woody": v}, true); e == nil {
			t.Fatal("invalid dangerous level", v)
		}
	}
	for _, id := range []string{"sentinel_loan", "boss_giant", "unknown"} {
		if _, _, e := GameApply(d, map[string]string{"/pigs/" + id: "1"}, true); e == nil {
			t.Fatal("unknown/story ID editable", id)
		}
	}
	if _, _, e := GameApply(d, map[string]string{"/pigs/sentinel_trophy": "10"}, true); e == nil {
		t.Fatal("milestone given XP")
	}
}
func TestPigPreservationAndMalformed(t *testing.T) {
	text := strings.Replace(SyntheticGame("10"), `"piggyIds":["normalito"],"xpValues":[27]`, `"piggyIds":["normalito","mod\\u005fpig","el_gringo"],"xpValues":[27,2147483647,-4],"mod":{"exact":1.200e-7}`, 1)
	// Use a genuine JSON escape in an unknown ID, retained exactly when arrays change.
	text = strings.Replace(text, `mod\\u005fpig`, `mod\u005fpig`, 1)
	text = strings.Replace(text, `"unlockedPiggyIds":[],"runsSinceUnlock":[]`, `"unlockedPiggyIds":["el_gringo","mod_unlock"],"runsSinceUnlock":[23,82]`, 1)
	d := mustDoc(t, text)
	raw, _, e := GameApply(d, nil)
	if e != nil || !bytes.Equal(raw, d.Raw) {
		t.Fatal("no-op changed bytes", e)
	}
	raw, _, e = GameApply(d, map[string]string{"/pigs/normalito": "2"})
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Contains(raw, []byte(`"mod\u005fpig"`)) || !bytes.Contains(raw, []byte(`"xpValues":[55,2147483647,-4]`)) || !bytes.Contains(raw, []byte(`1.200e-7`)) {
		t.Fatal("unknown or out-of-range data changed")
	}
	raw, _, e = GameApply(d, map[string]string{"/pigs/el_gringo": "1"})
	if e != nil {
		t.Fatal(e)
	}
	s, _ := readPigs(mustDoc(t, string(raw)))
	if s.XP.ByID["el_gringo"] != "20" || s.Unlock.ByID["mod_unlock"] != "82" {
		t.Fatal("explicit fix or pairing failed")
	}
	for _, bad := range []string{
		strings.Replace(text, `[27,2147483647,-4]`, `[27]`, 1),
		strings.Replace(text, `[27,2147483647,-4]`, `[27,2147483647,1.5]`, 1),
		strings.Replace(text, `"piggyIds"`, `"missingIds"`, 1),
		strings.Replace(text, `"el_gringo","mod_unlock"`, `"el_gringo","el_gringo"`, 1),
	} {
		d := mustDoc(t, bad)
		if _, _, e := GameApply(d, map[string]string{"/pigs/normalito": "2"}, true); e == nil {
			t.Fatal("malformed arrays editable")
		}
		if _, _, e := GameApply(d, map[string]string{"/moneyBig": `"11"`}); e != nil {
			t.Fatal("unrelated edit should preserve malformed pig data", e)
		}
	}
}
func TestPigCascadeFillAndXPPrecision(t *testing.T) {
	d := mustDoc(t, strings.Replace(SyntheticGame("10"), `"currentFill":0.0`, `"currentFill":123.7500`, 1))
	plan, e := PlanPigs(d, nil, "all", "", "")
	if e != nil {
		t.Fatal(e)
	}
	raw, changes, e := GameApply(d, plan.Edits)
	if e != nil {
		t.Fatal(e)
	}
	after := mustDoc(t, string(raw))
	if after.Get(pigUnlock+"currentFill") != "0.0" {
		t.Fatal("stale fill retained")
	}
	found := false
	for _, c := range changes {
		if c.ID == pigUnlock+"currentFill" {
			found = true
		}
	}
	if !found {
		t.Fatal("derived fill absent from review")
	}
	plan, e = PlanPigs(after, nil, "set", "woody", "0")
	if e != nil {
		t.Fatal(e)
	}
	if plan.Edits["/pigs/sentinel_trophy"] != "0" || plan.Edits["/pigs/el_gringo"] != "" {
		t.Fatal("wrong cascade")
	}
	plan, e = PlanPigs(after, nil, "set", "woody", "0", true)
	if e != nil {
		t.Fatal(e)
	}
	if len(plan.Edits) != 1 {
		t.Fatal("danger cascaded")
	}
	raw, _, e = GameApply(d, map[string]string{"/pigs/normalito": "1"})
	if e != nil || !bytes.Equal(raw, d.Raw) {
		t.Fatal("same level rounded existing XP", e)
	}
}
func TestDangerKeepsDiskSafety(t *testing.T) {
	s := &Store{Folder: t.TempDir(), Backups: t.TempDir()}
	name := filepath.Join(s.Folder, "save.json")
	original := []byte(SyntheticGame("10"))
	if e := os.WriteFile(name, original, 0600); e != nil {
		t.Fatal(e)
	}
	l := loaded(t, s)
	edits := map[string]string{"/pigs/goldie": "10", "/skills/limit_break_damage_1": "1"}
	if _, e := s.Write(l.Candidate.ID, l.Revision, edits, false, true); e == nil {
		t.Fatal("confirmation bypassed")
	}
	preview, e := s.Review(l.Candidate.ID, l.Revision, edits, true)
	if e != nil || !preview.Dangerous {
		t.Fatal("unsafe review not marked", e)
	}
	if e := os.WriteFile(name, []byte(SyntheticGame("11")), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := s.Write(l.Candidate.ID, l.Revision, edits, true, true); e == nil {
		t.Fatal("conflict bypassed")
	}
	if e := os.WriteFile(name, original, 0600); e != nil {
		t.Fatal(e)
	}
	l = loaded(t, s)
	bid, e := s.Write(l.Candidate.ID, l.Revision, edits, true, true)
	if e != nil {
		t.Fatal(e)
	}
	l = loaded(t, s)
	if _, e = s.Restore(l.Candidate.ID, bid, l.Revision, true); e != nil {
		t.Fatal(e)
	}
	restored, _ := os.ReadFile(name)
	if !bytes.Equal(restored, original) {
		t.Fatal("unsafe change not recoverable")
	}
	bad := filepath.Join(t.TempDir(), "not-a-folder")
	_ = os.WriteFile(bad, []byte("x"), 0600)
	s.Backups = bad
	l = loaded(t, s)
	if _, e := s.Write(l.Candidate.ID, l.Revision, edits, true, true); e == nil {
		t.Fatal("backup failure ignored")
	}
	unchanged, _ := os.ReadFile(name)
	if !bytes.Equal(unchanged, original) {
		t.Fatal("failed backup altered save")
	}
}
