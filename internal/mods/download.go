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
	"slices"
	"strings"
	"time"

	"mcpkg/internal/minecraft"
	"mcpkg/internal/modrinth"
	"mcpkg/internal/profiles"
	"mcpkg/internal/release"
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

// Resolved runs after local verification and before staging. Only Transfer
// can run concurrently. Ready follows Fabric checks. Committed follows Save.
type ApplyOptions struct {
	AdoptExisting bool
	Reconcile     bool
	Resolved      func(changed []Planned, obsolete []profiles.InstalledMod) error
	Downloads     func([]Planned)
	Transfer      func(string, int64, int64, bool)
	Acquired      func(int)
	Ready         func() error
	Committed     func()
}

// Apply validates and stages all replacements before changing installed files.
// Original JARs are retained only during the active operation, not as snapshots.
func Apply(ctx context.Context, p *profiles.Profile, plan []Planned) error {
	return ApplyWithOptions(ctx, p, plan, ApplyOptions{})
}

func ApplyWithOptions(ctx context.Context, p *profiles.Profile, plan []Planned, options ApplyOptions) error {
	release, err := profiles.LockInstance(p)
	if err != nil {
		return err
	}
	defer release()
	if err := profiles.CheckInstanceOwner(p); err != nil {
		return err
	}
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
	if err := checkDuplicateInventory(ctx, p); err != nil {
		return err
	}
	if _, err := minecraft.RequireFabric(p); err != nil {
		return err
	}
	allowAdoption := func(id string) bool {
		if options.AdoptExisting {
			return true
		}
		index := p.RegistrationIndex(id)
		return options.Reconcile && index >= 0 && p.Registrations[index].Adopt
	}
	if options.Reconcile {
		preserveInstalledFilenames(p, plan)
	}
	if options.AdoptExisting || options.Reconcile && hasAdoption(p) {
		if err := reconcileAdoption(ctx, p, plan, allowAdoption); err != nil {
			return err
		}
	}
	if err := validatePlan(p, plan, options.Reconcile); err != nil {
		return err
	}
	var obsolete []profiles.InstalledMod
	if options.Reconcile {
		obsolete = ObsoleteMods(p, plan)
	}
	changed, err := changedEntries(ctx, p, plan)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if options.Resolved != nil {
		if err := options.Resolved(changed, obsolete); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(obsolete) == 0 && len(changed) == 0 && !managedRolesChanged(p, plan, options.Reconcile) {
		return ErrNoChanges
	}
	stage, adopted, err := stagePlan(ctx, p, changed, allowAdoption, options)
	if err != nil {
		return err
	}
	return installStage(ctx, p, plan, stage, adopted, obsolete, options)
}

// Keep staging only when rollback itself fails.
func installStage(ctx context.Context, p *profiles.Profile, plan []Planned, stage string, adopted map[string]bool, obsolete []profiles.InstalledMod, options ApplyOptions) (err error) {
	cleanup := true
	defer func() {
		if cleanup {
			if e := os.RemoveAll(stage); err == nil {
				err = e
			}
		}
	}()
	fabric, err := inspectFabric(ctx, p, plan, stage, adopted)
	if err != nil {
		return err
	}
	if err := checkUnmanagedFabricConflicts(p, plan, fabric, adopted); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if options.Ready != nil {
		if err := options.Ready(); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	cleanup, err = commit(ctx, p, plan, stage, fabric, adopted, obsolete, options.Reconcile)
	if err == nil && options.Committed != nil {
		options.Committed()
	}
	return err
}

func changedEntries(ctx context.Context, p *profiles.Profile, plan []Planned) ([]Planned, error) {
	current := make([]bool, len(plan))
	err := parallel(ctx, len(plan), func(ctx context.Context, i int) error {
		current[i] = isCurrent(p, plan[i])
		return ctx.Err()
	})
	if err != nil {
		return nil, err
	}
	var changed []Planned
	for i, e := range plan {
		if !current[i] {
			changed = append(changed, e)
		}
	}
	return changed, nil
}

func stagePlan(ctx context.Context, p *profiles.Profile, plan []Planned, allowAdoption func(string) bool, options ApplyOptions) (string, map[string]bool, error) {
	if err := ensureModsDirectory(p); err != nil {
		return "", nil, err
	}
	stage, err := os.MkdirTemp(p.ModDir(), ".mcpkg-stage-")
	if err != nil {
		return "", nil, err
	}
	adopted := make(map[string]bool)
	if err := stageChanges(ctx, p, plan, stage, allowAdoption, adopted, options); err != nil {
		os.RemoveAll(stage)
		return "", nil, err
	}
	return stage, adopted, nil
}

func stageChanges(ctx context.Context, p *profiles.Profile, plan []Planned, stage string, allowAdoption func(string) bool, adopted map[string]bool, options ApplyOptions) error {
	var needed []Planned
	managed := make(map[string]string)
	for _, item := range p.Mods {
		managed[item.Filename] = item.ProjectID
	}
	for _, entry := range plan {
		adopt, err := checkInstallTarget(p, entry, managed, allowAdoption(entry.ProjectID))
		if err != nil {
			return err
		}
		if adopt {
			adopted[entry.ProjectID] = true
			continue
		}
		needed = append(needed, entry)
	}
	if len(needed) == 0 {
		return ctx.Err()
	}
	if options.Downloads != nil {
		options.Downloads(needed)
	}
	err := parallel(ctx, len(needed), func(ctx context.Context, i int) error {
		entry := needed[i]
		report := func(n, total int64, verified bool) {
			if options.Transfer != nil {
				options.Transfer(entry.Slug, n, total, verified)
			}
		}
		if err := download(ctx, entry.File, filepath.Join(stage, entry.File.Filename), report); err != nil {
			return fmt.Errorf("%s: %w", entry.Slug, err)
		}
		return nil
	})
	if err == nil && options.Acquired != nil {
		options.Acquired(len(needed))
	}
	return err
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
			return false, fmt.Errorf("jar %s is unmanaged; refusing overwrite (use 'mcpkg mod add %s@%s --adopt' and then 'mcpkg mod upgrade' to verify the matching release)", entry.File.Filename, entry.Slug, entry.Version.VersionNumber)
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
func commit(ctx context.Context, p *profiles.Profile, plan []Planned, stage string, fabric map[string]minecraft.FabricMod, adopted map[string]bool, obsolete []profiles.InstalledMod, reconcile bool) (bool, error) {
	previous := append([]profiles.InstalledMod(nil), p.Mods...)
	var changed []replacedFile
	for i, entry := range obsolete {
		if err := ctx.Err(); err != nil {
			return recoverChanges(p, previous, changed, stage, err)
		}
		operation, err := stashManaged(p, entry, filepath.Join(stage, fmt.Sprintf("obsolete-%d", i)))
		if err != nil {
			return recoverChanges(p, previous, changed, stage, err)
		}
		changed = append(changed, operation)
		index := p.Index(entry.ProjectID)
		p.Mods = slices.Delete(p.Mods, index, index+1)
	}
	for i, entry := range plan {
		if err := ctx.Err(); err != nil {
			return recoverChanges(p, previous, changed, stage, err)
		}
		operation, err := applyEntry(p, entry, stage, i, fabric[entry.ProjectID], adopted[entry.ProjectID], reconcile)
		changed = append(changed, operation)
		if err != nil {
			return recoverChanges(p, previous, changed, stage, err)
		}
		if reconcile {
			index := p.Index(entry.ProjectID)
			p.Mods[index].Automatic = !entry.Explicit
			p.Mods[index].Pinned = installedPinned(p, entry)
		}
	}
	if err := ctx.Err(); err != nil {
		return recoverChanges(p, previous, changed, stage, err)
	}
	if err := persistProfile(p); err != nil {
		return recoverChanges(p, previous, changed, stage, err)
	}
	return true, nil
}

func applyEntry(p *profiles.Profile, entry Planned, stage string, number int, fabric minecraft.FabricMod, adopted, reconcile bool) (replacedFile, error) {
	if isCurrent(p, entry) {
		return replacedFile{}, nil
	}
	if adopted {
		return replacedFile{}, adopt(p, entry, fabric)
	}
	index := p.Index(entry.ProjectID)
	if reconcile && index >= 0 && p.Mods[index].VersionID != entry.Version.ID {
		if err := checkManagedFile(p, p.Mods[index]); err != nil {
			return replacedFile{}, err
		}
	}
	return replace(p, entry, stage, number, fabric)
}

func installedPinned(p *profiles.Profile, entry Planned) bool {
	index := p.RegistrationIndex(entry.ProjectID)
	return index >= 0 && p.Registrations[index].VersionID == entry.Version.ID
}

func managedRolesChanged(p *profiles.Profile, plan []Planned, reconcile bool) bool {
	if !reconcile {
		return false
	}
	for _, entry := range plan {
		index := p.Index(entry.ProjectID)
		if index >= 0 && (p.Mods[index].Automatic == entry.Explicit || p.Mods[index].Pinned != installedPinned(p, entry)) {
			return true
		}
	}
	return false
}

func hasAdoption(p *profiles.Profile) bool {
	for _, registration := range p.Registrations {
		if registration.Adopt {
			return true
		}
	}
	return false
}

func preserveInstalledFilenames(p *profiles.Profile, plan []Planned) {
	for i := range plan {
		entry := &plan[i]
		index := p.Index(entry.ProjectID)
		if index >= 0 && p.Mods[index].VersionID == entry.Version.ID && artifactMatches(entry.File, p.Mods[index]) {
			entry.File.Filename = p.Mods[index].Filename
		}
	}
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
		change.saved = filepath.Join(stage, fmt.Sprintf("original-%d", number))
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
		if err := restoreOriginal(item); err != nil {
			recoveryErrors = append(recoveryErrors, err)
		}
	}
	if len(recoveryErrors) != 0 {
		return false, fmt.Errorf("operation failed: %w; recovery incomplete (original files retained in %s): %v", cause, stage, errors.Join(recoveryErrors...))
	}
	return true, cause
}

func restoreOriginal(item replacedFile) error {
	if item.original == "" || item.saved == "" {
		return nil
	}
	if _, err := os.Lstat(item.saved); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	return os.Rename(item.saved, item.original)
}

// Remove moves a managed JAR out of the installation temporarily, and restores
// it if profile persistence fails. No historical snapshot is created.
func Remove(p *profiles.Profile, project string) error {
	return removeManaged(p, project, false)
}

func Unregister(p *profiles.Profile, project string) error {
	return removeManaged(p, project, true)
}

func removeManaged(p *profiles.Profile, project string, unregister bool) error {
	release, err := profiles.LockInstance(p)
	if err != nil {
		return err
	}
	defer release()
	unlock, err := profiles.Lock(p.Name)
	if err != nil {
		return err
	}
	defer unlock()
	if err := profiles.CheckFresh(p); err != nil {
		return err
	}
	registration := p.RegistrationIndex(project)
	if unregister && registration < 0 {
		return fmt.Errorf("mod %q is not registered", project)
	}
	if !unregister {
		if err := ValidateRemoval(p, project); err != nil {
			return err
		}
	}
	if registration >= 0 {
		project = p.Registrations[registration].ProjectID
	}
	index := p.Index(project)
	prior := slices.Clone(p.Registrations)
	if unregister {
		p.Registrations = slices.Delete(p.Registrations, registration, registration+1)
	}
	if err := removeFileAndSave(p, index); err != nil {
		p.Registrations = prior
		return err
	}
	return nil
}

func removeFileAndSave(p *profiles.Profile, index int) error {
	if index < 0 {
		return persistProfile(p)
	}
	if err := profiles.CheckInstanceOwner(p); err != nil {
		return err
	}
	if err := checkInterrupted(p); err != nil {
		return err
	}
	if err := ensureModsDirectory(p); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(p.ModDir(), ".mcpkg-remove-")
	if err != nil {
		return err
	}
	change, err := stashManaged(p, p.Mods[index], filepath.Join(stage, "original.jar"))
	if err != nil {
		os.RemoveAll(stage)
		return err
	}
	prior := slices.Clone(p.Mods)
	p.Mods = slices.Delete(p.Mods, index, index+1)
	if err := persistProfile(p); err != nil {
		recovered, cause := recoverChanges(p, prior, []replacedFile{change}, stage, err)
		if recovered {
			os.RemoveAll(stage)
		}
		return cause
	}
	return os.RemoveAll(stage)
}

func checkManagedFile(p *profiles.Profile, mod profiles.InstalledMod) error {
	target := filepath.Join(p.ModDir(), mod.Filename)
	info, err := os.Lstat(target)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("refusing to remove non-regular JAR %s", target)
	}
	if err := verifyHash(target, mod.Hashes); err != nil {
		return fmt.Errorf("refusing to remove changed JAR %s: %w", target, err)
	}
	return nil
}

func stashManaged(p *profiles.Profile, mod profiles.InstalledMod, saved string) (replacedFile, error) {
	if err := checkManagedFile(p, mod); err != nil {
		return replacedFile{}, err
	}
	target := filepath.Join(p.ModDir(), mod.Filename)
	if err := os.Rename(target, saved); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return replacedFile{}, nil
		}
		return replacedFile{}, err
	}
	return replacedFile{original: target, saved: saved}, nil
}

func download(ctx context.Context, file modrinth.File, destination string, report func(int64, int64, bool)) error {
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
	req.Header.Set("User-Agent", release.UserAgent)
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
	total := resp.ContentLength
	if total <= 0 {
		total = file.Size
	}
	var transferred int64
	counter := writeCount(func(p []byte) (int, error) {
		transferred += int64(len(p))
		report(transferred, total, false)
		return len(p), nil
	})
	bytes, copyErr := io.Copy(io.MultiWriter(target, sum512, sum1, counter), io.LimitReader(resp.Body, maxJar+1))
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
	report(bytes, total, true)
	return nil
}

type writeCount func([]byte) (int, error)

func (w writeCount) Write(p []byte) (int, error) { return w(p) }
