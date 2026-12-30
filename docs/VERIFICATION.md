# Verification record: mcpkg 1.0.0

## Initial release verification


Environment: Go 1.23.2, Linux amd64. Prior archived source used as the development baseline.

## Passed

- All inherited regression suites in `profiles`, `minecraft`, `modrinth`, and `mods`, run before their removal from this distribution.
- `go vet` for those domain packages, `release`, and `checks`.
- `gofmt` on Go sources, `bash -n build.sh check.sh`.
- Standalone checker, including invocation from `/tmp` (outside the source directory):

```
PASS: profile lifecycle and stale-write guard
PASS: launcher metadata refresh and migration guard
PASS: stable release and Fabric wildcard semantics
PASS: Modrinth search schema, facets and pagination
PASS: changed JAR protection and physical inventory
5 checks passed (mcpkg 1.0.0)
```

- Build help invocation from `/tmp` locates the script and prints usage.

## Not verified

- The actual complete Cobra CLI executable: the container could not resolve the Go module proxy and the required Cobra module was not cached. A genuine build attempt with network fetching disabled reports the missing module. No dependency stub, replacement, or fake executable is included. `go.mod` retains real Cobra v1.8.1; `go.sum` records the published dependency checksums from Cobra's upstream go.sum and a public Go module lockfile.
- The CLI smoke check with an actual compiled binary, including invocation by PATH, requires a successful real build. Run `./check.sh --cli ./bin/mcpkg` after building.
- Live Modrinth requests, downloading real mods, and launching Minecraft on the user's actual installation. The search check uses an isolated HTTP transport fixture shaped according to the official API documentation.
- Cross-process locks are supported on Linux; other platforms have in-process per-name locks only.

No archived source or actual Minecraft installation was modified. Only the extracted working release was changed. The historical regression tests remain available in the prior archive and are excluded from 1.0.0.

## Repository layout and installation

- `go test -mod=readonly ./...` compiled the active module and `go vet -mod=readonly ./...` passed. Historical Go modules remain under `archive/`.
- `./check.sh --cli ./bin/mcpkg` passed all six checks against the local build.
- From outside the checkout, the installer built into an isolated HOME and the CLI ran through PATH. A second install replaced the executable and preserved the profile manifest byte for byte.
- A simulated compiler failure preserved the installed executable and cleaned up the temporary build directory. Installation to a relative custom directory containing a space also succeeded.


## CLI refinement verification

- The active Go suite exercises command help and flag parsing, profile and mod workflows, completion, stream separation, dependency backtracking, transactional rollback, and restoration of missing or corrupt pinned artifacts. The tests use temporary directories and synthetic Modrinth responses.
- The compiled binary passed the standalone checks from outside the checkout. Linux pseudo-terminal verification exercised arrow selection and Ctrl-C, including restoration of terminal settings.
- Production Go source was checked for a maximum nesting depth of three, counting control-flow statements including loops and switches.
- These checks use fixture launcher commands. Live Modrinth and Minecraft sessions remain outside the test run.

## Modrinth discovery

- The production binary reported 29 public command paths and 271 flag spellings across their help screens. Command-tree tests exercise the advertised short and long flag forms. Workflow fixtures cover profile changes, launch and relaunch, and mod search, preview, installation, audit, updates, pinning and repair.
- A Linux PTY regression test checks keyboard pagination, failed-page retry, selection restoration, cached release checks and terminal restoration after Ctrl-C.
- A separate compiled CLI run swapped in a fixture transport at build time. It verified the default five-result page, plain output, empty results and the full keyboard flow. Returning to a visited page and reopening a preview made zero additional requests.
- The production binary passed the standalone CLI checker. Network and Minecraft checks used isolated fixtures and temporary profiles.

## Active profiles and deferred installation

- The race-enabled Go suite covers explicit and Linux PTY profile selection, persistence across commands, active rename and removal, legacy pins and dependency records, dependency resolution, obsolete-file rollback, and undocumented removal aliases.
- The production binary passed all six standalone checks. A separately compiled fixture build exercised registration, bulk downloads, dependency pruning, exact repair with a pending pin, immediate removal, and isolation between two game directories across processes.
- The fixture run used temporary configuration and game directories and synthetic Modrinth API and CDN responses.
