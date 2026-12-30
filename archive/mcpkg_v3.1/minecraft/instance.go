package minecraft

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// GameDir resolves a user-supplied game directory without requiring that it exists.
// This preserves direct CLI creation of not-yet-initialized installations.
func GameDir(path string) (string, error) {
	if path == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		path = filepath.Join(home, ".minecraft")
	}
	if path == "~" || strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		if path == "~" {
			path = home
		} else {
			path = filepath.Join(home, strings.TrimPrefix(path, "~/"))
		}
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if absolute == string(filepath.Separator) {
		return "", errors.New("game directory cannot be the filesystem root")
	}
	if resolved, err := filepath.EvalSymlinks(absolute); err == nil {
		absolute = resolved
	}
	if absolute == string(filepath.Separator) {
		return "", errors.New("game directory cannot be the filesystem root")
	}
	return filepath.Clean(absolute), nil
}
