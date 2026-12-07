package app

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

type guid struct {
	A    uint32
	B, C uint16
	D    [8]byte
}

func DefaultFolder() string {
	// FOLDERID_LocalAppDataLow resolves redirected Windows profiles.
	id := guid{0xa520a1a4, 0x1780, 0x4ff6, [8]byte{0xbd, 0x18, 0x16, 0x73, 0x43, 0xc5, 0xaf, 0x16}}
	var ptr *uint16
	fn := syscall.NewLazyDLL("shell32.dll").NewProc("SHGetKnownFolderPath")
	hr, _, _ := fn.Call(uintptr(unsafe.Pointer(&id)), 0, 0, uintptr(unsafe.Pointer(&ptr)))
	base := filepath.Join(os.Getenv("USERPROFILE"), "AppData", "LocalLow")
	if hr == 0 && ptr != nil {
		defer syscall.NewLazyDLL("ole32.dll").NewProc("CoTaskMemFree").Call(uintptr(unsafe.Pointer(ptr)))
		units := []uint16{}
		for i := uintptr(0); i < 32768; i++ {
			c := *(*uint16)(unsafe.Add(unsafe.Pointer(ptr), i*2))
			if c == 0 {
				break
			}
			units = append(units, c)
		}
		base = string(utf16.Decode(units))
	}
	return filepath.Join(base, "Rike Games", "Bills Must Be Paid", "FullGame")
}
func OpenBrowser(url string) error {
	return exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", url).Run()
}
func PickFolder(ctx context.Context) (string, error) {
	script := `[Console]::OutputEncoding = [System.Text.UTF8Encoding]::new($false); Add-Type -AssemblyName System.Windows.Forms; $d = New-Object System.Windows.Forms.FolderBrowserDialog; $d.Description = 'Choose the Bills Must Be Paid save folder'; $d.ShowNewFolderButton = $false; if ($d.ShowDialog() -eq 'OK') { [Console]::Write($d.SelectedPath) }; $d.Dispose()`
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-STA", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	b, err := cmd.Output()
	if err != nil {
		return "", errors.New("folder picker could not open; paste a folder path instead")
	}
	return strings.TrimPrefix(string(b), "\ufeff"), nil
}
