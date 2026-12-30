package profiles

import (
	"errors"
	"fmt"
	"os"
	"sort"
)

// Remove unregisters a profile without touching its game directory or JARs.
func Remove(name string) error {
	if !ValidName(name) {
		return fmt.Errorf("invalid profile name %q", name)
	}
	releaseActive, err := lock(activeLock)
	if err != nil {
		return err
	}
	defer releaseActive()
	unlock, err := Lock(name)
	if err != nil {
		return err
	}
	defer unlock()
	path, err := profilePath(name)
	if err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("profile is not a regular file")
	}
	active, err := Active()
	if err != nil {
		return err
	}
	if active == name {
		if err := writeActive(""); err != nil {
			return err
		}
	}
	if err := os.Remove(path); err != nil {
		if active == name {
			return errors.Join(err, writeActive(name))
		}
		return err
	}
	return nil
}

// Rename preserves the known profile schema, including pins and instance metadata.
// Both names are locked in lexical order to avoid lock-order inversions.
func Rename(oldName, newName string) error {
	if !ValidName(oldName) || !ValidName(newName) {
		return errors.New("invalid profile name")
	}
	if oldName == newName {
		return errors.New("new profile name must differ")
	}
	releaseActive, err := lock(activeLock)
	if err != nil {
		return err
	}
	defer releaseActive()
	names := []string{oldName, newName}
	sort.Strings(names)
	first, err := Lock(names[0])
	if err != nil {
		return err
	}
	defer first()
	second, err := Lock(names[1])
	if err != nil {
		return err
	}
	defer second()
	return renameLocked(oldName, newName)
}

func renameLocked(oldName, newName string) error {
	oldPath, err := profilePath(oldName)
	if err != nil {
		return err
	}
	newPath, err := profilePath(newName)
	if err != nil {
		return err
	}
	if _, err = os.Lstat(newPath); err == nil {
		return fmt.Errorf("profile %q already exists", newName)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	p, err := Load(oldName)
	if err != nil {
		return err
	}
	info, err := os.Lstat(oldPath)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("profile is not a regular file")
	}
	active, err := Active()
	if err != nil {
		return err
	}
	p.Name = newName
	if err = Save(p); err != nil {
		return err
	}
	if active == oldName {
		if err := writeActive(newName); err != nil {
			return errors.Join(err, os.Remove(newPath))
		}
	}
	if err := os.Remove(oldPath); err != nil {
		if active == oldName {
			if rollback := writeActive(oldName); rollback != nil {
				return errors.Join(err, rollback)
			}
		}
		return errors.Join(err, os.Remove(newPath))
	}
	return nil
}
