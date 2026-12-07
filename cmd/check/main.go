// check prints each unformatted Go file, including on Windows.
package main

import (
	"bytes"
	"fmt"
	"go/format"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	bad := false
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".") && path != "." || d.Name() == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		b, e := os.ReadFile(path)
		if e != nil {
			return e
		}
		f, e := format.Source(b)
		if e != nil || !bytes.Equal(b, f) {
			fmt.Println(path)
			bad = true
		}
		return nil
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		bad = true
	}
	if bad {
		os.Exit(1)
	}
}
