package save

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGameCurrencyAndPreservation(t *testing.T) {
	d := mustDoc(t, SyntheticGame("10"))
	raw, c, e := GameApply(d, map[string]string{"/moneyBig": `"999999999999999999999999"`})
	if e != nil || len(c) != 2 {
		t.Fatal(e, c)
	}
	got := mustDoc(t, string(raw))
	if got.Get("/money") != "9223372036854775807" || got.Get("/moneyBig") != `"999999999999999999999999"` {
		t.Fatal("pair mismatch")
	}
	if got.Get("/timestamp") != d.Get("/timestamp") || got.Get("/unrecognized/precision") != "1.230000e-7" {
		t.Fatal("untouched value changed")
	}
	for _, edit := range []map[string]string{{"/money": "20"}, {"/moneyBig": "20"}, {"/moneyBig": `"1.5"`}, {"/moneyBig": `"1e9"`}, {"/moneyBig": `"-1"`}, {"/shopData/equippedHammerId": "7"}, {"/shopData/equippedAccessoryIds/0": "1"}} {
		if _, _, e = GameApply(d, edit); e == nil {
			t.Fatal("invalid write accepted", edit)
		}
	}
}
func TestSkillsCompoundAndUnknownPreservation(t *testing.T) {
	d := mustDoc(t, SyntheticGame("10"))
	edits := map[string]string{"/skills/endurance_stamina_1": "1", "/skills/smash_damage_1": "1"}
	raw, c, e := GameApply(d, edits)
	if e != nil || len(c) != 2 {
		t.Fatal(e, c)
	}
	if !bytes.Contains(raw, []byte(`"precision":1.230000e-7`)) {
		t.Fatal("unknown data changed")
	}
	next := mustDoc(t, string(raw))
	if _, _, e = GameApply(next, map[string]string{"/skills/smash_damage_1": "0"}); e == nil {
		t.Fatal("orphaned prerequisite")
	}
	if _, _, e = GameApply(next, map[string]string{"/skills/smash_damage_1": "0", "/skills/endurance_stamina_1": "0"}); e != nil {
		t.Fatal(e)
	}
	for _, edits := range []map[string]string{{"/skills/endurance_stamina_1": "1"}, {"/skills/smash_damage_1": "2"}, {"/skills/limit_break_damage_1": "1"}, {"/skills/unknown": "1"}} {
		if _, _, e = GameApply(d, edits); e == nil {
			t.Fatal("invalid upgrade accepted", edits)
		}
	}
}
func TestGameFamilyConflictAndRestore(t *testing.T) {
	s := &Store{Folder: t.TempDir(), Backups: t.TempDir()}
	raw := SyntheticGame("10")
	_ = os.WriteFile(filepath.Join(s.Folder, "save.json"), []byte(raw), 0600)
	_ = os.WriteFile(filepath.Join(s.Folder, "save.json.bak"), []byte(raw), 0600)
	l := loaded(t, s)
	if !l.Supported {
		t.Fatal(l.Message)
	}
	bid, e := s.Write(l.Candidate.ID, l.Revision, map[string]string{"/moneyBig": `"900"`}, true)
	if e != nil {
		t.Fatal(e)
	}
	backup, _ := os.ReadFile(filepath.Join(s.Folder, "save.json.bak"))
	if string(backup) != raw {
		t.Fatal("game backup changed on ordinary edit")
	}
	l = loaded(t, s)
	_ = os.WriteFile(filepath.Join(s.Folder, "save.json.tmp"), []byte("pending"), 0600)
	if _, e = s.Write(l.Candidate.ID, l.Revision, map[string]string{"/moneyBig": `"901"`}, true); e == nil {
		t.Fatal("unfinished transfer ignored")
	}
	_ = os.Remove(filepath.Join(s.Folder, "save.json.tmp"))
	l = loaded(t, s)
	if _, e = s.Restore(l.Candidate.ID, bid, l.Revision, true); e != nil {
		t.Fatal(e)
	}
	if loaded(t, s).Document.Get("/moneyBig") != `"10"` {
		t.Fatal("restore failed")
	}
}
func TestGameOutOfRangeAndMissingParent(t *testing.T) {
	raw := strings.Replace(SyntheticGame("10"), `"skillTreeNodes":[]`, `"skillTreeNodes":[{"id":"smash_damage_1","level":7,"mod":"keep"}]`, 1)
	d := mustDoc(t, raw)
	out, _, e := GameApply(d, map[string]string{"/moneyBig": `"11"`})
	if e != nil || !bytes.Contains(out, []byte(`"level":7,"mod":"keep"`)) {
		t.Fatal(e)
	}
	out, _, e = GameApply(d, map[string]string{"/skills/smash_damage_1": "1"})
	if e != nil || !bytes.Contains(out, []byte(`"level":1,"mod":"keep"`)) {
		t.Fatal(e)
	}
	bad := mustDoc(t, strings.Replace(SyntheticGame("10"), `"shopData":`, `"missingShop":`, 1))
	if _, _, e = GameApply(bad, map[string]string{"/moneyBig": `"11"`}); e == nil {
		t.Fatal("missing parent accepted")
	}
}

