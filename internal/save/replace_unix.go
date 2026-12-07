//go:build !windows

package save

import "os"

func ReplaceFile(from, to string) error { return os.Rename(from, to) }
