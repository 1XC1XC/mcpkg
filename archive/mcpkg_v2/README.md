# mcpkg (Minecraft Package Manager)

Minecraft package manager written in Go with Cobra. mcpkg uses the official Modrinth v2 API and manages **only mods recorded in a selected profile**.

## Build

```sh
go mod tidy
go test ./...
go build -o mcpkg .
```

Target: Go 1.27.4 (Arch Linux `extra/go`, 2:1.27.4-1). The `-X:nodwarf5` shown by some builds is a compiler build suffix, not part of the `go.mod` version. `go mod tidy` requires network access to fetch Cobra and write `go.sum`.

## Usage

```sh
./mcpkg profile create default --mc 1.21.1 --dir ~/.minecraft
./mcpkg profile create Testing --mc 26.3 --dir ~/.minecraft
./mcpkg profile list
./mcpkg profile show Testing
./mcpkg --profile Testing list
./mcpkg search sodium
./mcpkg add sodium
./mcpkg add fabric-api --version VERSION_ID
./mcpkg list
./mcpkg update sodium
./mcpkg update
./mcpkg diagnose --log ~/.minecraft/logs/latest.log
./mcpkg repair --log ~/.minecraft/logs/latest.log
./mcpkg repair --apply
./mcpkg remove sodium
./mcpkg rollback --list
./mcpkg rollback BACKUP_ID
./mcpkg launch -- prism-launcher -l ExampleInstance
```

Pass `--profile NAME` before or after a subcommand to choose a profile explicitly. `profile show NAME` accepts a positional name too. Both selectors may be supplied together only when their names match. When no profile is specified, commands use `default` if it exists, otherwise the only available profile. If multiple profiles exist without `default`, the CLI lists their names in an actionable error and requires an explicit selection. This never changes the stored profile or creates a default. Profile names in existing commands remain case-sensitive.

Profiles are JSON files in `$XDG_CONFIG_HOME/mcpkg/profiles` (default `~/.config/mcpkg/profiles`). Backups live in `$XDG_STATE_HOME/mcpkg/backups` (default `~/.local/state/mcpkg/backups`).

The rename does not automatically move existing ModPilot data. To retain it, move the old `modpilot` configuration and state directories to their new `mcpkg` equivalents (under the same XDG locations), after closing any running copies.

## Scope

- Exact Modrinth version IDs and version numbers are supported through `add --version`.
- Required Modrinth dependencies are resolved recursively. Conflicting explicit version requirements stop with an error; no unsafe guesswork.
- New JAR files must be hosted on Modrinth's HTTPS CDN and match their published SHA-512 or SHA-1 checksums.
- Downloads are staged before a snapshot and installed only after successful verification. On a commit error, MCPkg attempts to restore the prior snapshot.
- Backups preserve the profile JSON and all `.jar` files in its game directory's `mods` folder. Rolling back removes JARs added since the snapshot, including untracked JARs. Existing non-JAR files are left untouched. **Back up other launchers' managed content separately.**
- Restore stages the saved JARs before removing the current ones. The multi-file replacement is not atomic; interruptions or filesystem failures during the replacement can still leave a partial restore.
- `repair` checks the pinned Modrinth dependency graph and proposes required dependencies. The optional `--log` prints recognized log messages; it does not automatically infer a minimal repair plan from arbitrary Fabric stack traces.
- `update` targets the latest compatible release returned by Modrinth. Pins remain fixed unless you explicitly update the mod.
- An existing JAR with an unmanaged filename is never overwritten by `add` or `update`.
- Minecraft itself, loader installation, local metadata inside unknown JARs, and modpacks are not managed. `launch` executes a launcher command you supply.

## Code organization

`cmd/` owns CLI presentation. `mods/` owns install plans, required dependency traversal, and verified downloads. `profiles/` owns profile persistence and snapshots. `modrinth/` owns remote API contracts. `minecraft/` owns instance paths, log inspection, and launcher invocation.

