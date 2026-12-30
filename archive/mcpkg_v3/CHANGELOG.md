# mcpkg changelog

## v0.3.0 (development, 2026-11-26)

- Replace greedy per-mod traversal with bounded collective dependency resolution,
  transitive required dependencies, precise Modrinth ID semantics and backtracking.
- Add compatible release listing, explicit `PROJECT@RELEASE`, terminal version picker,
  `downgrade`, `pin`, `unpin`, and `dependencies`/orphan inspection.
- Preserve release hashes, ownership, pins, dependency metadata and Fabric IDs in
  versioned profile JSON; read compatible legacy profiles without auto-migration.
- Parse Fabric `fabric.mod.json` from JARs and compare known `depends`/`breaks`
  predicates during staging; exclude failed candidates and re-resolve.
- Add local JAR audit, structured Fabric launch log extraction and opt-in
  `launch --auto-repair` with bounded relaunches and repeated-state detection.
- Remove automatic physical snapshots, historical rollback commands and
  snapshot code. Leave existing user backup files untouched.
- Stage verified replacements, retain originals only until profile persistence,
  recover on routine failures and detect abandoned interrupted-stage directories.
- Add Linux per-profile mutation locking, manifest freshness checks, and tests for
  backtracking, pins, orphan detection, Fabric predicates, log extraction and
  persistence-failure recovery.
- Set the minimum Go version to 1.21 without changing Cobra v1.8.1 or application behavior.
  Go 1.23.2 passed local checks in Go 1.21 language mode; actual minimum-toolchain
  and genuine Cobra builds remain pending. A temporary Cobra shim was used only for testing.

## v0.2.0 (2026-11-26)

- Dedicated `mcpkg version` subcommand; no root `--version` flag. The local `add --version` pin remains.
- Interactive fallback for ambiguous profile selection, without prompts for redirected/noninteractive commands.
- Profile output retains the launcher in its concise view; debug output shows absolute paths and metadata provenance.
- Parse MultiMC/Prism `mmc-pack.json` by UID, storing Fabric Loader version when discovered and reporting mismatches before mod operations.
- Distinguish compatible, incompatible, and undetermined Modrinth release metadata; avoid fabricating loader-version requirements.
- Stage saved JARs and quarantine the current JAR set until profile persistence succeeds, with explicit recovery errors.
- Preserve legacy ModPilot profile/snapshot formats without automatic migration.
- Add regression tests for profile resolution, metadata drift, legacy JSON, unsafe JAR entries and rollback failures.

## v0.1.0

- Original versioned release with Cobra, interactive launcher discovery and terminal styling.
