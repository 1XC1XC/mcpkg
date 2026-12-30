# mcpkg changelog

## v1.0.0 (2026-12-04)

- Flip the application major version, resetting minor and patch; keep persisted profile schema 3 for compatibility.
- Add `profile remove`, `profile rename`, and `profile refresh`. Guard against stale operations recreating removed profiles and lock profile creation.
- Fix Modrinth search response decoding; add profile facets, categories, sorting, pagination, and optional detail output.
- Expand `mod show` with project links, categories, team roles, environment/disclosures, full description, and release previews with optional changelogs.
- Permit profile-independent `mod versions --all-games`; enforce compatibility in ordinary release listings.
- Integrate read-only local audit and managed-orphan views into `mod list`. Protect externally changed JARs from removal.
- Add path-independent `build.sh`, optional PATH installation, pinned dependency sums, and independent `check.sh`. Remove all `*_test.go` files from this distribution.
- Preserve the prior stable-first resolver, exact versions, pins, adoption, staging, rollback and explicit bounded launch repair.

See [FEATURES.md](docs/FEATURES.md) and [VERIFICATION.md](docs/VERIFICATION.md) for scope and verification.

## v0.3.0 revised (2026-11-27)

- Reorganize the Cobra tree into `profile` and `mod`, plus `launch`, `version`, and `completion`. Remove obsolete public `diagnose`, `repair`, `dependencies`, `downgrade`, and direct top-level mod aliases.
- Select the latest compatible **stable** release automatically, with candidate backtracking across managed dependencies. Respect explicit selection of older releases, beta and alpha releases, exact version IDs and profile pins.
- Add `mod versions` release-classification flags: `--beta`, `--alpha`, `--prerelease`, `--all`, independent of `--all-games`.
- Add `mod version NAME` for local installed release inspection and `mod show NAME` for Modrinth project metadata, maintainer names and profile installation status.
- Read MultiMC/Prism `mmc-pack.json` to determine Minecraft and Fabric Loader components without interpreting the instance folder name as a version.
- Add physical JAR inventory showing managed, recognized-unmanaged, missing, unknown, and conflicting files. Detect duplicate Fabric mod IDs even when JAR filenames differ.
- Support explicit checksum-verified adoption of matching unmanaged JARs without redownloading or silently assigning ownership.
- Improve Fabric extended-semver comparisons, wildcard ranges, prereleases and the `26.3.x` base-version case.
- Retain bounded `launch --auto-repair` as the explicit runtime feedback mechanism, without a separate public repair command.
- Preserve staged verified installs, rollback on normal failures, interruption guards and existing historical user backups, without generating new persistent JAR snapshots.
- Add targeted tests for release policy, version selection, inventory conflicts, adoption, loader metadata and predicate semantics.

## v0.3.0 original development (2026-11-26)

- Add transitive Modrinth dependency traversal with bounded backtracking and version pins.
- Add Fabric metadata inspection and recognized runtime dependency failure parsing.
- Introduce versioned XDG JSON profiles, filesystem staging, Linux profile locks and safe failure recovery.

## v0.3.0 verification (historical)

Domain packages passed local tests and vet with Go 1.23.2. Command package source compiled, and selected tests passed against an **external temporary Cobra-compatible stub**. Genuine Cobra v1.8.1, the requested Arch Go 1.27.4 environment, and live Fabric game launches could not be executed in this offline container and remain unverified. No stub or toolchain substitution is included in this archive.
