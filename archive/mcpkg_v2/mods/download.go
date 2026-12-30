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

// Apply stages verified downloads and snapshots the profile before mutation.
func Apply(ctx context.Context, p *profiles.Profile, plan []Planned) (string, error) {
	if err := ValidatePlan(p, plan); err != nil {
		return "", err
	}
	if !HasChanges(p, plan) {
		return "", ErrNoChanges
	}
	stage, err := stagePlan(ctx, p, plan)
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stage)
	backup, err := profiles.Snapshot(p)
	if err != nil {
		return "", err
	}
	if err := commit(p, plan, stage); err != nil {
		return backup, profiles.Recover(p.Name, backup, err)
	}
	return backup, nil
}

func stagePlan(ctx context.Context, p *profiles.Profile, plan []Planned) (string, error) {
	if err := os.MkdirAll(p.ModDir(), 0755); err != nil {
		return "", err
	}
	stage, err := os.MkdirTemp(p.ModDir(), ".mcpkg-stage-")
	if err != nil {
		return "", err
	}
	if err := stageChanges(ctx, p, plan, stage); err != nil {
		os.RemoveAll(stage)
		return "", err
	}
	return stage, nil
}

func stageChanges(ctx context.Context, p *profiles.Profile, plan []Planned, stage string) error {
	managed := make(map[string]string)
	for _, item := range p.Mods {
		managed[item.Filename] = item.ProjectID
	}
	for _, entry := range plan {
		if isCurrent(p, entry) {
			continue
		}
		if err := checkInstallTarget(p, entry, managed); err != nil {
			return err
		}
		if err := download(ctx, entry.File, filepath.Join(stage, entry.File.Filename)); err != nil {
			return fmt.Errorf("%s: %w", entry.Slug, err)
		}
	}
	return nil
}

func checkInstallTarget(p *profiles.Profile, entry Planned, managed map[string]string) error {
	owner, exists := managed[entry.File.Filename]
	if exists && owner != entry.ProjectID {
		return fmt.Errorf("jar %s is managed by another mod", entry.File.Filename)
	}
	if exists {
		return nil
	}
	_, err := os.Lstat(filepath.Join(p.ModDir(), entry.File.Filename))
	if err == nil {
		return fmt.Errorf("jar %s is unmanaged; refusing overwrite", entry.File.Filename)
	}
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func commit(p *profiles.Profile, plan []Planned, stage string) error {
	for _, entry := range plan {
		if isCurrent(p, entry) {
			continue
		}
		if err := install(p, entry, stage); err != nil {
			return err
		}
	}
	return profiles.Save(p)
}

func install(p *profiles.Profile, entry Planned, stage string) error {
	index := p.Index(entry.ProjectID)
	if index >= 0 {
		old := filepath.Join(p.ModDir(), p.Mods[index].Filename)
		if err := os.Remove(old); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	source := filepath.Join(stage, entry.File.Filename)
	target := filepath.Join(p.ModDir(), entry.File.Filename)
	if err := os.Rename(source, target); err != nil {
		return err
	}
	if index >= 0 {
		p.Mods[index] = entry.Installed()
		return nil
	}
	p.Mods = append(p.Mods, entry.Installed())
	return nil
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
	req.Header.Set("User-Agent", "mcpkg/0.1.0 (Minecraft mod manager)")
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
