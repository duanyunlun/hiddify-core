package hutils

import (
	"os"
	"path/filepath"
	"runtime/debug"
	"sync"
)

var (
	crashLogMu   sync.Mutex
	crashLogFile *os.File
)

// RedirectStderr sends Go crash output (panics, fatal runtime errors) to path
// using the standard library runtime/debug.SetCrashOutput across all platforms.
func RedirectStderr(path string) error {
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if err := debug.SetCrashOutput(f, debug.CrashOptions{}); err != nil {
		_ = f.Close()
		return err
	}
	crashLogMu.Lock()
	old := crashLogFile
	crashLogFile = f
	crashLogMu.Unlock()
	if old != nil {
		_ = old.Close()
	}
	return nil
}
