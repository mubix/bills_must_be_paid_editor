// package builds and audits the two Windows distribution archives.
package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"debug/pe"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

var documents = []string{"README.md", "LICENSE", "docs/SAVE_FORMAT.md", "docs/screenshots/editor-desktop.png", "docs/screenshots/review.png", "docs/screenshots/editor-mobile.png", "docs/screenshots/upgrades.png", "docs/screenshots/cards.png", "docs/screenshots/shop.png", "docs/screenshots/pigs.png", "docs/screenshots/hammers.png", "docs/screenshots/experimental-review.png"}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run() error {
	build := flag.String("build", "local-preview", "Embedded build identifier")
	version := flag.String("version", "0.3.0-preview", "Visible editor version")
	out := flag.String("out", "dist", "Output directory")
	flag.Parse()
	valid := regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)
	if !valid.MatchString(*build) || !valid.MatchString(*version) {
		return fmt.Errorf("invalid version or build identifier")
	}
	if err := os.MkdirAll(*out, 0755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "bills-package-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	checksums := []string{}
	for _, arch := range []string{"amd64", "arm64"} {
		exe := filepath.Join(tmp, "BillsMustBePaidEditor.exe")
		cmd := exec.Command("go", "build", "-trimpath", "-buildvcs=false", "-ldflags", "-s -w -X billseditor/internal/app.Version="+*version+" -X billseditor/internal/app.Build="+*build, "-o", exe, "./cmd/bills-editor")
		cmd.Env = append(os.Environ(), "GOOS=windows", "GOARCH="+arch, "CGO_ENABLED=0")
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err = cmd.Run(); err != nil {
			return err
		}
		binary, err := os.ReadFile(exe)
		if err != nil {
			return err
		}
		pf, err := pe.NewFile(bytes.NewReader(binary))
		if err != nil {
			return err
		}
		machine := uint16(pe.IMAGE_FILE_MACHINE_AMD64)
		if arch == "arm64" {
			machine = pe.IMAGE_FILE_MACHINE_ARM64
		}
		if pf.Machine != machine {
			return fmt.Errorf("wrong PE architecture for %s", arch)
		}
		pf.Close()
		contents := map[string][]byte{"BillsMustBePaidEditor.exe": binary}
		for _, name := range documents {
			b, e := os.ReadFile(name)
			if e != nil {
				return e
			}
			contents[name] = b
		}
		var buffer bytes.Buffer
		z := zip.NewWriter(&buffer)
		names := []string{}
		for name := range contents {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			h := &zip.FileHeader{Name: name, Method: zip.Deflate}
			h.SetModTime(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
			h.SetMode(0644)
			w, e := z.CreateHeader(h)
			if e != nil {
				return e
			}
			if _, e = w.Write(contents[name]); e != nil {
				return e
			}
		}
		if err = z.Close(); err != nil {
			return err
		}
		data := buffer.Bytes()
		r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return err
		}
		if len(r.File) != len(contents) {
			return fmt.Errorf("package manifest mismatch")
		}
		for _, f := range r.File {
			rd, e := f.Open()
			if e != nil {
				return e
			}
			b, e := io.ReadAll(rd)
			rd.Close()
			if e != nil || !bytes.Equal(b, contents[f.Name]) {
				return fmt.Errorf("package content mismatch: %s", f.Name)
			}
		}
		name := "bills-editor-windows-" + arch + ".zip"
		if err = os.WriteFile(filepath.Join(*out, name), data, 0644); err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		checksums = append(checksums, fmt.Sprintf("%x  %s", sum, name))
		fmt.Printf("Verified %s: PE %s, %d explicit entries, %d bytes\n", name, arch, len(names), len(data))
	}
	return os.WriteFile(filepath.Join(*out, "SHA256SUMS.txt"), []byte(strings.Join(checksums, "\n")+"\n"), 0644)
}
