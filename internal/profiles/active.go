package profiles

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var (
	ErrNoProfiles = errors.New("no profiles configured; run 'mcpkg profile create'")
	ErrNoActive   = errors.New("no active profile; run 'mcpkg profile select'")
)

// Reserve a lock name that cannot collide with a profile name.
const activeLock = ".active"

func activePath() (string, error) {
	root, err := ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "active-profile"), nil
}

func Active() (string, error) {
	path, err := activePath()
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(data)), nil
}

func ResolveName(name string) (string, error) {
	if name != "" {
		if !ValidName(name) {
			return "", fmt.Errorf("invalid profile name %q", name)
		}
		return name, nil
	}
	name, err := Active()
	if err != nil {
		return "", err
	}
	if ValidName(name) {
		path, err := profilePath(name)
		if err != nil {
			return "", err
		}
		if _, err := os.Stat(path); err == nil {
			return name, nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
	}
	names, err := Names()
	if err != nil {
		return "", err
	}
	if len(names) == 0 {
		return "", ErrNoProfiles
	}
	return "", ErrNoActive
}

func Select(name string) error {
	unlock, err := lock(activeLock)
	if err != nil {
		return err
	}
	defer unlock()
	if _, err := Load(name); err != nil {
		return err
	}
	return writeActive(name)
}

func writeActive(name string) error {
	path, err := activePath()
	if err != nil {
		return err
	}
	return writeConfig(path, []byte(name+"\n"))
}

// LockInstance coordinates filesystem mutations with profile creation for this instance.
func LockInstance(p *Profile) (func(), error) {
	return lock(fmt.Sprintf(".instance-%x", sha256.Sum256([]byte(instancePath(p.GameDir)))))
}

func CheckInstanceOwner(p *Profile) error {
	names, err := Names()
	if err != nil {
		return err
	}
	candidate := instancePath(p.GameDir)
	for _, name := range names {
		if name == p.Name {
			continue
		}
		other, err := Load(name)
		if err != nil {
			return err
		}
		if instancePath(other.GameDir) == candidate {
			return fmt.Errorf("profile %q shares its Minecraft directory with %q; use a separate instance or unregister the duplicate profile", p.Name, name)
		}
	}
	return nil
}

func instancePath(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	// An instance may not exist yet, even though an ancestor is a symlink.
	parent := filepath.Dir(path)
	if parent == path {
		return path
	}
	return filepath.Join(instancePath(parent), filepath.Base(path))
}
