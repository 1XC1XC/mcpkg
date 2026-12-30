# mcpkg v1.0.0

A profile-oriented **Minecraft Fabric mod manager** written in Go with Cobra and the Modrinth API. It prefers stable releases automatically, supports exact release selection, resolves declared dependencies across the managed profile, and inspects existing mod JARs before changing the installation.

## Build and install

From the checkout, with Go 1.21 or newer and Bash on Linux:

```sh
./build.sh                         # builds ./bin/mcpkg
./build.sh --install               # installs ~/.local/bin/mcpkg
mcpkg version
```

If your shell cannot find the installed command, add the following line to your shell startup file (for example, `~/.zshrc` for interactive Zsh or `~/.bashrc` for interactive Bash), then open a new terminal:

```sh
export PATH="$HOME/.local/bin:$PATH"
```

Use `./build.sh --install /path/to/bin` to choose another user-writable directory and add that directory to `PATH` if needed. You can invoke the build script by its absolute path from any working directory. Re-run the same install command after updating the checkout. The script builds and checks the new executable before replacing the previous one. The installed executable runs independently of the checkout, and profiles stay in their existing XDG config directory.

The first build needs the pinned dependencies in the Go module cache or access to the configured module proxy.

## Repository layout

| Path | Contents |
| --- | --- |
| `cmd/mcpkg/` | Executable entry point |
| `internal/` | CLI, Minecraft and Modrinth integration, mod management, profiles, and release metadata |
| `tools/check/` | Standalone development checks |
| `bin/` | Generated local executable |
| `docs/` | Feature inventory and verification notes |
| `archive/` | Historical source, binaries, and release archives |

### Verification

```sh
go test ./...                     # unit and fixture-based integration tests
./check.sh                         # standalone offline domain checks
./check.sh --cli ./bin/mcpkg       # include checks against the local build
./check.sh --cli mcpkg             # use the executable on PATH
```

The checker uses temporary HOME and XDG directories with synthetic fixtures and preserves its workspace on failure. See the [feature inventory](docs/FEATURES.md) and [verification notes](docs/VERIFICATION.md).

## Commands

```text
mcpkg
├── profile
│   ├── create
│   ├── list
│   ├── select
│   ├── show
│   ├── remove
│   ├── rename
│   └── refresh
├── mod
│   ├── add
│   ├── remove
│   ├── list
│   ├── search
│   ├── show
│   ├── upgrade
│   ├── repair
│   ├── version
│   ├── versions
│   ├── pin
│   └── unpin
├── launch
├── relaunch
├── version
└── completion
```

Global flags include `-d, --debug`, `--no-input`, and `--color auto|always|never`. Run `mcpkg --version` to print the CLI version and `mcpkg help mod add` for command-specific examples of accepted arguments and flags.

Use `--no-input` to disable menus in unattended runs. Use `mcpkg profile select NAME` to set the active profile for subsequent invocations. The search browser shows progress in its status line. Other interactive commands report progress on stderr. Redirected output uses plain formatting by default.

### Profiles

```sh
# A known Fabric game directory:
mcpkg profile create main --mc 26.3 --dir "$HOME/.minecraft" --no-input

# A MultiMC/Prism instance: read Minecraft and Fabric metadata from mmc-pack.json.
mcpkg profile create multimc --instance-dir "$HOME/.local/share/multimc/instances/MyInstance" --no-input

# Interactive discovery of launcher instances:
mcpkg profile create

mcpkg profile list
mcpkg profile show main
mcpkg profile select main
mcpkg profile show
mcpkg profile rename main survival
mcpkg profile refresh survival
mcpkg profile remove survival
```

`profile remove NAME` removes only the named management manifest, not Minecraft data or JARs. It intentionally retains the zero-length lock file to avoid splitting cross-process locking. Re-registering an existing instance does not silently reclaim its JARs. `profile rename OLD NEW` keeps the supported schema fields and pins, rejects an occupied name, and restores the original on ordinary removal failure; a crash between its two filesystem operations can leave both names. `profile refresh [NAME]` reads `mmc-pack.json` to update the Fabric Loader version when Minecraft itself is unchanged. It refuses to migrate the profile to a different Minecraft release or loader. Older manifests are read in place. The next save writes schema 4, preserving installed releases, pins, and dependency records while recording requested projects separately. A registered game directory is absolute; a relative `--dir` is interpreted against the invoking shell's working directory. Profile creation can register a not-yet-initialized installation, and mod installation validates its directory and loader before mutation.

For launcher instances, `net.minecraft` is the authoritative Minecraft version component, `net.fabricmc.fabric-loader` specifies the loader, and `net.fabricmc.intermediary` is supplemental evidence. The instance root and its `.minecraft` game directory are distinct. A conflicting `--mc` value is rejected rather than silently used. Each profile owns a separate game directory.