func TestCorruptPrimaryRecoveryAndBackupVisibility(t *testing.T) {
	s := &Store{Folder: t.TempDir(), Backups: t.TempDir()}
	path := filepath.Join(s.Folder, "save.json")
	original := SyntheticGame("10")
	if e := os.WriteFile(path, []byte(original), 0600); e != nil {
		t.Fatal(e)
	}
	l := loaded(t, s)
	bid, e := s.Write(l.Candidate.ID, l.Revision, map[string]string{"/moneyBig": `"11"`}, true)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(path, []byte("interrupted JSON"), 0600); e != nil {
		t.Fatal(e)
	}
	l = loaded(t, s)
	if l.Supported {
		t.Fatal("corruption accepted")
	}
	backups, e := s.BackupsFor(l.Candidate.ID)
	if e != nil || len(backups) != 1 || !backups[0].Integrity {
		t.Fatal(e, backups)
	}
	p, e := s.RestorePreview(l.Candidate.ID, bid, l.Revision)
	if e != nil || len(p.Files) != 1 {
		t.Fatal(e, p)
	}
	if _, e = s.Restore(l.Candidate.ID, bid, l.Revision, true); e != nil {
		t.Fatal(e)
	}
	got, _ := os.ReadFile(path)
	if string(got) != original {
		t.Fatal("damaged primary did not recover exactly")
	}
	backups, e = s.BackupsFor(l.Candidate.ID)
	if e != nil || len(backups) != 2 {
		t.Fatal("all recovery backups must remain visible", e, len(backups))
	}
	bad := 0
	for _, b := range backups {
		if !b.Integrity {
			bad++
		}
	}
	if bad != 1 {
		t.Fatal("corrupt safety backup incorrectly restorable")
	}
}

func TestCrossScopeLockAndUnknownSlot(t *testing.T) {
	root := t.TempDir()
	account := filepath.Join(root, "70000000000000000")
	if e := os.Mkdir(account, 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(account, "save.json"), []byte(SyntheticGame("10")), 0600); e != nil {
		t.Fatal(e)
	}
	s := &Store{Folder: root, Backups: t.TempDir()}
	l := loaded(t, s)
	unlock, e := s.lock(l.Candidate)
	if e != nil {
		t.Fatal(e)
	}
	defer unlock()
	other := &Store{Folder: account, Backups: s.Backups}
	same := loaded(t, other)
	if _, e = other.Write(same.Candidate.ID, same.Revision, map[string]string{"/moneyBig": `"11"`}, true); e == nil {
		t.Fatal("same target accepted a second lock")
	}
	folder := t.TempDir()
	if e = os.WriteFile(filepath.Join(folder, "save-unknown.json"), []byte(SyntheticGame("10")), 0600); e != nil {
		t.Fatal(e)
	}
	unknown := loaded(t, &Store{Folder: folder, Backups: t.TempDir()})
	if unknown.Supported {
		t.Fatal("unverified slot enabled")
	}
}

func TestCatalogAndUnknownSkills(t *testing.T) {
	if len(skillsCatalog) != 211 {
		t.Fatal("catalog changed without audit")
	}
	editable := 0
	byID := map[string]Skill{}
	for _, s := range skillsCatalog {
		if _, ok := byID[s.ID]; ok {
			t.Fatal("duplicate catalog ID")
		}
		byID[s.ID] = s
		if s.Editable {
			editable++
		}
		if s.Max != 1 {
			t.Fatal("unreviewed cap")
		}
	}
	if editable != 211 {
		t.Fatal("unreviewed writable set")
	}
	for _, s := range skillsCatalog {
		if !s.Editable {
			continue
		}
		if s.Type < 0 || s.Type > 2 || s.Group < 0 || s.Group > 1 {
			t.Fatal("unrecognized node type or group")
		}
		for _, r := range append(s.All, s.Any...) {
			if !byID[r.ID].Editable || r.Level != 1 {
				t.Fatal("unverified prerequisite")
			}
		}
	}
	raw := strings.Replace(SyntheticGame("10"), `"skillTreeNodes":[]`, `"skillTreeNodes":[{"id":"smash_damage_1","level":1},{"id":"modded-id","level":99,"extra":null}]`, 1)
	d := mustDoc(t, raw)
	if _, _, e := GameApply(d, map[string]string{"/skills/smash_damage_1": "0"}); e == nil {
		t.Fatal("removed prerequisite of unknown skill")
	}
	out, _, e := GameApply(d, map[string]string{"/moneyBig": `"11"`})
	if e != nil || !bytes.Contains(out, []byte(`{"id":"modded-id","level":99,"extra":null}`)) {
		t.Fatal("unknown ID not preserved", e)
	}
}

func TestIncompleteGameBackupBlocksWrites(t *testing.T) {
	s := &Store{Folder: t.TempDir(), Backups: t.TempDir()}
	_ = os.WriteFile(filepath.Join(s.Folder, "save.json"), []byte(SyntheticGame("10")), 0600)
	_ = os.WriteFile(filepath.Join(s.Folder, "save.json.bak"), []byte(`{"version":5}`), 0600)
	l := loaded(t, s)
	if l.Supported {
		t.Fatal("incomplete fallback accepted")
	}
	if _, e := s.Write(l.Candidate.ID, l.Revision, map[string]string{"/moneyBig": `"11"`}, true); e == nil {
		t.Fatal("wrote beside incomplete fallback")
	}
}
