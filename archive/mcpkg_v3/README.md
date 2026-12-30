# mcpkg v0.3.0 (Minecraft Package Manager)

A Go/Cobra CLI for managing Fabric mods through the Modrinth API. `mcpkg` tracks exact
release IDs per profile and applies dependency constraints to the complete managed set.

## Build and verification

Requires Go **1.21 or newer** and Cobra **v1.8.1**. Use a currently supported Go toolchain for production builds. The minimum reflects existing uses of `slices.Contains` and built-in `max`, not a requirement to install an older compiler:

```sh
go mod tidy
go test -race ./...
go vet ./...
go build -o mcpkg .
./mcpkg version
```

Go 1.23.2 passed tests, race tests, vet and compilation with the Go 1.21 module language setting using a **temporary, external Cobra compatibility shim**. Go 1.20 language mode rejected the built-in `max`. The actual Go 1.21 toolchain and genuine Cobra dependency were unavailable; the minimum is source-derived, not an end-to-end certified toolchain floor. No shim or module replacement is distributed. A genuine Cobra build and live Minecraft launch remain required before production verification.

## Profiles and selection

```sh
mcpkg profile create Testing --mc 26.3 --dir "$HOME/.minecraft" --no-input
mcpkg profile create
mcpkg profile list
mcpkg profile show Testing
mcpkg --profile Testing profile show
mcpkg -d profile show Testing
```

When `--profile NAME` is absent, `default` wins if it exists; otherwise a sole
profile is selected. Multiple profiles without `default` prompt only in an
interactive terminal; scripts receive an actionable error. An explicit positional
profile name and `--profile` must agree. Profile display abbreviates home paths
with `~` in terminals; `--debug` shows absolute paths and instance details.

Interactive profile creation can discover structural MultiMC, Prism and vanilla
Minecraft installations. Exact `--dir`, `--instance-dir`, `--launcher` and
`--instance` selectors remain available for direct scripts. Discovery is **not**
required when the game directory is supplied.

## Mod commands

```sh
mcpkg --profile Testing search sodium
mcpkg --profile Testing versions sodium
mcpkg --profile Testing versions sodium --all
mcpkg --profile Testing add sodium
mcpkg --profile Testing add 'sodium@mc26.3-0.9.2-fabric'
mcpkg --profile Testing add sodium --version bAZQdGpg
mcpkg --profile Testing add sodium --select    # terminal-only version selector
mcpkg --profile Testing pin sodium
mcpkg --profile Testing unpin sodium
mcpkg --profile Testing downgrade sodium
mcpkg --profile Testing update sodium
mcpkg --profile Testing update           # alias: upgrade
mcpkg --profile Testing dependencies     # alias: deps; includes orphan notices
mcpkg --profile Testing list
mcpkg --profile Testing remove sodium
mcpkg --profile Testing diagnose
mcpkg --profile Testing diagnose --log ~/.minecraft/logs/latest.log
mcpkg --profile Testing repair
mcpkg --profile Testing repair --apply
mcpkg --profile Testing repair --log ~/.minecraft/logs/latest.log --apply
mcpkg --profile Testing launch -- prism-launcher -l ExampleInstance
mcpkg --profile Testing launch --auto-repair --attempts 3 -- YOUR_LAUNCH_COMMAND
```

Run `mcpkg version` for the release identifier. The root does **not** register
`--version`; `add --version` selects a *mod* release. Shell completion suggests
profiles, installed mods, projects, and compatible release labels (including
`PROJECT@RELEASE` and `add --version`). Network-derived suggestions are best-effort.

## Dependency resolution

- Project IDs identify mods; Modrinth version IDs identify exact project releases;
  developer-defined `version_number` values are labels, not general compatibility
  numbers. An exact dependency `version_id` is enforced only for its project.
- All managed projects participate in a bounded, backtracking search. Required
  dependencies are added recursively. Project-only requirements allow a compatible
  release; exact version requirements fix the release. Explicit pins are hard
  restrictions. Optional and embedded dependencies are recorded but are not
  automatically installed as separate artifacts. Incompatible dependencies
  constrain selected pairs.
- New `add` and `upgrade` operations may change other **unpinned managed** mods
  when needed for a consistent resolution. Existing releases are preferred for
  unrelated mods. A known conflict excludes its offending release and retries;
  exhausting the candidate search is an error, not proof of universal
  incompatibility.
- MultiMC/Prism `mmc-pack.json` is inspected by component UID (`net.minecraft`,
  `net.fabricmc.fabric-loader` and supplementary `net.fabricmc.intermediary`).
  Persisted and launcher metadata drift is reported; no external launcher data is
  rewritten automatically.
- Downloaded JARs are inspected for root `fabric.mod.json` before installation.
  Known `depends` and `breaks` predicates are checked against known installed
  Fabric mod IDs, provided aliases, Minecraft and Fabric Loader. Known numeric
  comparisons, wildcards, conjunction and alternatives are evaluated. Unsupported
  prerelease/extended version semantics remain **undetermined** and are not
  invented. Fabric `recommends`, `suggests`, `conflicts` and metadata provenance
  are recorded without converting them into hard dependency requirements.