Run `mcpkg profile select` for the interactive menu or supply the name directly. Selection persists across invocations and appears in `profile list`. Renaming the active profile follows the new name. Removing it clears the selection. Existing users need to select a profile once after upgrading.

### Mods

```sh
mcpkg profile select main
mcpkg mod search sodium --compatible
mcpkg mod add sodium
mcpkg mod list                             # registered, pending, or installed
mcpkg mod upgrade                          # resolve and apply all registrations

mcpkg mod add lithium@VERSION              # register with an exact release constraint
mcpkg mod add lithium --select             # select a compatible release interactively
mcpkg mod pin sodium                       # constrain to the installed release
mcpkg mod pin sodium VERSION               # constrain to a specified release
mcpkg mod unpin sodium
mcpkg mod upgrade
mcpkg mod repair                           # restore the current resolved installation
mcpkg mod remove lithium                   # unregister and immediately remove its JAR
```

Interactive `mod upgrade` keeps each completed section in the terminal.

- **Queue** moves registrations from ◌ to ○ before resolving metadata (⇧). The final rows follow dependency order, show installed versions, and distinguish current files (✓), additions (✚), and updates (⬆). If everything is current, the command ends here.
- **Download** shows only required transfers. Progress tracks bytes received. A check appears only after the file closes and its checksums pass. Verified local adoptions skip this stage.
- **Installation** shows additions as `→ 0.9.10` and upgrades as `0.9.9 → 0.9.10` after all transfers and Fabric checks succeed. The files and profile commit together, so all installation checks appear after the profile saves. A failed commit triggers rollback. Incompatible staged Fabric metadata can trigger another resolution attempt.

Up to four workers share each independent batch. Redirected output contains static summaries. Set `NO_COLOR=1` to keep interactive updates without color.

`mod add` records the project. `@VERSION`, `--version`, and `--select` record exact constraints that take effect during `mod upgrade`. Unconstrained projects try stable, beta, then alpha releases, newest first within each channel, with backtracking when dependency constraints rule out a choice. The resolver requires explicit Minecraft and loader support for every candidate. For an installed prerelease, newer choices are tried first, then the installed release, then older choices if needed to resolve dependencies. `mod list` shows pending changes and uses shorter version labels in the terminal. The terminal list groups dependencies below the projects you added. ✓ marks installed files, ◌ marks a pending installation, and 📍 marks an exact constraint. Alpha and beta labels appear in amber on color terminals. Adding a prerelease asks for confirmation of its published channel and exact version. Upgrade asks again only for a different prerelease or a new prerelease dependency. Declining a prerelease keeps that project on its installed version or an eligible stable release for this run. New mods that depend on the declined release can stay pending while unrelated upgrades proceed. Use `--accept-prerelease` for unattended operations that should accept these builds. Redirect output or use `--color never` for full labels. `mod versions` shows stable compatible releases by default. Use `--beta`, `--alpha`, `--prerelease`, or `--all` to include other release types, and `--all-games` to broaden game and loader filters.

`mod search` opens a keyboard browser on supported Linux terminals with five results per page. Use ↑/↓ to move, Enter to inspect a project, ←/→ to change pages, Backspace to return from details, and q to quit. The browser remembers the highlighted project on each visited page. Opening a project checks its available releases against the profile's Minecraft version and loader. Dependency and JAR checks happen during installation.

Use `--plain`, `--no-input`, or redirect stdout to print one page. `--details` prints an expanded page. `--limit` sets the page size and `--offset` sets the starting result.

`mod show` displays project-level downloads, followers, publication/update dates, team members and roles when available, license, environment, source-declared disclosures, categories, links and active-profile installation data. `--body` includes the full project description. `mod show NAME@VERSION` previews an individual release: release-level downloads, compatibility metadata, files and sizes, dependency types and project identities, and optionally `--changelog`. An exact Modrinth release ID is unambiguous; matching labels are disambiguated using the selected profile when possible, otherwise rejected as ambiguous. Preview does not download JARs. `mod search --compatible` filters project-level Modrinth version/loader facets, not the complete release/dependency graph. Inspect exact releases before installing. Search details and project details use different API response structures (notably the license field).

`mod list --audit` inspects local managed and unmanaged JARs, checks known Fabric predicates, and reports unresolved identities without inventing missing dependencies. `--orphans` lists automatic dependencies not reachable from explicitly installed projects in the saved required-dependency graph; it does not delete anything and is not proof that an unmanaged JAR does not need the dependency. With both flags, audit output is limited to orphan findings. `mod remove` rejects a managed JAR whose saved hash no longer matches the physical file. Metrics are not treated as security scores. Inspection commands do not persist profile changes.

