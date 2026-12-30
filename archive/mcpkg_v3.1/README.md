# mcpkg v0.3.0

A profile-oriented **Minecraft Fabric mod manager** written in Go with Cobra and the Modrinth API. It selects stable releases automatically, supports exact release selection, resolves declared dependencies across the managed profile, and inspects existing mod JARs before changing the installation.

## Build on Arch Linux

Install the current Go compiler from Arch's repositories:

```sh
sudo pacman -Syu go
unzip mcpkg-v0.3.0-revised.zip
cd mcpkg
go mod tidy
go test ./...
go vet ./...
go build -o mcpkg .
./mcpkg version
```

The project declares `go 1.21` for source compatibility and Cobra `v1.8.1` in `go.mod`; Arch's pacman package provides the system Go toolchain. The build downloads Cobra through the Go module system when it is not cached. Check the installed version with `go version`.

**Verification scope:** domain tests for `mods`, `minecraft`, `profiles`, and `modrinth` passed using the available Go 1.23.2 toolchain. Selected `cmd` tests and compilation passed with a temporary external Cobra-compatible stub. The genuine Cobra module could not be fetched in this offline environment; therefore a full real-Cobra build, tests on Arch's Go 1.27.4 toolchain, and live Minecraft launch are **not verified** here. No stub is packaged.

## Commands

```text
mcpkg
├── profile
│   ├── create
│   ├── list
│   └── show
├── mod
│   ├── add
│   ├── remove
│   ├── list
│   ├── search
│   ├── show
│   ├── update
│   ├── version
│   ├── versions
│   ├── pin
│   └── unpin
├── launch
├── version
└── completion
```

Global flags: `-p, --profile NAME`, `-d, --debug`, `--color auto|always|never`.

### Profiles

```sh
# A known Fabric game directory:
./mcpkg profile create main --mc 26.3 --dir "$HOME/.minecraft" --no-input

# A MultiMC/Prism instance: read Minecraft and Fabric metadata from mmc-pack.json.
./mcpkg profile create multimc --instance-dir "$HOME/.local/share/multimc/instances/MyInstance" --no-input

# Interactive discovery of launcher instances:
./mcpkg profile create

./mcpkg profile list
./mcpkg profile show main
./mcpkg --profile main profile show
```

For launcher instances, `net.minecraft` is the authoritative Minecraft version component, `net.fabricmc.fabric-loader` specifies the loader, and `net.fabricmc.intermediary` is supplemental evidence. The instance root and its `.minecraft` game directory are distinct. A conflicting `--mc` value is rejected rather than silently used. An explicit `--profile NAME` takes precedence; a sole profile or a profile literally named `default` can be selected implicitly. Multiple profiles without a default require interactive selection or an explicit name.

### Mods

```sh
./mcpkg -p main mod search sodium
./mcpkg -p main mod show sodium
./mcpkg -p main mod versions sodium
./mcpkg -p main mod versions sodium --beta
./mcpkg -p main mod versions sodium --alpha
./mcpkg -p main mod versions sodium --prerelease
./mcpkg -p main mod versions sodium --all
./mcpkg -p main mod versions sodium --all-games

# Select the latest compatible STABLE release and required dependencies:
./mcpkg -p main mod add sodium

# Explicit version labels, including an older stable release or beta:
./mcpkg -p main mod add sodium@0.9.2
./mcpkg -p main mod add sodium@mc26.3-0.9.3-fabric
./mcpkg -p main mod add sodium --version MODRINTH_VERSION_ID
./mcpkg -p main mod add sodium --select       # interactive version selection

# Explicit adoption of an existing checksum-identical unmanaged JAR:
./mcpkg -p main mod add sodium@0.9.2 --adopt

./mcpkg -p main mod list
./mcpkg -p main mod version sodium
./mcpkg -p main mod pin sodium
./mcpkg -p main mod unpin sodium
./mcpkg -p main mod update
./mcpkg -p main mod update sodium
./mcpkg -p main mod remove sodium
```

`mod add NAME` defaults to Modrinth `version_type=release` and does not require `@VERSION`. `mod versions NAME` lists only releases matching the profile's Minecraft version and loader, stable-only by default. `--beta`, `--alpha`, `--prerelease` and `--all` expand release classifications; `--all-games` broadens game/loader filtering independently. An explicit release request permits an available compatible prerelease. Exact Modrinth version IDs and developer-assigned version labels are distinct; ambiguous labels cause an error rather than an arbitrary selection.

