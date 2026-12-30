//go:build linux

package profiles

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// Lock serializes mutating commands for one profile across CLI processes.
// A persistent zero-length lock file is not a cache or historical snapshot.
func Lock(name string) (func(), error) {
	if !ValidName(name) {
		return nil, fmt.Errorf("invalid profile name %q", name)
	}
	return lock(name)
}

func lock(name string) (func(), error) {
	root, err := ConfigDir()
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(root, "locks")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(filepath.Join(dir, name+".lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		file.Close()
		return nil, fmt.Errorf("configuration lock %s is already held: %w", name, err)
	}
	return func() { syscall.Flock(int(file.Fd()), syscall.LOCK_UN); file.Close() }, nil
}