## Existing installations and conflicts

The manifest is not assumed to describe the full installation. `mod list` inspects actual JARs in the profile's `mods/` folder and reports their observed Fabric mod IDs and versions with statuses:

- **managed**: linked to the saved mcpkg manifest;
- **recognized**: readable `fabric.mod.json` but not managed;
- **unknown**: not reliably identifiable as a Fabric mod;
- **missing**: manifest entry without its JAR;
- **conflicting**: duplicate Fabric IDs, changed hashes, inconsistent identity or unsuitable file types.

`mod add ... --adopt` opts in to adoption during the next upgrade. The upgrade verifies Modrinth checksums and can adopt a matching JAR with a different local filename. Different JARs declaring the same Fabric ID are reported as duplicates and block mutation until manually reconciled. Unknown user files are preserved.

## Dependency selection

The shared resolver uses Modrinth project/version metadata, the actual Minecraft version/loader, persisted pins and the managed configuration. It recursively follows required Modrinth dependencies, considers compatible stable alternatives with bounded backtracking, and checks hard Fabric `depends`/`breaks` predicates against the known installed environment. Fabric extended-semver ranges include `26.3.x` matching `26.3` and relevant patch releases. Source constraints distinguish optional, embedded, recommended, suggested, conflicting, and required relationships.

Fabric mod identifiers and Modrinth project identifiers are **different namespaces**. An embedded Fabric-only required dependency with no reliable Modrinth project mapping is reported rather than installed by guessing a similarly named project. No dependency solver can infer undeclared requirements or guarantee that compatible metadata implies bug-free gameplay.

## Launch and diagnostic feedback

```sh
mcpkg launch -- prism-launcher -l MyInstance
mcpkg launch --auto-repair --attempts 3 -- YOUR_LAUNCH_COMMAND
mcpkg mod repair
mcpkg relaunch -- prism-launcher -l MyInstance
```

The optional `--auto-repair` path captures the actual launch process output, parses recognized Fabric Loader hard dependency failures, excludes the offending managed release, re-resolves the configuration and retries. Attempts are bounded (1–8), and repeated configurations terminate. Unrelated graphics, memory, Java, and unknown runtime exceptions are not converted into fabricated mod constraints. `--retry` performs one launcher retry without altering mods; it cannot be combined with `--auto-repair`. Launch behavior is explicit, never triggered by ordinary `mod` operations.

Run `mod repair` to restore missing managed JARs and replace files that differ from their recorded hashes or Fabric metadata. Repair uses the exact release and filename from the installed snapshot and verifies the download. Pending registrations and pins take effect on upgrade.

Place launcher flags and arguments after `--` so they reach the launcher. Launcher output and errors use their respective streams, and a final launcher failure propagates its exit code.

`relaunch` runs the same repair before starting the supplied launcher command. If repair fails, the launcher is skipped. Use `relaunch --auto-repair -- COMMAND [ARG...]` to also try alternative releases when the new launch reports an actionable Fabric dependency conflict. Close any running game before retriggering its launcher.

## File safety and limits

- Replacements are staged in the `mods` filesystem, cryptographically verified using available Modrinth hashes and inspected for Fabric metadata conflicts before installation.
- Originals are retained temporarily through the commit and restored when a normal operation fails. Profile JSON is updated after file changes complete.
- No new permanent JAR snapshots, historical rollback artifacts or persistent download cache are created. Pre-existing user backup files are preserved.
- Symlinked and other unexpected targets are rejected. Multi-file changes plus profile persistence are **not** a single crash-atomic transaction.
- Interrupted `.mcpkg-stage-*` or `.mcpkg-remove-*` directories block subsequent modifications to protect potentially recoverable originals. Inspect these before manually recovering files.
- `mod upgrade` removes managed dependencies outside the newly resolved graph. If another registration still needs a removed project, an upgrade can install it again as a dependency.

Profiles are stored in `$XDG_CONFIG_HOME/mcpkg/profiles` (default `~/.config/mcpkg/profiles`) using a versioned JSON schema.

### References

- [Modrinth API v2](https://docs.modrinth.com/api/)
- [Search projects](https://docs.modrinth.com/api/operations/searchprojects/)
- [Project metadata and links](https://docs.modrinth.com/api/operations/getprojects/)
- [Project team members](https://docs.modrinth.com/api/operations/getprojectteammembers/)
- [Release metadata](https://docs.modrinth.com/api/operations/getversionfromidornumber/)
- [Fabric mod metadata](https://docs.fabricmc.net/develop/loader/fabric-mod-json)
- [Arch Linux Go package](https://archlinux.org/packages/extra/x86_64/go/)