## Development conventions

Public functions orchestrate named procedures, while private helpers implement individual operations. Guard-first error handling, affirmative boolean names, reusable traversal helpers, DRY, and a preferred three-level indentation limit keep call sites readable. Extract cohesive operations, not one-line wrappers. No Viper layer is needed for these simple JSON profiles.

## Terminal presentation

On an interactive terminal, mcpkg now uses restrained headings, aligned details and columns,
selection highlights, and status symbols. Normal redirected output remains plain for shell
pipelines, scripts, and logs. All paths and identifiers remain visible and untruncated.

```sh
mcpkg profile show Testing                # styled when attached to a terminal
mcpkg --color never profile show Testing  # plain, deterministic output
mcpkg --color always profile show Testing # force ANSI output, even when redirected
```

`NO_COLOR`, `CLICOLOR=0`, `TERM=dumb`, and `CI` suppress automatic ANSI colors.
This update deliberately retains the built-in arrow-key picker rather than adding
another interactive dependency; Cobra continues to own flags, help and completion.

## Interactive profiles and shell completion

`mcpkg profile create` prompts for **profile name**, **Minecraft version**, and an instance selection when a required value or explicit game path is missing and a terminal is available. The selector detects MultiMC, Prism Launcher, and the vanilla Minecraft launcher, shows only structurally validated installations, and confirms the launcher instance root separately from its resolved game directory. Linux terminals support ↑/↓ (or j/k), Enter, and q; other terminals use a numbered fallback. A manual directory remains available. No filesystem discovery occurs when an exact `--dir` was supplied. If Modrinth responds, the version prompt shows eight recent releases; select a number or enter any version manually. Without network access, enter the version manually. The loader is **always Fabric**; no loader prompt or flag exists.

Automation never needs an interactive prompt:

```sh
mcpkg profile create survival --mc 1.21.1 --dir "$HOME/.minecraft"
mcpkg profile create --name survival --mc 1.21.1 --no-input
```

Missing required values on a noninteractive invocation return a clear error rather than hanging. `--mc` accepts the shorthand `-m`.

Cobra provides the `completion` subcommand for Bash, Zsh, Fish, and PowerShell. To enable it in Fish, for example:

```sh
mkdir -p ~/.config/fish/completions
mcpkg completion fish > ~/.config/fish/completions/mcpkg.fish
```

For Bash:

```sh
mkdir -p ~/.local/share/bash-completion/completions
mcpkg completion bash > ~/.local/share/bash-completion/completions/mcpkg
```

Shell completion suggests commands, flags, existing profile names (`--profile`), installed mod names (`remove`, `update`), backups (`rollback`), Minecraft release versions (`profile create --mc`) and Modrinth mod projects (`add`). Online suggestions require Modrinth to be reachable, and silently fall back to no suggestions if it is unavailable. Filesystem completion remains available for `--dir` and `--log`.

Existing profiles using other loaders are rejected; only Fabric is supported. Minecraft and the Fabric loader themselves still must be installed separately.

## Instance discovery and explicit path configuration

Only the interactive path performs automatic discovery. Explicit locator flags can independently resolve an instance by exact launcher root/name or instance root, without any interactive menus. Supplying an exact game directory remains the simplest, most predictable automation interface:

```sh
# No launcher discovery, prompts or directory validation: intended for automation
mcpkg profile create survival --mc 1.21.1 --dir "$HOME/.minecraft" --no-input

# Resolve a known MultiMC instance root and its .minecraft directory
mcpkg profile create rsg --mc 1.16.1 \
    --instance-dir "$HOME/.local/share/multimc/instances/MCSRRanked-Linux-1.16.1-RSG" --no-input

# Resolve by launcher identity and instance name (with optional custom data root)
mcpkg profile create mygame --mc 1.21.1 \
    --launcher multimc --instance '1.21.11' --no-input
mcpkg profile create mygame --mc 1.21.1 \
    --launcher prism --launcher-root /path/to/PrismLauncher --instance 'My Instance' --no-input
```

