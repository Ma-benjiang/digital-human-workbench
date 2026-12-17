package fsutil

import (
	"golang.org/x/sys/windows"
	"time"
)

// MoveFileEx preserves the old file if replacement fails (e.g. a player holds it).
func Replace(src, dst string) error {
	a, err := windows.UTF16PtrFromString(src)
	if err != nil {
		return err
	}
	b, err := windows.UTF16PtrFromString(dst)
	if err != nil {
		return err
	}
	for i := 0; i < 5; i++ {
		err = windows.MoveFileEx(a, b, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
		if err == nil {
			return nil
		}
		if err != windows.ERROR_SHARING_VIOLATION && err != windows.ERROR_ACCESS_DENIED {
			return err
		}
		time.Sleep(time.Duration(i+1) * 40 * time.Millisecond)
	}
	return err
}
