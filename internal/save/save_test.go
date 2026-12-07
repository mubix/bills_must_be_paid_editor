package save

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const fixture = `{ "format":"bills-editor-practice-v1", "practice":{"credits":1250.00,"strength":3,"steelOwned":false,"tool":"wood","mode":1}, "unknown":{"id":9007199254740993,"mod":null,"precision":1.230000e-7,"a/b~c":[true,{}]} }`

func mustDoc(t *testing.T, b string) *Document {
	t.Helper()
	d, e := Parse([]byte(b))
	if e != nil {
		t.Fatal(e)
	}
	return d
}
func setup(t *testing.T) *Store {
	t.Helper()
	folder, e := Canonical(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	s := &Store{Folder: folder, Backups: t.TempDir(), Practice: true}
	if e = os.WriteFile(filepath.Join(folder, "save-Été.json"), []byte(fixture), 0600); e != nil {
		t.Fatal(e)
	}
	return s
}
func loaded(t *testing.T, s *Store) Loaded {
	t.Helper()
	list, e := Discover(s.Folder)
	if e != nil || len(list) != 1 {
		t.Fatalf("discovery: %v %v", list, e)
	}
	l, e := s.Load(list[0].ID)
	if e != nil {
		t.Fatal(e)
	}
	return l
}
func TestPreservation(t *testing.T) {
	d := mustDoc(t, fixture)
	out, c, e := PracticeSchema().Apply(d, map[string]string{"/practice/credits": "999999999999999999.0001"})
	if e != nil || len(c) != 1 {
		t.Fatal(e, c)
	}
	want := strings.Replace(fixture, "1250.00", "999999999999999999.0001", 1)
	if string(out) != want {
		t.Fatal("untouched bytes changed")
	}
	if d.Get("/unknown/a~1b~0c/0") != "true" {
		t.Fatal("pointer escaping")
	}
	out, _, e = PracticeSchema().Apply(d, nil)
	if e != nil || !bytes.Equal(out, d.Raw) {
		t.Fatal("round-trip changed bytes")
	}
}
func TestMalformed(t *testing.T) {
	for _, b := range []string{`{"x":1,"x":2}`, `{"x":1,"\u0078":2}`, `[1,]`, `{} trailing`, string([]byte{0xff}), strings.Repeat("[", 70) + "0" + strings.Repeat("]", 70)} {
		if _, e := Parse([]byte(b)); e == nil {
			t.Errorf("accepted %q", b)
		}
	}
}
func TestValidation(t *testing.T) {
	d := mustDoc(t, fixture)
	for _, edits := range []map[string]string{{"/practice/strength": "11"}, {"/practice/strength": "2.5"}, {"/practice/steelOwned": "1"}, {"/practice/mode": "true"}, {"/practice/mode": "3"}, {"/unknown/id": "1"}, {"/practice/credits": "-1"}, {"/practice/credits": "NaN"}, {"/practice/credits": "\"2\""}, {"/practice/tool": `"steel"`}} {
		if _, _, e := PracticeSchema().Apply(d, edits); e == nil {
			t.Errorf("accepted %#v", edits)
		}
	}
	if _, _, e := PracticeSchema().Apply(d, map[string]string{"/practice/tool": `"steel"`, "/practice/steelOwned": "true"}); e != nil {
		t.Fatal(e)
	}
	missing := mustDoc(t, `{"practice":{}}`)
	if _, _, e := PracticeSchema().Apply(missing, map[string]string{"/practice/credits": "3"}); e == nil {
		t.Fatal("fabricated missing field")
	}
}
func TestOutOfRangePreserved(t *testing.T) {
	d := mustDoc(t, strings.Replace(fixture, `"strength":3`, `"strength":300`, 1))
	out, _, e := PracticeSchema().Apply(d, map[string]string{"/practice/credits": "9"})
	if e != nil || !bytes.Contains(out, []byte(`"strength":300`)) {
		t.Fatal(e)
	}
	out, _, e = PracticeSchema().Apply(d, map[string]string{"/practice/strength": "5"})
	if e != nil || !bytes.Contains(out, []byte(`"strength":5`)) {
		t.Fatal(e)
	}
}
func TestWriteRestoreAndConflict(t *testing.T) {
	s := setup(t)
	l := loaded(t, s)
	edits := map[string]string{"/practice/credits": "4200"}
	if _, e := s.Write(l.Candidate.ID, l.Revision, edits, false); e == nil {
		t.Fatal("missing confirmation accepted")
	}
	bid, e := s.Write(l.Candidate.ID, l.Revision, edits, true)
	if e != nil {
		t.Fatal(e)
	}
	after := loaded(t, s)
	if after.Document.Get("/practice/credits") != "4200" {
		t.Fatal("not saved")
	}
	if _, e = s.Write(l.Candidate.ID, l.Revision, edits, true); e == nil {
		t.Fatal("stale save accepted")
	}
	p, e := s.RestorePreview(after.Candidate.ID, bid, after.Revision)
	if e != nil || len(p.Changes) != 1 || len(p.Files) != 1 {
		t.Fatal(e, p)
	}
	if _, e = s.Restore(after.Candidate.ID, bid, after.Revision, true); e != nil {
		t.Fatal(e)
	}
	restored := loaded(t, s)
	if !bytes.Equal(restored.Document.Raw, []byte(fixture)) {
		t.Fatal("restore not exact")
	}
	backups, e := s.BackupsFor(restored.Candidate.ID)
	if e != nil || len(backups) != 2 {
		t.Fatal(e, len(backups))
	}
	if _, e = s.Restore(restored.Candidate.ID, "../escape", restored.Revision, true); e == nil {
		t.Fatal("unsafe backup ID")
	}
}
func TestCompanionConflictAndRollback(t *testing.T) {
	s := setup(t)
	l := loaded(t, s)
	path := filepath.Join(s.Folder, l.Candidate.Relative+".companion")
	if e := os.WriteFile(path, []byte("first"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := s.Write(l.Candidate.ID, l.Revision, map[string]string{"/practice/credits": "2"}, true); e == nil {
		t.Fatal("companion creation unnoticed")
	}
	l = loaded(t, s)
	bid, e := s.Write(l.Candidate.ID, l.Revision, map[string]string{"/practice/credits": "2"}, true)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(path, []byte("second"), 0600); e != nil {
		t.Fatal(e)
	}
	l = loaded(t, s)
	calls := 0
	s.Replace = func(from, to string) error {
		calls++
		if calls == 2 {
			return errors.New("injected replacement failure")
		}
		return ReplaceFile(from, to)
	}
	if _, e = s.Restore(l.Candidate.ID, bid, l.Revision, true); e == nil {
		t.Fatal("injected error ignored")
	}
	after := loaded(t, s)
	if after.Revision != l.Revision {
		t.Fatal("rollback changed original state")
	}
	tmp, _ := filepath.Glob(filepath.Join(s.Folder, ".bills-editor-*.tmp"))
	if len(tmp) != 0 {
		t.Fatal("staging leaked")
	}
}
func TestBackupFailureIntegrityLock(t *testing.T) {
	s := setup(t)
	l := loaded(t, s)
	blocked := filepath.Join(t.TempDir(), "not-a-folder")
	_ = os.WriteFile(blocked, []byte("x"), 0600)
	good := s.Backups
	s.Backups = blocked
	if _, e := s.Write(l.Candidate.ID, l.Revision, map[string]string{"/practice/credits": "2"}, true); e == nil {
		t.Fatal("backup failure ignored")
	}
	if loaded(t, s).Revision != l.Revision {
		t.Fatal("wrote without backup")
	}
	s.Backups = good
	unlock, e := s.lock(l.Candidate)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Write(l.Candidate.ID, l.Revision, map[string]string{"/practice/credits": "2"}, true); e == nil {
		t.Fatal("lock ignored")
	}
	unlock()
	bid, e := s.Write(l.Candidate.ID, l.Revision, map[string]string{"/practice/credits": "2"}, true)
	if e != nil {
		t.Fatal(e)
	}
	dir, _ := s.backupDir()
	raw, _ := os.ReadFile(filepath.Join(dir, bid+".json"))
	var b Backup
	_ = json.Unmarshal(raw, &b)
	b.Snapshot.Files[b.Target] = []byte("tampered")
	raw, _ = json.Marshal(b)
	_ = os.WriteFile(filepath.Join(dir, bid+".json"), raw, 0600)
	current := loaded(t, s)
	if _, e = s.Restore(current.Candidate.ID, bid, current.Revision, true); e == nil {
		t.Fatal("corruption accepted")
	}
}
func TestUnsupportedNeverWrites(t *testing.T) {
	s := setup(t)
	s.Practice = false
	l := loaded(t, s)
	if l.Supported {
		t.Fatal("practice content enabled without practice mode")
	}
	if _, e := s.Write(l.Candidate.ID, l.Revision, map[string]string{"/practice/credits": "3"}, true); e == nil {
		t.Fatal("unverified game write")
	}
	if _, e := s.Restore(l.Candidate.ID, "fake", l.Revision, true); e == nil {
		t.Fatal("unverified restore")
	}
}
func TestDiscoveryScope(t *testing.T) {
	root := t.TempDir()
	account := filepath.Join(root, "76561198000000000")
	_ = os.Mkdir(account, 0700)
	for _, p := range []string{filepath.Join(root, "save.json"), filepath.Join(account, "save2.json"), filepath.Join(root, "world.json"), filepath.Join(root, "save.json.tmp")} {
		_ = os.WriteFile(p, []byte("{}"), 0600)
	}
	list, e := Discover(root)
	if e != nil || len(list) != 2 {
		t.Fatal(e, list)
	}
	inside, e := Discover(account)
	if e != nil || len(inside) != 1 {
		t.Fatal("custom discovery escaped root", e, inside)
	}
	outside := t.TempDir()
	_ = os.WriteFile(filepath.Join(outside, "save.json"), []byte("{}"), 0600)
	if e = os.Symlink(filepath.Join(outside, "save.json"), filepath.Join(root, "save-link.json")); e == nil {
		list, e = Discover(root)
		if e != nil || len(list) != 2 {
			t.Fatal("symlink discovered", e)
		}
	}
}
func FuzzParse(f *testing.F) {
	f.Add([]byte(fixture))
	f.Add([]byte(`{"a":[1,"x",null]}`))
	f.Fuzz(func(t *testing.T, b []byte) {
		d, e := Parse(b)
		if e != nil {
			return
		}
		out, _, e := Schema{}.Apply(d, nil)
		if e != nil || !bytes.Equal(b, out) {
			t.Fatal("round-trip failure")
		}
	})
}