Pins prevent automatic modifications by the shared resolver. Unpin before deliberately changing a pinned release. Automatic updates do not silently downgrade an installed newer prerelease solely because the default candidate policy excludes prereleases.

`mod show` displays source-reported project-level downloads, followers, publication/update dates, maintainers when available, license, environment, official Modrinth URL and active-profile installation data. Metrics are not treated as a security score. Project inspection, search, version inspection, and release listing do not save profile modifications.

## Existing installations and conflicts

The manifest is not assumed to describe the full installation. `mod list` inspects actual JARs in the profile's `mods/` folder and reports their observed Fabric mod IDs and versions with statuses:

- **managed**: linked to the saved mcpkg manifest;
- **recognized**: readable `fabric.mod.json` but not managed;
- **unknown**: not reliably identifiable as a Fabric mod;
- **missing**: manifest entry without its JAR;
- **conflicting**: duplicate Fabric IDs, changed hashes, inconsistent identity or unsuitable file types.

An existing unmanaged JAR is **not silently overwritten or claimed**. `mod add ... --adopt` verifies Modrinth SHA-1/SHA-512 against the on-disk JAR and can adopt a matching release even when its local filename differs. Different JARs declaring the same Fabric ID are reported as duplicates and block mutation until manually reconciled. Unknown user files are preserved.

## Dependency selection

The shared resolver uses Modrinth project/version metadata, the actual Minecraft version/loader, persisted pins and the managed configuration. It recursively follows required Modrinth dependencies, considers compatible stable alternatives with bounded backtracking, and checks hard Fabric `depends`/`breaks` predicates against the known installed environment. Fabric extended-semver ranges include `26.3.x` matching `26.3` and relevant patch releases. Source constraints distinguish optional, embedded, recommended, suggested, conflicting, and required relationships.

Fabric mod identifiers and Modrinth project identifiers are **different namespaces**. An embedded Fabric-only required dependency with no reliable Modrinth project mapping is reported rather than installed by guessing a similarly named project. No dependency solver can infer undeclared requirements or guarantee that compatible metadata implies bug-free gameplay.

## Launch and diagnostic feedback

```sh
./mcpkg -p main launch -- prism-launcher -l MyInstance
./mcpkg -p main launch --auto-repair --attempts 3 -- YOUR_LAUNCH_COMMAND
```

The optional `--auto-repair` path captures the actual launch process output, parses recognized Fabric Loader hard dependency failures, excludes the offending managed release, re-resolves the configuration and retries. Attempts are bounded (1–8), and repeated configurations terminate. Unrelated graphics, memory, Java, and unknown runtime exceptions are not converted into fabricated mod constraints. `--retry` performs one launcher retry without altering mods; it cannot be combined with `--auto-repair`. Launch behavior is explicit, never triggered by ordinary `mod` operations.

The former public `diagnose`, `repair`, `dependencies` and `downgrade` commands have been removed. Their applicable diagnostics and release-selection mechanisms are handled by ordinary operations and the explicit `launch --auto-repair` mode. Selecting an older release uses `mod add NAME@VERSION`.

## File safety and limits

- Replacements are staged in the `mods` filesystem, cryptographically verified using available Modrinth hashes and inspected for Fabric metadata conflicts before installation.
- Originals are retained temporarily through the commit and restored when a normal operation fails. Profile JSON is updated after file changes complete.
- No new permanent JAR snapshots, historical rollback artifacts or persistent download cache are created. Pre-existing user backup files are preserved.
- Symlinked and other unexpected targets are rejected. Multi-file changes plus profile persistence are **not** a single crash-atomic transaction.
- Interrupted `.mcpkg-stage-*` or `.mcpkg-remove-*` directories block subsequent modifications to protect potentially recoverable originals. Inspect these before manually recovering files.
- The current `mod remove` protects dependencies required by managed mods, but does not automatically delete orphaned dependencies.

Profiles are stored in `$XDG_CONFIG_HOME/mcpkg/profiles` (default `~/.config/mcpkg/profiles`) using a versioned JSON schema. The source layout is `cmd/`, `mods/`, `profiles/`, `modrinth/`, and `minecraft/`.

### References

- [Modrinth API v2](https://docs.modrinth.com/api/)
- [Fabric mod metadata](https://docs.fabricmc.net/develop/loader/fabric-mod-json)
- [Arch Linux Go package](https://archlinux.org/packages/extra/x86_64/go/)
