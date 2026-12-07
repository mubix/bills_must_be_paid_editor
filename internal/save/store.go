package save

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

type Snapshot struct {
	Files    map[string][]byte `json:"files"`
	Revision string            `json:"revision"`
}
type Loaded struct {
	Candidate Candidate    `json:"candidate"`
	Revision  string       `json:"revision"`
	Fields    []FieldValue `json:"fields"`
	Supported bool         `json:"supported"`
	Message   string       `json:"message"`
	Snapshot  Snapshot     `json:"-"`
	Document  *Document    `json:"-"`
}
type FieldValue struct {
	Field
	Value string `json:"value"`
}
type Backup struct {
	ID       string    `json:"id"`
	Created  time.Time `json:"created"`
	Campaign string    `json:"campaign"`
	Target   string    `json:"target"`
	Snapshot Snapshot  `json:"snapshot"`
}
type BackupSummary struct {
	ID        string    `json:"id"`
	Created   time.Time `json:"created"`
	Campaign  string    `json:"campaign"`
	Integrity bool      `json:"integrity"`
	Error     string    `json:"error,omitempty"`
}
type FileChange struct {
	Name   string `json:"name"`
	Action string `json:"action"`
}
type Preview struct {
	Dangerous bool         `json:"dangerous"`
	Changes   []Change     `json:"changes"`
	Files     []FileChange `json:"files"`
}
type Store struct {
	Folder, Backups string
	Practice        bool
	mu              sync.Mutex
	Replace         func(string, string) error
}

