package profiles

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type backupSnapshot struct {
	profile *Profile
	modsDir string
}

// Snapshot captures the profile and all jar files before a change.
func Snapshot(p *Profile) (string, error) {
	if err := Validate(p); err != nil {
		return "", err
	}
	root, err := backupDir(p.Name)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return "", err
	}
	id := time.Now().UTC().Format("20060102T150405.000000000Z")
	target := filepath.Join(root, id)
	if err := os.Mkdir(target, 0700); err != nil {
		return "", err
	}
	if err := writeSnapshot(p, target); err != nil {
		os.RemoveAll(target)
		return "", err
	}
	return id, nil
}

// Restore reinstates the saved profile and jar set, removing later jar additions.
func Restore(name, id string) error {
	if err := validateBackupReference(name, id); err != nil {
		return err
	}
	current, err := Load(name)
	if err != nil {
		return err
	}
	snapshot, err := readSnapshot(current, id)
	if err != nil {
		return err
	}
	if err := restoreJars(snapshot.modsDir, current.ModDir()); err != nil {
		return err
	}
	return Save(snapshot.profile)
}

// Recover preserves the original error and reports a failed automatic restore.
func Recover(name, id string, cause error) error {
	if err := Restore(name, id); err != nil {
		return errors.Join(cause, fmt.Errorf("automatic restore failed: %w", err))
	}
	return cause
}

func Backups(name string) ([]string, error) {
	root, err := backupDir(name)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(root)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, entry := range entries {
		if !entry.IsDir() || !validBackupID(entry.Name()) {
			continue
		}
		if _, err := os.Stat(filepath.Join(root, entry.Name(), ".complete")); err == nil {
			ids = append(ids, entry.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(ids)))
	return ids, nil
}

func writeSnapshot(p *Profile, target string) error {
	modsDir := filepath.Join(target, "mods")
	if err := os.Mkdir(modsDir, 0700); err != nil {
		return err
	}
	path, err := profilePath(p.Name)
	if err != nil {
		return err
	}
	if err := copyFile(path, filepath.Join(target, "profile.json")); err != nil {
		return err
	}
	if err := snapshotJars(p.ModDir(), modsDir); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(target, ".complete"), nil, 0600)
}

func readSnapshot(current *Profile, id string) (backupSnapshot, error) {
	root, err := backupDir(current.Name)
	if err != nil {
		return backupSnapshot{}, err
	}
	source := filepath.Join(root, id)
	if _, err := os.Stat(filepath.Join(source, ".complete")); err != nil {
		return backupSnapshot{}, fmt.Errorf("incomplete backup %s: %w", id, err)
	}
	data, err := os.ReadFile(filepath.Join(source, "profile.json"))
	if err != nil {
		return backupSnapshot{}, err
	}
	var saved Profile
	if err := json.Unmarshal(data, &saved); err != nil {
		return backupSnapshot{}, err
	}
	if err := Validate(&saved); err != nil {
		return backupSnapshot{}, err
	}
	if saved.Name != current.Name || saved.GameDir != current.GameDir {
		return backupSnapshot{}, errors.New("backup refers to a different profile or game directory")
	}
	modsDir := filepath.Join(source, "mods")
	if _, err := os.ReadDir(modsDir); err != nil {
		return backupSnapshot{}, err
	}
	return backupSnapshot{profile: &saved, modsDir: modsDir}, nil
}

// Stage the saved jar set before removing any current jar files.
func restoreJars(source, target string) error {
	if err := os.MkdirAll(target, 0755); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(target, ".mcpkg-restore-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err := copyJars(source, stage); err != nil {
		return err
	}
	if err := removeJars(target); err != nil {
		return err
	}
	return moveJars(stage, target)
}

func snapshotJars(source, target string) error {
	if _, err := os.Stat(source); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	return copyJars(source, target)
}

func copyJars(source, target string) error {
	entries, err := os.ReadDir(source)
	if err != nil {
		return err
	}
	return forEachJar(entries, func(name string) error {
		return copyFile(filepath.Join(source, name), filepath.Join(target, name))
	})
}

func removeJars(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	return forEachJar(entries, func(name string) error {
		return os.Remove(filepath.Join(dir, name))
	})
}

func moveJars(source, target string) error {
	entries, err := os.ReadDir(source)
	if err != nil {
		return err
	}
	return forEachJar(entries, func(name string) error {
		return os.Rename(filepath.Join(source, name), filepath.Join(target, name))
	})
}

func forEachJar(entries []os.DirEntry, visit func(string) error) error {
	for _, entry := range entries {
		if !isJar(entry) {
			continue
		}
		if err := visit(entry.Name()); err != nil {
			return err
		}
	}
	return nil
}

func isJar(entry os.DirEntry) bool {
	return !entry.IsDir() && strings.EqualFold(filepath.Ext(entry.Name()), ".jar")
}

func validateBackupReference(name, id string) error {
	if !ValidName(name) || !validBackupID(id) {
		return errors.New("invalid backup reference")
	}
	return nil
}

func backupDir(name string) (string, error) {
	if !ValidName(name) {
		return "", fmt.Errorf("invalid profile %q", name)
	}
	root, err := StateDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "backups", name), nil
}

func validBackupID(id string) bool {
	if len(id) != len("20060102T150405.000000000Z") {
		return false
	}
	_, err := time.Parse("20060102T150405.000000000Z", id)
	return err == nil
}

func copyFile(source, target string) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	info, err := input.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("backup requires regular files")
	}
	output, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(output, input); err != nil {
		output.Close()
		return err
	}
	return output.Close()
}
