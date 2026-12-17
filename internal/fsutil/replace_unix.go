//go:build !windows

package fsutil

import "os"

func Replace(src, dst string) error { return os.Rename(src, dst) }