`--dir` always means the **Minecraft game directory**, not the launcher instance root. `--instance-dir` means the **launcher instance root** and requires recognizable MultiMC/Prism instance metadata. Supplying a `--launcher` and `--instance` pair resolves an instance by its launcher's configured `InstanceDir`. An ambiguous match reports an error instead of choosing arbitrarily. Locator flags and `--dir` must not be mixed. Profiles store optional `launcher` and `instance_dir` metadata, while existing profiles without those fields continue to load.

The discovery roots include `~/.minecraft`, `~/.local/share/multimc`, the MultiMC documented `~/.config/local/multimc`, the active XDG data home, Prism's `~/.local/share/PrismLauncher`, and Prism's Linux Flatpak data directory. Prism and MultiMC `InstanceDir` settings are honored. The vanilla launcher can expose separately configured `gameDir` paths from `launcher_profiles.json`. Portable installations and nonstandard launcher locations can be supplied manually or through `--launcher-root`.

Discovery scans only the immediate children of launcher instance directories. Valid MultiMC/Prism instances require recognizable `instance.cfg`/`mmc-pack.json` metadata. Both `.minecraft` and `minecraft` game-folder conventions are accepted; a metadata-only instance is admitted before first game launch. With no existing game folder, `.minecraft` is proposed and explicitly shown for confirmation. Folders beginning `_` (including documented `_LAUNCHER_TEMP` and `_MMC_TEMP`), dot-prefixed internal folders, files, symlink entries, and unrelated directories are excluded. Inaccessible roots are skipped, and validation never recursively scans gameplay directories.

Launcher documentation and source references:

- MultiMC folder structure: https://github.com/MultiMC/Launcher/wiki/Folder-Structure
- MultiMC instance-dir setting: https://github.com/MultiMC/Launcher/blob/develop/launcher/Application.cpp
- Prism Launcher data locations: https://prismlauncher.org/wiki/getting-started/data-location/
- Prism Launcher instance-dir setting: https://github.com/PrismLauncher/PrismLauncher/blob/develop/launcher/Application.cpp
- MultiMC temporary import directories: https://github.com/MultiMC/Launcher/issues/5311 and https://github.com/MultiMC/Launcher/issues/1971

Limitations: launcher-specific custom install locations are not exhaustively enumerable without launcher-provided settings or a supplied root. Prism's `AdditionalInstanceDirs` Qt-encoded list is not yet parsed. Discovery does not install Minecraft or Fabric, or guarantee that a metadata-only instance has been initialized. Explicit path validation is intentionally lighter than discovery so automated provisioning remains possible.

## Profile selection and missing defaults

`mcpkg profile show Testing` and `mcpkg profile show --profile Testing` are equivalent. All profile-dependent commands use a shared selection policy, including `list`, `add`, `remove`, `update`, `repair`, `rollback`, `launch`, and shell completion of installed mods and backups. Profile creation and launcher discovery remain independent.

```sh
mcpkg profile show Testing                   # explicit positional name
mcpkg --profile Testing update                # explicit global flag
mcpkg list                                    # default or sole existing profile
mcpkg profile show                            # default or sole existing profile
```

Without a `default`, a single named profile is selected automatically without prompts or persistent mutations. With multiple named profiles and no `default`, the command fails with the available names and instructions to select one; it will never guess which installation to modify. An explicit nonexistent profile produces a friendly not-found error, preserving `os.ErrNotExist` for programmatic callers.

MultiMC/Prism instance discovery was examined for this release: a directory's name is not evidence that it is an instance. A `Run` folder containing ordinary unrelated files is excluded; a `Run` folder with valid `instance.cfg` (or Minecraft metadata) is accepted, including before first launch. Launcher metadata and the game directory are examined shallowly without traversing large gameplay trees. The actual contents of any user's `Run` folder are not accessible to this build, so its status cannot be determined from the name alone.
