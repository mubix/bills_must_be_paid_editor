package save

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestUpgradeOrder(t *testing.T) {
	positions := map[string]int{}
	depths := map[string]int{}
	for i, s := range orderedSkills() {
		positions[s.ID] = i
		depths[s.ID] = s.Depth
	}
	if len(positions) != 211 || positions["smash_damage_1"] != 0 {
		t.Fatal("base is not first")
	}
	for _, s := range orderedSkills() {
		for _, r := range append(s.All, s.Any...) {
			if positions[r.ID] >= positions[s.ID] || depths[r.ID] >= s.Depth {
				t.Fatalf("%s precedes prerequisite %s", s.ID, r.ID)
			}
		}
	}
}

func TestUpgradePrerequisitesAndToggleCascade(t *testing.T) {
	d := mustDoc(t, SyntheticGame("10"))
	draft := map[string]string{"/moneyBig": `"20"`}
	if _, e := PlanUpgrades(d, draft, "on", "endurance_stamina_1"); e == nil {
		t.Fatal("single toggle bypasses prerequisites")
	}
	p, e := PlanUpgrades(d, draft, "prerequisites", "endurance_stamina_1")
	if e != nil {
		t.Fatal(e)
	}
	want := map[string]string{"/moneyBig": `"20"`, "/skills/smash_damage_1": "1", "/skills/endurance_stamina_1": "1"}
	if !reflect.DeepEqual(p.Edits, want) || p.Affected != 2 {
		t.Fatal(p)
	}
	if len(draft) != 1 {
		t.Fatal("planner mutated caller draft")
	}
	p, e = PlanUpgrades(d, p.Edits, "off", "smash_damage_1")
	if e != nil || !reflect.DeepEqual(p.Edits, draft) || p.Affected != 2 {
		t.Fatal(e, p)
	}
	if !bytes.Equal(d.Raw, []byte(SyntheticGame("10"))) {
		t.Fatal("planning changed the document")
	}
}

func TestUpgradeAllNoneAndBranch(t *testing.T) {
	d := mustDoc(t, SyntheticGame("10"))
	all, e := PlanUpgrades(d, nil, "all", "")
	if e != nil || len(all.Edits) != 199 {
		t.Fatal(e, len(all.Edits))
	}
	root, e := PlanUpgrades(d, nil, "branch", "smash_damage_1")
	if e != nil || !reflect.DeepEqual(root.Edits, all.Edits) {
		t.Fatal("base branch must reach all supported nodes", e)
	}
	branch, e := PlanUpgrades(d, nil, "branch", "endurance_stamina_1")
	if e != nil {
		t.Fatal(e)
	}
	if branch.Edits["/skills/endurance_stamina_1"] != "1" || branch.Edits["/skills/smash_damage_1"] != "1" || len(branch.Edits) <= 2 || len(branch.Edits) >= 199 {
		t.Fatal("branch did not stay scoped", len(branch.Edits))
	}
	raw, _, e := GameApply(d, all.Edits)
	if e != nil {
		t.Fatal(e)
	}
	saved := mustDoc(t, string(raw))
	none, e := PlanUpgrades(saved, nil, "none", "")
	if e != nil || len(none.Edits) != 199 {
		t.Fatal(e, len(none.Edits))
	}
	for _, v := range none.Edits {
		if v != "0" {
			t.Fatal("None left a supported node enabled")
		}
	}
	out, _, e := GameApply(saved, none.Edits)
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Contains(out, []byte(`"precision":1.230000e-7`)) {
		t.Fatal("unrelated precision changed")
	}
}

func TestUpgradePlannerProtection(t *testing.T) {
	d := mustDoc(t, SyntheticGame("10"))
	for _, x := range []struct{ action, node string }{{"unknown", "smash_damage_1"}, {"on", "unknown"}, {"on", "piggy_collector"}} {
		if _, e := PlanUpgrades(d, nil, x.action, x.node); e == nil {
			t.Fatal("unsafe action accepted", x)
		}
	}
	raw := strings.Replace(SyntheticGame("10"), `"skillTreeNodes":[]`, `"skillTreeNodes":[{"id":"smash_damage_1","level":1},{"id":"unknown_mod","level":4}]`, 1)
	if _, e := PlanUpgrades(mustDoc(t, raw), nil, "none", ""); e == nil {
		t.Fatal("None bypassed unknown dependency protection")
	}

}

func TestUpgradePlannerChecksRevisionAndNeverWrites(t *testing.T) {
	s := &Store{Folder: t.TempDir(), Backups: t.TempDir()}
	path := filepath.Join(s.Folder, "save.json")
	original := []byte(SyntheticGame("10"))
	_ = os.WriteFile(path, original, 0600)
	l := loaded(t, s)
	if _, e := s.PlanUpgrades(l.Candidate.ID, "stale", nil, "all", ""); e == nil {
		t.Fatal("stale plan accepted")
	}
	if _, e := s.PlanUpgrades(l.Candidate.ID, l.Revision, nil, "all", ""); e != nil {
		t.Fatal(e)
	}
	got, _ := os.ReadFile(path)
	if !bytes.Equal(got, original) {
		t.Fatal("planning wrote a file")
	}
	backups, _ := os.ReadDir(s.Backups)
	if len(backups) != 0 {
		t.Fatal("planning created backups")
	}
}
