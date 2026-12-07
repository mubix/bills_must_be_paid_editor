package save

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

type Candidate struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Account  string    `json:"account"`
	Relative string    `json:"relative"`
	Modified time.Time `json:"modified"`
	Size     int64     `json:"size"`
}

var accountPattern = regexp.MustCompile(`^[0-9]{17}$`)

func Hash(b []byte) string { v := sha256.Sum256(b); return hex.EncodeToString(v[:]) }
func Canonical(path string) (string, error) {
	p, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	p, err = filepath.EvalSymlinks(p)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(p)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", errors.New("choose a folder, not a file")
	}
	return filepath.Clean(p), nil
}
func Discover(folder string) ([]Candidate, error) {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	out := []Candidate{}
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, err
	}
	scan := func(dir, account string) error {
		f, e := root.Open(dir)
		if e != nil {
			return e
		}
		defer f.Close()
		items, e := f.ReadDir(-1)
		if e != nil {
			return e
		}
		for _, item := range items {
			name := item.Name()
			if item.Type()&os.ModeSymlink != 0 || item.IsDir() {
				continue
			}
			lower := strings.ToLower(name)
			if !strings.HasPrefix(lower, "save") || !strings.HasSuffix(lower, ".json") {
				continue
			}
			info, e := item.Info()
			if e != nil {
				return e
			}
			if !info.Mode().IsRegular() {
				continue
			}
			rel := filepath.Join(dir, name)
			out = append(out, Candidate{ID: Hash([]byte(filepath.ToSlash(rel))), Name: name, Account: account, Relative: rel, Modified: info.ModTime(), Size: info.Size()})
		}
		return nil
	}
	if err = scan(".", "Selected folder"); err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if entry.IsDir() && accountPattern.MatchString(entry.Name()) {
			if err = scan(entry.Name(), "Steam account "+entry.Name()); err != nil {
				return nil, err
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Modified.Equal(out[j].Modified) {
			return out[i].Relative < out[j].Relative
		}
		return out[i].Modified.After(out[j].Modified)
	})
	return out, nil
}
func readBounded(root *os.Root, path string) ([]byte, error) {
	return readLimit(root, path, MaxFile)
}
func readLimit(root *os.Root, path string, limit int64) ([]byte, error) {
	info, err := root.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("symlinks and non-regular save files are unsupported")
	}
	if info.Size() > limit {
		return nil, errors.New("file exceeds the editor's size safety limit")
	}
	f, err := root.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if int64(len(b)) > limit {
		return nil, errors.New("file grew beyond the safety limit")
	}
	return b, err
}
