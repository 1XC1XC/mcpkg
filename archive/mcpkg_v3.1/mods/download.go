package mods

import (
	"context"
	"crypto/sha1"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"mcpkg/minecraft"
	"mcpkg/modrinth"
	"mcpkg/profiles"
)

const maxJar = 256 << 20

var downloads = &http.Client{
	Timeout: 3 * time.Minute,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 || !validCDN(req.URL) {
			return errors.New("unsafe download redirect")
		}
		return nil
	},
}

func validCDN(address *url.URL) bool {
	return address.Scheme == "https" && strings.EqualFold(address.Hostname(), "cdn.modrinth.com")
}

var persistProfile = profiles.Save

// ApplyOptions keeps explicit adoption and precommit presentation separate
// from ordinary resolver decisions and filesystem mutation.
type ApplyOptions struct {
	AdoptExisting bool
	Ready         func() error
}

// Apply validates and stages all replacements before changing installed files.
// Original JARs are retained only during the active operation, not as snapshots.
func Apply(ctx context.Context, p *profiles.Profile, plan []Planned) error {
	return ApplyWithOptions(ctx, p, plan, ApplyOptions{})
}

func ApplyWithOptions(ctx context.Context, p *profiles.Profile, plan []Planned, options ApplyOptions) error {
	unlock, err := profiles.Lock(p.Name)
	if err != nil {
		return err
	}
	defer unlock()
	if err := profiles.CheckFresh(p); err != nil {
		return err
	}
	if err := checkInterrupted(p); err != nil {
		return err
	}
	if err := checkDuplicateInventory(p); err != nil {
		return err
	}
	if _, err := minecraft.RequireFabric(p); err != nil {
		return err
	}
	if options.AdoptExisting {
		if err := reconcileAdoption(p, plan); err != nil {
			return err
		}
	}
	if err := ValidatePlan(p, plan); err != nil {
		return err
	}
	if !HasChanges(p, plan) {
		return ErrNoChanges
	}
	stage, adopted, err := stagePlan(ctx, p, plan, options.AdoptExisting)
	if err != nil {
		return err
	}
	fabric, err := inspectFabric(p, plan, stage, adopted)
	if err != nil {
		os.RemoveAll(stage)
		return err
	}
	if err := checkUnmanagedFabricConflicts(p, plan, fabric, adopted); err != nil {
		os.RemoveAll(stage)
		return err
	}
	if options.Ready != nil {
		if err := options.Ready(); err != nil {
			os.RemoveAll(stage)
			return err
		}
	}
	recovered, err := commit(p, plan, stage, fabric, adopted)
	if recovered {
		if cleanupErr := os.RemoveAll(stage); cleanupErr != nil && err == nil {
			return cleanupErr
		}
	}
	return err
}

func stagePlan(ctx context.Context, p *profiles.Profile, plan []Planned, allowAdoption bool) (string, map[string]bool, error) {
	if err := ensureModsDirectory(p); err != nil {
		return "", nil, err
	}
	stage, err := os.MkdirTemp(p.ModDir(), ".mcpkg-stage-")
	if err != nil {
		return "", nil, err
	}
	adopted := make(map[string]bool)
	if err := stageChanges(ctx, p, plan, stage, allowAdoption, adopted); err != nil {
		os.RemoveAll(stage)
		return "", nil, err
	}
	return stage, adopted, nil
}

func stageChanges(ctx context.Context, p *profiles.Profile, plan []Planned, stage string, allowAdoption bool, adopted map[string]bool) error {
	managed := make(map[string]string)
	for _, item := range p.Mods {
		managed[item.Filename] = item.ProjectID
	}
	for _, entry := range plan {
		if isCurrent(p, entry) {
			continue
		}
		adopt, err := checkInstallTarget(p, entry, managed, allowAdoption)
		if err != nil {
			return err
		}
		if adopt {
			adopted[entry.ProjectID] = true
			continue
		}
		if err := download(ctx, entry.File, filepath.Join(stage, entry.File.Filename)); err != nil {
			return fmt.Errorf("%s: %w", entry.Slug, err)
		}
	}
	return nil
}

