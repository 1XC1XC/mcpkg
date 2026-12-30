# mcpkg 1.0.0: feature topology

Baseline: `mcpkg-v0.3.0-revised.zip`.

```
mcpkg
├── profile
│   ├── create                 retained, creation lock and explicit selection checks
│   ├── list                   marks the active profile
│   ├── select                 persist the active profile
│   ├── show                   enhanced: saved Fabric Loader version
│   ├── remove                 NEW: metadata only, Minecraft data preserved
│   ├── rename                 NEW: preserve supported profile schema and pins
│   └── refresh                NEW: reconcile launcher Fabric Loader version
├── mod
│   ├── add                    register a project with optional release constraint or adoption
│   ├── remove                 enhanced: changed-JAR hash protection
│   ├── list                   enhanced: --audit, --orphans
│   ├── search                 enhanced: facets, sorting, pagination, details
│   ├── show                   enhanced: project body, links, team roles,
│   │                                     environment and exact release preview
│   ├── upgrade                resolve and apply all registrations
│   ├── repair                 restore the exact installed snapshot
│   ├── version                retained: observed installed version
│   ├── versions               enhanced: --all-games, strict filter
│   ├── pin                    retained
│   └── unpin                  retained
├── launch                     retained: explicit launch, bounded auto-repair
├── version                    1.0.0
└── completion                 retained: Cobra shell completion; lifecycle names
```

## Review findings

| Missing or deficient capability | Resolution |
|---|---|
| Profile cannot be unregistered or renamed | `profile remove NAME` / `profile rename OLD NEW` |
| Launcher upgrades Fabric Loader but saved metadata becomes stale | `profile refresh [NAME]`; changes only loader version when Minecraft version and loader agree |
| A stale mod operation may recreate an unregistered profile | Loaded/saved manifest freshness guard and creation/lifecycle locks |
| Search uses the project detail response schema, although the search license field is a string | Separate `SearchHit` and `Project` representations |
| Search only has fixed result count and relevance | `--compatible`, `--category`, `--sort`, `--limit`, `--offset`, `--details` |
| Project details omit useful metadata | Links, categories, role, environment and body |
| Cannot preview a specific release without downloading or installing it | `mod show NAME@VERSION [--changelog]`; file metadata, declared dependency types and release-specific downloads |
| Cross-game release enumeration | `mod versions NAME --all-games` broadens the filters for the active profile |
| Inventory audit and orphan graph are domain-only | `mod list --audit` and `mod list --orphans` |
| Removing a tracked file can remove a changed artifact | Verify saved hash before removal |
| No release build script or independent checker | `build.sh`, `check.sh`, `tools/check/main.go` |

## Preserved architecture

- `cmd`: CLI parsing, completion, presentation and orchestration.
- `profiles`: XDG configuration, validated schema, locking and lifecycle.
- `minecraft`: instance discovery, loader metadata, Fabric predicates, log diagnostics.
- `modrinth`: project/release discovery, search models, metadata and public API requests.
- `mods`: dependency graph, candidate selection, physical inventory, staging and recovery.
- `release`: single application version and HTTP User-Agent.
- `checks`: separate offline domain verification and optional real CLI smoke check.

## Design boundaries

Schema 4 separates registered projects and exact constraints from the installed snapshot. Older manifests are read without rewriting them, and existing releases, pins, and dependency records carry forward on save. Each managed game directory has one owner. Search compatibility uses Modrinth facets and release metadata. Audit reports local evidence.

## API review references

- https://docs.modrinth.com/api/operations/searchprojects/
- https://docs.modrinth.com/api/operations/getprojects/
- https://docs.modrinth.com/api/operations/getprojectteammembers/
- https://docs.modrinth.com/api/operations/getversionfromidornumber/
- https://docs.modrinth.com/api/operations/getdependencies/

The existing API v2 base URL is retained; no migration to a new API version or additional loader is assumed.
