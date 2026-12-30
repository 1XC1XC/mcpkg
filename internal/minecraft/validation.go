package minecraft

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// DirectoryEvidence is intentionally shallow: never traverse saves, mods or logs.
// Metadata is sufficient to recognize newly created instances before first launch.
type DirectoryEvidence struct {
	Metadata bool
	GameData bool
}

func validDirectory(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func regularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func hasGameData(path string) bool {
	for _, name := range []string{"mods", "saves", "config", "resourcepacks", "logs", "versions", "assets", "shaderpacks"} {
		if validDirectory(filepath.Join(path, name)) {
			return true
		}
	}
	for _, name := range []string{"options.txt", "servers.dat", "launcher_profiles.json", "launcher_profiles_microsoft_store.json"} {
		if regularFile(filepath.Join(path, name)) {
			return true
		}
	}
	return false
}

func readInstanceConfig(path string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	scanner := bufio.NewScanner(io.LimitReader(file, 64*1024))
	var name, instanceType bool
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		key, value, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(value) == "" {
			continue
		}
		switch strings.TrimSpace(key) {
		case "name":
			name = true
		case "InstanceType":
			instanceType = true
		}
	}
	return scanner.Err() == nil && name && instanceType
}

func readPackMetadata(path string) bool {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 1024*1024 {
		return false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var pack struct {
		Components []struct {
			UID string `json:"uid"`
		} `json:"components"`
	}
	if json.Unmarshal(data, &pack) != nil {
		return false
	}
	for _, component := range pack.Components {
		if component.UID == "net.minecraft" {
			return true
		}
	}
	return false
}

func findGameDir(root string) (string, bool) {
	choices := []string{filepath.Join(root, ".minecraft"), filepath.Join(root, "minecraft")}
	for _, path := range choices {
		if validDirectory(path) && hasGameData(path) {
			return path, true
		}
	}
	for _, path := range choices {
		if validDirectory(path) {
			return path, true
		}
	}
	return choices[0], false
}

// ValidateInstanceRoot checks the instance metadata and game directory together.
func ValidateInstanceRoot(root string) (string, DirectoryEvidence, error) {
	if !validDirectory(root) {
		return "", DirectoryEvidence{}, errors.New("instance root is not a directory")
	}
	cfg := readInstanceConfig(filepath.Join(root, "instance.cfg"))
	pack := readPackMetadata(filepath.Join(root, "mmc-pack.json"))
	gameDir, gameExists := findGameDir(root)
	evidence := DirectoryEvidence{
		Metadata: cfg || pack,
		GameData: gameExists && hasGameData(gameDir),
	}
	if !evidence.Metadata && !evidence.GameData {
		return "", evidence, errors.New("no launcher metadata or Minecraft game data")
	}
	if !evidence.Metadata {
		return "", evidence, errors.New("instance root lacks recognizable launcher metadata")
	}
	return gameDir, evidence, nil
}

// ValidateVanillaRoot accepts installed games and metadata-only launcher profiles.
func ValidateVanillaRoot(root string) bool {
	if !validDirectory(root) {
		return false
	}
	return hasGameData(root)
}

// ResolveInstanceRoot is usable without interactive launcher discovery.
func ResolveInstanceRoot(path string) (Instance, error) {
	root, err := GameDir(path)
	if err != nil {
		return Instance{}, err
	}
	game, _, err := ValidateInstanceRoot(root)
	if err != nil {
		return Instance{}, err
	}
	game, err = GameDir(game)
	if err != nil {
		return Instance{}, err
	}
	return Instance{Name: filepath.Base(root), InstanceDir: root, GameDir: game}, nil
}