func (s *Store) candidate(id string) (Candidate, error) {
	list, err := Discover(s.Folder)
	if err != nil {
		return Candidate{}, err
	}
	for _, c := range list {
		if c.ID == id {
			return c, nil
		}
	}
	return Candidate{}, errors.New("save not found; refresh the list")
}
func revision(files map[string][]byte) string { b, _ := json.Marshal(files); return Hash(b) }
func (s *Store) snapshot(c Candidate) (Snapshot, error) {
	root, err := os.OpenRoot(s.Folder)
	if err != nil {
		return Snapshot{}, err
	}
	defer root.Close()
	files := map[string][]byte{}
	primary, err := readBounded(root, c.Relative)
	if err != nil {
		return Snapshot{}, err
	}
	names := []string{c.Relative}
	if s.Practice && bytes.Contains(primary, []byte(`"bills-editor-practice-v1"`)) {
		names = append(names, c.Relative+".companion")
	} else {
		names = append(names, c.Relative+".bak", c.Relative+".tmp", c.Relative+".heal")
	}
	for _, name := range names {
		b, e := readBounded(root, name)
		if errors.Is(e, os.ErrNotExist) && name != c.Relative {
			files[name] = nil
			continue
		}
		if e != nil {
			return Snapshot{}, e
		}
		files[name] = b
	}
	return Snapshot{files, revision(files)}, nil
}
func (s *Store) load(id string, mode ...bool) (Loaded, error) {
	c, err := s.candidate(id)
	if err != nil {
		return Loaded{}, err
	}
	snap, err := s.snapshot(c)
	if err != nil {
		return Loaded{}, err
	}
	l := Loaded{Candidate: c, Revision: snap.Revision, Fields: []FieldValue{}, Snapshot: snap, Message: "This game's save fields are not yet verified. Editing and restore are disabled; your files remain unchanged."}
	doc, err := Parse(snap.Files[c.Relative])
	if err != nil {
		l.Message = err.Error() + ". This file is read-only."
		return l, nil
	}
	l.Document = doc
	if doc.Get("/version") == "5" {
		l.Fields = GameFields(doc, mode...)
		if err := GameCompatible(doc); err != nil {
			l.Message = err.Error() + ". This save is read-only."
		} else {
			l.Supported = true
			l.Message = "Save version 5. Edit money, equipment, upgrades, cards, coins, shop items and pigs. Story progress and achievements are preserved."
		}
		if !knownSlot(c.Name) {
			l.Supported = false
			l.Message = "Unrecognized slot filename. Only save.json, save2.json and save3.json are supported."
		}
		for _, suffix := range []string{".tmp", ".heal"} {
			if snap.Files[c.Relative+suffix] != nil {
				l.Supported = false
				l.Message = "An unfinished game save or recovery file exists (" + suffix + "). Let the game finish recovery, close it, wait for cloud sync, then reload."
			}
		}
		if backup := snap.Files[c.Relative+".bak"]; backup != nil {
			b, e := Parse(backup)
			if e != nil || GameCompatible(b) != nil {
				l.Supported = false
				l.Message = "The game's .bak file is corrupt or belongs to an unsupported save version. Resolve the save family in the game before editing."
			}
		}
	}
	if s.Practice && doc.Get("/format") == `"bills-editor-practice-v1"` {
		l.Supported = true
		l.Message = "Practice campaign. All fields and limits are fictional; this does not change a game save."
		for _, f := range PracticeSchema().Fields {
			if v := doc.Get(f.ID); v != "" {
				l.Fields = append(l.Fields, FieldValue{f, v})
			}
		}
	}
	return l, nil
}
func (s *Store) Load(id string, mode ...bool) (Loaded, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.load(id, mode...)
}
func (s *Store) Review(id, rev string, edits map[string]string, mode ...bool) (Preview, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, err := s.load(id)
	if err != nil {
		return Preview{}, err
	}
	if !l.Supported {
		return Preview{}, errors.New(l.Message)
	}
	if rev != l.Revision {
		return Preview{}, errors.New("files changed since loading; reload before reviewing")
	}
	_, changes, err := s.apply(l.Document, edits, mode...)
	return Preview{Dangerous: dangerous(mode), Changes: changes, Files: []FileChange{}}, err
}
func within(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
func (s *Store) backupDir() (string, error) {
	if err := os.MkdirAll(s.Backups, 0700); err != nil {
		return "", err
	}
	base, err := Canonical(s.Backups)
	if err != nil {
		return "", err
	}
	folder, err := Canonical(s.Folder)
	if err != nil {
		return "", err
	}
	if within(folder, base) || within(base, folder) {
		return "", errors.New("backup location must be outside the save folder")
	}
	dir := filepath.Join(base, Hash([]byte(strings.ToLower(folder)))[:24])
	if err = os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	return dir, nil
}
func (s *Store) lock(c Candidate) (func(), error) {
	dir, err := s.backupDir()
	if err != nil {
		return nil, err
	}
	target, err := filepath.EvalSymlinks(filepath.Join(s.Folder, c.Relative))
	if err != nil {
		return nil, err
	}
	target, err = filepath.Abs(target)
	if err != nil {
		return nil, err
	}
	if runtime.GOOS == "windows" {
		target = strings.ToLower(target)
	}
	// The same file must share a lock when opened through the account or FullGame folder.
	path := filepath.Join(filepath.Dir(dir), Hash([]byte(target))+".lock")
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return nil, fmt.Errorf("another write or an interrupted editor holds %s; close other editors before removing a stale lock", path)
	}
	f.Close()
	return func() { _ = os.Remove(path) }, nil
}
func (s *Store) backup(l Loaded) (string, error) {
	dir, err := s.backupDir()
	if err != nil {
		return "", err
	}
	b := Backup{Created: time.Now().UTC(), Campaign: l.Candidate.Name, Target: l.Candidate.Relative, Snapshot: l.Snapshot}
	b.ID = b.Created.Format("20060102T150405.000000000Z") + "-" + l.Revision[:12]
	data, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, b.ID+".json")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return "", err
	}
	stored, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(data, stored) {
		return "", errors.New("backup verification failed; save was not changed")
	}
	return b.ID, nil
}
func (s *Store) Write(id, rev string, edits map[string]string, confirmed bool, mode ...bool) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !confirmed {
		return "", errors.New("confirm the game is closed and cloud syncing has finished")
	}
	l, err := s.load(id)
	if err != nil {
		return "", err
	}
	if !l.Supported {
		return "", errors.New(l.Message)
	}
	if l.Revision != rev {
		return "", errors.New("save or companion changed; reload and review again")
	}
	data, changes, err := s.apply(l.Document, edits, mode...)
	if err != nil {
		return "", err
	}
	if len(changes) == 0 {
		return "", errors.New("no changes to save")
	}
	unlock, err := s.lock(l.Candidate)
	if err != nil {
		return "", err
	}
	defer unlock()
	bID, err := s.backup(l)
	if err != nil {
		return "", fmt.Errorf("cannot create backup; nothing was saved: %w", err)
	}
	next := Snapshot{Files: map[string][]byte{}}
	for name, b := range l.Snapshot.Files {
		next.Files[name] = b
	}
	next.Files[l.Candidate.Relative] = data
	return bID, s.replace(l, next)
}
func (s *Store) replace(l Loaded, next Snapshot) error {
	current, err := s.snapshot(l.Candidate)
	if err != nil {
		return err
	}
	if current.Revision != l.Revision {
		return errors.New("files changed during backup; nothing was saved")
	}
	names := []string{}
	for n, b := range next.Files {
		if !bytes.Equal(b, l.Snapshot.Files[n]) || (b == nil) != (l.Snapshot.Files[n] == nil) {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	replace := s.Replace
	if replace == nil {
		replace = ReplaceFile
	}
	done := []string{}
	for _, name := range names {
		if err = writeReplacement(s.Folder, name, next.Files[name], replace); err != nil {
			var rollback error
			for i := len(done) - 1; i >= 0; i-- {
				if e := writeReplacement(s.Folder, done[i], l.Snapshot.Files[done[i]], ReplaceFile); e != nil {
					rollback = e
				}
			}
			if rollback != nil {
				return fmt.Errorf("write failed (%v) and rollback failed (%v); use the verified backup to recover", err, rollback)
			}
			return fmt.Errorf("write failed; previous replacements were rolled back: %w", err)
		}
		done = append(done, name)
	}
	return nil
}
func writeReplacement(folder, name string, data []byte, replace func(string, string) error) error {
	if !filepath.IsLocal(name) {
		return errors.New("target escaped selected folder")
	}
	// Compare resolved paths on both sides: Windows temp folders can arrive in
	// 8.3 form, while resolving the target's parent expands that alias.
	root, err := Canonical(folder)
	if err != nil {
		return err
	}
	target := filepath.Join(root, name)
	parent, err := Canonical(filepath.Dir(target))
	if err != nil {
		return err
	}
	if !within(root, parent) {
		return errors.New("target escaped selected folder")
	}
	target = filepath.Join(parent, filepath.Base(target))
	info, err := os.Lstat(target)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err == nil && !info.Mode().IsRegular() {
		return errors.New("target is not a regular file")
	}
	if data == nil {
		err = os.Remove(target)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	// Staging uses a unique non-save filename on the target filesystem. Backups are elsewhere.
	f, err := os.CreateTemp(parent, ".bills-editor-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if info != nil {
		err = f.Chmod(info.Mode().Perm())
	}
	if err == nil {
		_, err = f.Write(data)
	}
	if err == nil {
		err = f.Sync()
	}
	ce := f.Close()
	if err == nil {
		err = ce
	}
	if err != nil {
		return err
	}
	return replace(tmp, target)
}
func (s *Store) readBackup(id string, l Loaded) (Backup, error) {
	if filepath.Base(id) != id || strings.ContainsAny(id, "/\\:") || len(id) > 100 {
		return Backup{}, errors.New("invalid backup ID")
	}
	dir, err := s.backupDir()
	if err != nil {
		return Backup{}, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return Backup{}, err
	}
	defer root.Close()
	raw, err := readLimit(root, id+".json", 48<<20)
	if err != nil {
		return Backup{}, err
	}
	var b Backup
	if err = json.Unmarshal(raw, &b); err != nil {
		return b, err
	}
	if b.ID != id || b.Target != l.Candidate.Relative || b.Snapshot.Revision != revision(b.Snapshot.Files) || len(b.Snapshot.Files) != len(l.Snapshot.Files) {
		return b, errors.New("backup integrity or file pairing check failed")
	}
	for name := range l.Snapshot.Files {
		if _, ok := b.Snapshot.Files[name]; !ok {
			return b, errors.New("backup companion pairing is incomplete")
		}
	}
	doc, err := Parse(b.Snapshot.Files[b.Target])
	if err != nil {
		return b, errors.New("unsupported backup format")
	}
	if !(s.Practice && doc.Get("/format") == `"bills-editor-practice-v1"`) {
		if err = GameCompatible(doc); err != nil {
			return b, err
		}
		for _, suffix := range []string{".tmp", ".heal"} {
			if b.Snapshot.Files[b.Target+suffix] != nil {
				return b, errors.New("backup contains an unfinished game recovery file")
			}
		}
		if raw := b.Snapshot.Files[b.Target+".bak"]; raw != nil {
			paired, e := Parse(raw)
			if e != nil || GameCompatible(paired) != nil {
				return b, errors.New("backup contains an incompatible game fallback file")
			}
		}
	}
	return b, nil
}
func (s *Store) BackupsFor(id string) ([]BackupSummary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, err := s.load(id)
	if err != nil {
		return nil, err
	}
	out := []BackupSummary{}
	dir, err := s.backupDir()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		bid := strings.TrimSuffix(e.Name(), ".json")
		b, e := s.readBackup(bid, l)
		if e == nil {
			out = append(out, BackupSummary{ID: b.ID, Created: b.Created, Campaign: b.Campaign, Integrity: true})
		} else if b.Target == "" || b.Target == l.Candidate.Relative {
			out = append(out, BackupSummary{ID: bid, Created: b.Created, Campaign: l.Candidate.Name, Integrity: false, Error: e.Error()})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Created.After(out[j].Created) })
	return out, nil
}
func (s *Store) restorePreview(l Loaded, b Backup) Preview {
	p := Preview{Changes: []Change{}, Files: []FileChange{}}
	d, _ := Parse(b.Snapshot.Files[b.Target])
	names := map[string]string{}
	for _, f := range GameFields(d) {
		names[f.ID] = f.Name
	}
	for _, f := range PracticeSchema().Fields {
		names[f.ID] = f.Name
	}
	keys := map[string]bool{}
	if l.Document != nil {
		for key := range l.Document.Values {
			keys[key] = true
		}
	}
	for key := range d.Values {
		keys[key] = true
	}
	for key := range keys {
		before := "(unreadable)"
		if l.Document != nil {
			before = l.Document.Get(key)
			if before == "" {
				before = "(missing)"
			}
		}
		after := d.Get(key)
		if after == "" {
			after = "(removed)"
		}
		if before != after {
			name := names[key]
			if name == "" {
				name = key
			}
			p.Changes = append(p.Changes, Change{key, name, before, after})
		}
	}
	sort.Slice(p.Changes, func(i, j int) bool { return p.Changes[i].ID < p.Changes[j].ID })
	for name, after := range b.Snapshot.Files {
		before := l.Snapshot.Files[name]
		if !bytes.Equal(before, after) || (before == nil) != (after == nil) {
			action := "Replace"
			if after == nil {
				action = "Remove"
			} else if before == nil {
				action = "Create"
			}
			p.Files = append(p.Files, FileChange{name, action})
		}
	}
	sort.Slice(p.Files, func(i, j int) bool { return p.Files[i].Name < p.Files[j].Name })
	return p
}
func (s *Store) RestorePreview(id, bid, rev string) (Preview, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, err := s.load(id)
	if err != nil {
		return Preview{}, err
	}
	if err := restorable(l); err != nil {
		return Preview{}, err
	}
	if l.Revision != rev {
		return Preview{}, errors.New("files changed; reload before restoring")
	}
	b, err := s.readBackup(bid, l)
	if err != nil {
		return Preview{}, err
	}
	return s.restorePreview(l, b), nil
}
func (s *Store) Restore(id, bid, rev string, confirmed bool) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !confirmed {
		return "", errors.New("confirm the game is closed and cloud syncing has finished")
	}
	l, err := s.load(id)
	if err != nil {
		return "", err
	}
	if err := restorable(l); err != nil {
		return "", err
	}
	if l.Revision != rev {
		return "", errors.New("files changed; reload before restoring")
	}
	b, err := s.readBackup(bid, l)
	if err != nil {
		return "", err
	}
	unlock, err := s.lock(l.Candidate)
	if err != nil {
		return "", err
	}
	defer unlock()
	safety, err := s.backup(l)
	if err != nil {
		return "", err
	}
	return safety, s.replace(l, b.Snapshot)
}
func knownSlot(name string) bool {
	switch strings.ToLower(name) {
	case "save.json", "save2.json", "save3.json":
		return true
	}
	return false
}
func restorable(l Loaded) error {
	if l.Supported {
		return nil
	}
	if !knownSlot(l.Candidate.Name) {
		return errors.New(l.Message)
	}
	for _, suffix := range []string{".tmp", ".heal"} {
		if l.Snapshot.Files[l.Candidate.Relative+suffix] != nil {
			return errors.New(l.Message)
		}
	}
	if l.Document != nil && l.Document.Get("/version") != "5" {
		return errors.New("restore cannot overwrite an unsupported save version")
	}
	// A damaged version-5 primary can be recovered only from a verified, paired backup.
	return nil
}
