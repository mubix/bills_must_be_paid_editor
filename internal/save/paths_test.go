package save

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// Exercise discovery, backup, replacement and restore using the caller's folder
// spelling. Callers must not have to canonicalize a Store's path themselves.
func checkStoreFolder(t *testing.T, folder string) {
	t.Helper()
	account := filepath.Join(folder, "76561198000000000")
	if err := os.Mkdir(account, 0700); err != nil {
		t.Fatal(err)
	}
	original := []byte(SyntheticGame("10"))
	for _, name := range []string{"SaVe2.json", "SaVe2.json.bak"} {
		if err := os.WriteFile(filepath.Join(account, name), original, 0600); err != nil {
			t.Fatal(err)
		}
	}
	s := &Store{Folder: folder, Backups: t.TempDir()}
	before := loaded(t, s)
	backup, err := s.Write(before.Candidate.ID, before.Revision, map[string]string{"/moneyBig": `"11"`}, true)
	if err != nil {
		t.Fatal(err)
	}
	after := loaded(t, s)
	if after.Document.Get("/moneyBig") != `"11"` {
		t.Fatal("save did not update")
	}
	if !bytes.Equal(after.Snapshot.Files[after.Candidate.Relative+".bak"], original) {
		t.Fatal("ordinary edit changed companion")
	}
	backups, err := s.BackupsFor(after.Candidate.ID)
	if err != nil || len(backups) != 1 || !backups[0].Integrity {
		t.Fatalf("backup integrity: %v, %v", backups, err)
	}
	if _, err = s.Restore(after.Candidate.ID, backup, after.Revision, true); err != nil {
		t.Fatal(err)
	}
	if restored := loaded(t, s); restored.Revision != before.Revision {
		t.Fatal("restore changed original file family")
	}
	staging, err := filepath.Glob(filepath.Join(account, ".bills-editor-*.tmp"))
	if err != nil || len(staging) != 0 {
		t.Fatalf("staging files leaked: %v, %v", staging, err)
	}
}

func TestStoreFolderAliases(t *testing.T) {
	for _, spelling := range []string{"original", "relative", "symlink"} {
		t.Run(spelling, func(t *testing.T) {
			folder := filepath.Join(t.TempDir(), "Selected folder Été")
			if err := os.Mkdir(folder, 0700); err != nil {
				t.Fatal(err)
			}
			switch spelling {
			case "relative":
				wd, err := os.Getwd()
				if err != nil {
					t.Fatal(err)
				}
				folder, err = filepath.Rel(wd, folder)
				if err != nil {
					t.Skipf("working directory and temporary folder have different volumes: %v", err)
				}
			case "symlink":
				alias := filepath.Join(t.TempDir(), "Selected folder alias")
				if err := os.Symlink(folder, alias); err != nil {
					t.Skipf("directory symlinks unavailable: %v", err)
				}
				folder = alias
			}
			checkStoreFolder(t, folder)
		})
	}
}

func TestWriteReplacementConfinement(t *testing.T) {
	for _, escape := range []string{"traversal", "absolute", "directory symlink", "file symlink"} {
		t.Run(escape, func(t *testing.T) {
			base := t.TempDir()
			folder := filepath.Join(base, "selected")
			// A shared prefix is not enough to establish containment.
			outside := filepath.Join(base, "selected-other")
			for _, dir := range []string{folder, outside} {
				if err := os.Mkdir(dir, 0700); err != nil {
					t.Fatal(err)
				}
			}
			victim := filepath.Join(outside, "save.json")
			original := []byte("outside file must be preserved")
			if err := os.WriteFile(victim, original, 0600); err != nil {
				t.Fatal(err)
			}
			var name string
			switch escape {
			case "traversal":
				name = filepath.Join("..", "selected-other", "save.json")
			case "absolute":
				name = victim
			case "directory symlink":
				if err := os.Symlink(outside, filepath.Join(folder, "76561198000000000")); err != nil {
					t.Skipf("directory symlinks unavailable: %v", err)
				}
				name = filepath.Join("76561198000000000", "save.json")
			case "file symlink":
				name = "save.json"
				if err := os.Symlink(victim, filepath.Join(folder, name)); err != nil {
					t.Skipf("file symlinks unavailable: %v", err)
				}
			}
			// The same confinement applies to replacements and restore removals.
			for _, data := range [][]byte{[]byte("replacement"), nil} {
				called := false
				err := writeReplacement(folder, name, data, func(from, to string) error {
					called = true
					return ReplaceFile(from, to)
				})
				if err == nil || called {
					t.Fatalf("unsafe target reached replacement: called=%v, err=%v", called, err)
				}
				got, err := os.ReadFile(victim)
				if err != nil || !bytes.Equal(got, original) {
					t.Fatalf("outside file changed: %v", err)
				}
			}
		})
	}
}