func checkInstallTarget(p *profiles.Profile, entry Planned, managed map[string]string, allowAdoption bool) (bool, error) {
	owner, exists := managed[entry.File.Filename]
	if exists && owner != entry.ProjectID {
		return false, fmt.Errorf("jar %s is managed by another mod", entry.File.Filename)
	}
	if exists {
		return false, nil
	}
	path := filepath.Join(p.ModDir(), entry.File.Filename)
	info, err := os.Lstat(path)
	if err == nil {
		if !info.Mode().IsRegular() {
			return false, fmt.Errorf("jar %s is a non-regular unmanaged file; refusing overwrite", entry.File.Filename)
		}
		if !allowAdoption {
			return false, fmt.Errorf("jar %s is unmanaged; refusing overwrite (use 'mcpkg add %s@%s --adopt' to verify and register the matching release)", entry.File.Filename, entry.Slug, entry.Version.VersionNumber)
		}
		if p.Index(entry.ProjectID) >= 0 {
			return false, fmt.Errorf("jar %s is unmanaged while %s is already tracked; reconcile the conflicting files explicitly", entry.File.Filename, entry.Slug)
		}
		if entry.File.Hashes["sha512"] == "" && entry.File.Hashes["sha1"] == "" {
			return false, fmt.Errorf("cannot adopt %s without a trusted Modrinth checksum", entry.File.Filename)
		}
		if err := verifyHash(path, entry.File.Hashes); err != nil {
			return false, fmt.Errorf("cannot adopt %s: file differs from selected Modrinth release: %w", entry.File.Filename, err)
		}
		return true, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	return false, nil
}

type replacedFile struct {
	original string
	saved    string
	target   string
	placed   bool
}

// commit returns true when staging can be safely discarded. On incomplete
// recovery its directory remains on disk for manual inspection.
func commit(p *profiles.Profile, plan []Planned, stage string, fabric map[string]minecraft.FabricMod, adopted map[string]bool) (bool, error) {
	previous := append([]profiles.InstalledMod(nil), p.Mods...)
	var changed []replacedFile
	for i, entry := range plan {
		if isCurrent(p, entry) {
			continue
		}
		if adopted[entry.ProjectID] {
			if err := adopt(p, entry, fabric[entry.ProjectID]); err != nil {
				return recoverChanges(p, previous, changed, stage, err)
			}
			continue
		}
		operation, err := replace(p, entry, stage, i, fabric[entry.ProjectID])
		changed = append(changed, operation)
		if err != nil {
			return recoverChanges(p, previous, changed, stage, err)
		}
	}
	if err := persistProfile(p); err != nil {
		return recoverChanges(p, previous, changed, stage, err)
	}
	return true, nil
}

func adopt(p *profiles.Profile, entry Planned, fabric minecraft.FabricMod) error {
	path := filepath.Join(p.ModDir(), entry.File.Filename)
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("cannot adopt non-regular jar %s", entry.File.Filename)
	}
	if err := verifyHash(path, entry.File.Hashes); err != nil {
		return fmt.Errorf("cannot adopt %s: %w", entry.File.Filename, err)
	}
	installed := entry.Installed()
	recordFabric(&installed, fabric)
	p.Mods = append(p.Mods, installed)
	return nil
}

