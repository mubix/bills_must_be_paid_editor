package save

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestStoreWindowsFolderAliases(t *testing.T) {
	for _, spelling := range []string{"case", "short-name"} {
		t.Run(spelling, func(t *testing.T) {
			folder := filepath.Join(t.TempDir(), "Selected folder with spaces Été")
			if err := os.Mkdir(folder, 0700); err != nil {
				t.Fatal(err)
			}
			var err error
			folder, err = Canonical(folder)
			if err != nil {
				t.Fatal(err)
			}
			alias := strings.ToUpper(folder)
			if spelling == "short-name" {
				input, err := syscall.UTF16PtrFromString(folder)
				if err != nil {
					t.Fatal(err)
				}
				buf := make([]uint16, 32768)
				n, err := syscall.GetShortPathName(input, &buf[0], uint32(len(buf)))
				if err != nil || n == 0 || int(n) >= len(buf) {
					t.Fatalf("GetShortPathName: length=%d, err=%v", n, err)
				}
				alias = syscall.UTF16ToString(buf[:n])
				if strings.EqualFold(alias, folder) {
					t.Skip("8.3 aliases are disabled on this volume")
				}
			}
			checkStoreFolder(t, alias)
		})
	}
}
