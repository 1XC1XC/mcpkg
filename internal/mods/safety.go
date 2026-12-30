package mods

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"mcpkg/internal/profiles"
)

func ensureModsDirectory(p *profiles.Profile) error {
	dir := p.ModDir()
	info, err := os.Lstat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return os.MkdirAll(dir, 0755)
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("mods directory %s is a symlink or non-directory", dir)
	}
	return nil
}

// Incomplete stage directories may contain the only remaining original JARs.
// Never automatically delete or overwrite them on a new operation.
func checkInterrupted(p *profiles.Profile) error {
	entries, err := os.ReadDir(p.ModDir())
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".mcpkg-stage-") || strings.HasPrefix(name, ".mcpkg-remove-") {
			return fmt.Errorf("incomplete prior operation at %s; inspect preserved files before another modification", filepath.Join(p.ModDir(), name))
		}
	}
	return nil
}