func replace(p *profiles.Profile, entry Planned, stage string, number int, fabric minecraft.FabricMod) (replacedFile, error) {
	change := replacedFile{target: filepath.Join(p.ModDir(), entry.File.Filename)}
	index := p.Index(entry.ProjectID)
	if index >= 0 {
		change.original = filepath.Join(p.ModDir(), p.Mods[index].Filename)
		change.saved = filepath.Join(stage, fmt.Sprintf("original-%d.jar", number))
		info, err := os.Lstat(change.original)
		if err == nil {
			if !info.Mode().IsRegular() {
				return change, fmt.Errorf("refusing to replace non-regular JAR %s", change.original)
			}
			if err := os.Rename(change.original, change.saved); err != nil {
				return change, err
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return change, err
		}
	}
	source := filepath.Join(stage, entry.File.Filename)
	if err := verifyHash(source, entry.File.Hashes); err != nil {
		return change, err
	}
	if err := os.Rename(source, change.target); err != nil {
		return change, err
	}
	change.placed = true
	installed := entry.Installed()
	recordFabric(&installed, fabric)
	if index >= 0 {
		installed.Pinned = p.Mods[index].Pinned
		installed.Automatic = p.Mods[index].Automatic
		p.Mods[index] = installed
	} else {
		p.Mods = append(p.Mods, installed)
	}
	return change, nil
}

func recoverChanges(p *profiles.Profile, previous []profiles.InstalledMod, changed []replacedFile, stage string, cause error) (bool, error) {
	p.Mods = previous
	var recoveryErrors []error
	for i := len(changed) - 1; i >= 0; i-- {
		item := changed[i]
		if item.placed {
			if err := os.Remove(item.target); err != nil && !errors.Is(err, os.ErrNotExist) {
				recoveryErrors = append(recoveryErrors, err)
			}
		}
		if item.original != "" && item.saved != "" {
			if _, err := os.Lstat(item.saved); err == nil {
				if err := os.Rename(item.saved, item.original); err != nil {
					recoveryErrors = append(recoveryErrors, err)
				}
			}
		}
	}
	if len(recoveryErrors) != 0 {
		return false, fmt.Errorf("operation failed: %w; recovery incomplete (original files retained in %s): %v", cause, stage, errors.Join(recoveryErrors...))
	}
	return true, cause
}

// Remove moves a managed JAR out of the installation temporarily, and restores
// it if profile persistence fails. No historical snapshot is created.
func Remove(p *profiles.Profile, project string) error {
	unlock, err := profiles.Lock(p.Name)
	if err != nil {
		return err
	}
	defer unlock()
	if err := profiles.CheckFresh(p); err != nil {
		return err
	}
	if err := checkInterrupted(p); err != nil {
		return err
	}
	index := p.Index(project)
	if index < 0 {
		return fmt.Errorf("mod %q is not tracked", project)
	}
	if err := ValidateRemoval(p, project); err != nil {
		return err
	}
	if err := ensureModsDirectory(p); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(p.ModDir(), ".mcpkg-remove-")
	if err != nil {
		return err
	}
	target := filepath.Join(p.ModDir(), p.Mods[index].Filename)
	saved := filepath.Join(stage, "original.jar")
	info, err := os.Lstat(target)
	moved := false
	if err == nil {
		if !info.Mode().IsRegular() {
			os.RemoveAll(stage)
			return fmt.Errorf("refusing to remove non-regular JAR %s", target)
		}
		if err := os.Rename(target, saved); err != nil {
			os.RemoveAll(stage)
			return err
		}
		moved = true
	} else if !errors.Is(err, os.ErrNotExist) {
		os.RemoveAll(stage)
		return err
	}
	prior := p.Mods
	p.Mods = append(append([]profiles.InstalledMod(nil), prior[:index]...), prior[index+1:]...)
	if err := persistProfile(p); err != nil {
		p.Mods = prior
		if moved {
			if recoveryErr := os.Rename(saved, target); recoveryErr != nil {
				return fmt.Errorf("save failed: %w; restore failed: %v; original retained at %s", err, recoveryErr, saved)
			}
		}
		os.RemoveAll(stage)
		return err
	}
	return os.RemoveAll(stage)
}

func download(ctx context.Context, file modrinth.File, destination string) error {
	address, err := url.Parse(file.URL)
	if err != nil {
		return err
	}
	if !validCDN(address) {
		return errors.New("download must use the Modrinth HTTPS CDN")
	}
	if file.Hashes["sha512"] == "" && file.Hashes["sha1"] == "" {
		return errors.New("Modrinth did not supply a file checksum")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, file.URL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "mcpkg/0.3.0 (Minecraft mod manager)")
	resp, err := downloads.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download: %s", resp.Status)
	}
	target, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	sum512, sum1 := sha512.New(), sha1.New()
	bytes, copyErr := io.Copy(io.MultiWriter(target, sum512, sum1), io.LimitReader(resp.Body, maxJar+1))
	closeErr := target.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if bytes > maxJar {
		return errors.New("jar exceeds 256 MiB limit")
	}
	if expected := file.Hashes["sha512"]; expected != "" && !strings.EqualFold(expected, hex.EncodeToString(sum512.Sum(nil))) {
		return errors.New("SHA-512 checksum mismatch")
	}
	if expected := file.Hashes["sha1"]; expected != "" && !strings.EqualFold(expected, hex.EncodeToString(sum1.Sum(nil))) {
		return errors.New("SHA-1 checksum mismatch")
	}
	return nil
}
