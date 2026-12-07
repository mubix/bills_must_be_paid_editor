//go:build !windows

package app

import (
	"context"
	"errors"
	"os/exec"
)

func DefaultFolder() string { return "" }
func PickFolder(context.Context) (string, error) {
	return "", errors.New("the native picker is available on Windows; paste a folder path instead")
}
func OpenBrowser(url string) error { return exec.Command("xdg-open", url).Run() }