- Modrinth and Fabric mod identifiers are distinct. Missing Fabric-only dependency
  IDs without an established Modrinth mapping are **reported**, not guessed and
  auto-installed from a similarly named search result.

## Diagnose and controlled runtime repair

`diagnose` reads the real managed JARs without modifying them. It reports missing,
unsafe, hash-mismatched, unmanaged, or metadata-drifted files; known Fabric
incompatibilities; and orphaned auto-installed dependencies. `--log` additionally
parses a specifically named log. It does not interpret a stale `latest.log`
without an explicit request.

`launch --auto-repair` captures the current execution's stdout/stderr into a
**temporary** log, parses recognized Fabric Loader `HARD_DEP`/`NEG_HARD_DEP`
relationships, selects alternative managed releases, and relaunches. This is
explicit opt-in, limited by `--attempts` (1–8), and terminates on repeated
configurations, unrecognized failures, unavailable candidates, pins or exhausted
attempts. The ordinary `launch` command is unchanged; `--retry` still repeats
one failed command without touching mods. `--retry` and `--auto-repair` cannot
be combined. Successful process exit does not prove complete gameplay stability.

Runtime message formats and compatibility semantics vary by Fabric Loader
version. The included parser fixture uses a real-world Fabric 0.20.1 diagnostic;
it is not a universal Fabric diagnostic interpreter. Java, Mixin, graphics and
memory failures are **not** converted into invented dependency requirements.

## Persistence and filesystem safety

Profiles live in `$XDG_CONFIG_HOME/mcpkg/profiles` (default:
`~/.config/mcpkg/profiles`). On mutation, the profile JSON is written using schema
version **3**; older compatible profiles can be loaded without read-time
migration. Managed mod entries record exact project and release IDs, download
hashes, file names, dependency relationships, explicit/automatic ownership,
Fabric metadata and pin state. Valid legacy fields are retained.

**The `rollback` command, automatic historical snapshots and permanent JAR
backup generator are removed.** Previously created user backups at
`~/.local/state/mcpkg/backups` (or `$XDG_STATE_HOME/mcpkg/backups`) are left
untouched. No permanent JAR download cache is introduced.

Before mutation, all replacement JARs are downloaded to a temporary directory
inside the mods filesystem, verified using Modrinth-published SHA-512/SHA-1
hashes, and checked for Fabric metadata conflicts. Previously installed JARs
are temporarily retained until the profile write succeeds. A normal failed
operation attempts to restore their original bytes; an incomplete recovery
reports the retained staging path. Per-profile advisory locking is provided on
Linux; non-Linux builds currently serialize only within the process.

**Crash recovery is not fully implemented.** If the process is killed between
file replacements, `.mcpkg-stage-*` or `.mcpkg-remove-*` directories may remain
inside `mods/`. A subsequent modifying command stops on these directories to
avoid destroying the only recoverable originals. Inspect and manually recover
such interrupted states before retrying. Multi-file filesystem and profile
changes are not one atomic transaction. Do not remove interrupted-stage
folders without inspecting their contents.

Existing unmanaged JARs are not overwritten. A symlinked mods directory or
managed JAR replacement is refused. No automatic orphan deletion occurs;
`mcpkg dependencies` reports candidates for deliberate removal.

## Architecture

- `cmd/`: Cobra commands, direct/interactive inputs, terminal presentation.
- `mods/`: collective resolver, release planning, Fabric checks, staging, audit.
- `profiles/`: XDG profile JSON, schema compatibility and mutation locking.
- `modrinth/`: API v2 project/release/file identity and download metadata.
- `minecraft/`: launcher discovery, installed pack metadata, JAR parsing and logs.

The implementation follows the LTS top-down, DRY, guard-first, affirmative
boolean naming and pragmatic branch-depth conventions. No extra runtime
dependencies were introduced beyond Cobra.

## References

- Modrinth API: https://docs.modrinth.com/api/
- Modrinth release endpoint: https://docs.modrinth.com/api/operations/getversion/
- Fabric loader metadata: https://docs.fabricmc.net/develop/loader/fabric-mod-json
- Fabric version-spec details: https://wiki.fabricmc.net/documentation:fabric_mod_json_spec
- Example Fabric 26.3 Iris/Sodium conflict: https://mclo.gs/0RyChQC

## Remaining verification

A complete Fabric predicate interpreter, lookup of Fabric-only mod IDs without
an established Modrinth project identity, interruption-safe crash recovery,
full multi-launcher runtime integration, and genuine Cobra compilation on supported Go toolchains
are **not yet verified or completed**. This is a working development snapshot,
not a claim that every possible dependency graph or Minecraft launch succeeds.
