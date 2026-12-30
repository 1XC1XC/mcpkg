package minecraft

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

type Launcher struct {
	ID           string
	Name         string
	Root         string
	InstancesDir string
}

type Instance struct {
	LauncherID   string
	LauncherName string
	Name         string
	InstanceDir  string
	GameDir      string
}

type DiscoveryOptions struct {
	Home     string
	DataHome string
}

func defaultOptions() DiscoveryOptions {
	home, _ := os.UserHomeDir()
	data := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(data) {
		data = filepath.Join(home, ".local", "share")
	}
	return DiscoveryOptions{Home: home, DataHome: data}
}

func DiscoverLaunchers() []Launcher { return DiscoverAt(defaultOptions()) }

// DiscoverAt probes known roots only. It never searches arbitrary home subtrees.
func DiscoverAt(opts DiscoveryOptions) []Launcher {
	home := opts.Home
	data := opts.DataHome
	if data == "" {
		data = filepath.Join(home, ".local", "share")
	}
	roots := []Launcher{
		{ID: "multimc", Name: "MultiMC", Root: filepath.Join(data, "multimc")},
		{ID: "multimc", Name: "MultiMC", Root: filepath.Join(home, ".local", "share", "multimc")},
		{ID: "multimc", Name: "MultiMC", Root: filepath.Join(home, ".config", "local", "multimc")},
		{ID: "prism", Name: "Prism Launcher", Root: filepath.Join(data, "PrismLauncher")},
		{ID: "prism", Name: "Prism Launcher", Root: filepath.Join(home, ".var", "app", "org.prismlauncher.PrismLauncher", "data", "PrismLauncher")},
		{ID: "minecraft", Name: "Minecraft", Root: filepath.Join(home, ".minecraft")},
	}
	if runtime.GOOS == "darwin" {
		roots = append(roots, Launcher{ID: "prism", Name: "Prism Launcher", Root: filepath.Join(home, "Library", "Application Support", "PrismLauncher")})
	}
	if runtime.GOOS == "windows" {
		roots = append(roots, Launcher{ID: "prism", Name: "Prism Launcher", Root: filepath.Join(os.Getenv("APPDATA"), "PrismLauncher")})
	}
	var found []Launcher
	seen := make(map[string]bool)
	for _, launcher := range roots {
		resolved, err := filepath.EvalSymlinks(launcher.Root)
		if err != nil || !validDirectory(resolved) || seen[resolved] {
			continue
		}
		seen[resolved] = true
		launcher.Root = resolved
		if launcher.ID != "minecraft" {
			launcher.InstancesDir = resolveInstancesDir(launcher)
		}
		if launcher.ID == "minecraft" && !ValidateVanillaRoot(resolved) {
			continue
		}
		found = append(found, launcher)
	}
	return found
}

// InstanceDir can be changed in the launcher settings; it is relative to the launcher root.
func resolveInstancesDir(launcher Launcher) string {
	config := "multimc.cfg"
	if launcher.ID == "prism" {
		config = "prismlauncher.cfg"
	}
	path := "instances"
	data, err := os.ReadFile(filepath.Join(launcher.Root, config))
	if err == nil && len(data) < 1024*1024 {
		for _, line := range strings.Split(string(data), "\n") {
			key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
			if ok && strings.TrimSpace(key) == "InstanceDir" && strings.TrimSpace(value) != "" {
				path = strings.TrimSpace(value)
				break
			}
		}
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(launcher.Root, path)
	}
	return filepath.Clean(path)
}

func isLauncherInternal(name string) bool {
	// MultiMC/Prism use underscore-prefixed workspaces for imports and repairs.
	return strings.HasPrefix(name, "_") || strings.HasPrefix(name, ".")
}

// ScanInstances enumerates a single directory level; invalid/unfinished entries are skipped.
func ScanInstances(launcher Launcher) ([]Instance, error) {
	if launcher.ID == "minecraft" {
		return scanVanilla(launcher)
	}
	dir := launcher.InstancesDir
	if dir == "" {
		dir = resolveInstancesDir(launcher)
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", dir, err)
	}
	var instances []Instance
	for _, entry := range entries {
		if !entry.IsDir() || isLauncherInternal(entry.Name()) {
			continue
		}
		root := filepath.Join(dir, entry.Name())
		game, _, err := ValidateInstanceRoot(root)
		if err != nil {
			continue
		}
		canonical, err := GameDir(game)
		if err != nil {
			continue
		}
		instances = append(instances, Instance{
			LauncherID: launcher.ID, LauncherName: launcher.Name,
			Name: entry.Name(), InstanceDir: root, GameDir: canonical,
		})
	}
	sort.Slice(instances, func(i, j int) bool { return strings.ToLower(instances[i].Name) < strings.ToLower(instances[j].Name) })
	return instances, nil
}

func scanVanilla(launcher Launcher) ([]Instance, error) {
	var instances []Instance
	if ValidateVanillaRoot(launcher.Root) {
		instances = append(instances, Instance{
			LauncherID: launcher.ID, LauncherName: launcher.Name,
			Name: "Default", InstanceDir: launcher.Root, GameDir: launcher.Root,
		})
	}
	for _, filename := range []string{"launcher_profiles.json", "launcher_profiles_microsoft_store.json"} {
		path := filepath.Join(launcher.Root, filename)
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() > 4*1024*1024 {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var index struct {
			Profiles map[string]struct {
				Name    string `json:"name"`
				GameDir string `json:"gameDir"`
			} `json:"profiles"`
		}
		if json.Unmarshal(data, &index) != nil {
			continue
		}
		for id, profile := range index.Profiles {
			if profile.GameDir == "" {
				continue
			}
			path, err := GameDir(profile.GameDir)
			if err != nil || path == launcher.Root {
				continue
			}
			name := profile.Name
			if name == "" {
				name = id
			}
			instances = append(instances, Instance{
				LauncherID: launcher.ID, LauncherName: launcher.Name,
				Name: name, InstanceDir: path, GameDir: path,
			})
		}
	}
	return uniqueInstances(instances), nil
}

func uniqueInstances(items []Instance) []Instance {
	seen := make(map[string]bool)
	var unique []Instance
	for _, item := range items {
		if seen[item.GameDir] {
			continue
		}
		seen[item.GameDir] = true
		unique = append(unique, item)
	}
	sort.Slice(unique, func(i, j int) bool { return strings.ToLower(unique[i].Name) < strings.ToLower(unique[j].Name) })
	return unique
}

// FindInstance resolves a named launcher instance for noninteractive invocations.
func FindInstance(launcherID, instanceName, launcherRoot string) (Instance, error) {
	if launcherID == "" || instanceName == "" {
		return Instance{}, errors.New("--launcher and --instance must be provided together")
	}
	launchers := DiscoverLaunchers()
	if launcherRoot != "" {
		root, err := GameDir(launcherRoot)
		if err != nil {
			return Instance{}, err
		}
		launchers = []Launcher{{ID: launcherID, Name: launcherID, Root: root}}
	}
	var matches []Instance
	for _, launcher := range launchers {
		if launcher.ID != launcherID {
			continue
		}
		instances, err := ScanInstances(launcher)
		if err != nil {
			return Instance{}, err
		}
		for _, instance := range instances {
			if instance.Name == instanceName {
				matches = append(matches, instance)
			}
		}
	}
	if len(matches) != 1 {
		return Instance{}, fmt.Errorf("expected one %s instance named %q; found %d (use --instance-dir for an exact path)", launcherID, instanceName, len(matches))
	}
	return matches[0], nil
}
