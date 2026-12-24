# Architecture

A map for reading the code for the first time. The reasons behind the decisions,
and the traps that cost debugging time, are in [CLAUDE.md](../CLAUDE.md).

The repository builds two apps from one Tauri shell. PortBeacon is the released
one. The earlier Rust and TypeScript app, which it replaced, sits behind the
`legacy` Cargo feature until PortBeacon covers the features worth keeping
([checklist](../tasks/todo.md)).

| | PortBeacon (default) | Legacy (`--features legacy`) |
|---|---|---|
| Run it | `npm run tauri dev` | `npm run legacy:dev` |
| Page | `workbench.html`, [`src/workbench/`](../src/workbench) (JavaScript) | `index.html`, [`src/App.tsx`](../src/App.tsx) (TypeScript) |
| Logic | Go, [`backend/`](../backend), as a sidecar process | Rust, [`src-tauri/src/`](../src-tauri/src) |
| Released | yes | no |

[`lib.rs`](../src-tauri/src/lib.rs) holds both `run()` functions. The default build
compiles none of the legacy Rust modules, and the legacy build none of the bridge.

## PortBeacon

```mermaid
flowchart LR
  UI["Window: workbench"]
  Bridge["bridge.rs"]
  Core["portbeacon-core (Go)"]
  OS["OS sockets and processes"]
  Tools["docker, adb, simctl, ollama"]
  UI -->|"go_request"| Bridge
  Bridge -->|"stdin: JSON lines"| Core
  Core -->|"stdout: JSON lines"| Bridge
  Core --> OS
  Core --> Tools
```

The bridge starts the sidecar on the first request and again after it exits.
Requests run concurrently and replies arrive in any order, so a slow container
stop does not hold up the port list.

```json
{"id": 1, "method": "ports", "params": null}
{"id": 1, "result": {"at": "…", "listeners": []}}
{"id": 2, "result": null, "error": "unknown method \"x\""}
```

- `id` starts at 1, and the reply carries the same one. A request line is at most 256 KiB.
- The core gives a call 10 seconds, or 40 for a container or device action. The bridge
  waits 45, then assumes the core is stuck and replaces it.
- A new method goes in two places: the `switch` in
  [`service.go`](../backend/internal/service/service.go) and the allow list in
  [`bridge.rs`](../src-tauri/src/bridge.rs).
- A process is always named by PID **and** start time, so a reused PID is refused.
- The core exits when its standard input closes, so it never outlives the app.

### The queue for agents

Linux only, in [`backend/internal/gate`](../backend/internal/gate). `portbeacon-core`
has two more ways to start, decided in `gate.Main`:

- **Under another name.** A folder on the agent's `PATH` holds links such as `npm` that
  lead to a copy of the core. Started that way it waits for its turn and then becomes
  the real `npm` with `exec`.
- **As `portbeacon-core gate …`**: the commands `on`, `off`, `status` and `set`, and two
  for internal use: `hook`, which Claude Code calls, and `watch`, which measures a
  command from outside.

No process coordinates them. They share a folder in `/tmp`, where each job is a locked
file, and the window reads the same files. What must hold:

- If anything in the queue fails, the command runs. So `wait` returns on every error.
- `decide` has no side effects. Every rule for starting is in it, and tested there.
- Nothing about a job depends on a PID: Codex's sandbox numbers processes on its own.
- Arguments are kept only as a hash, because they can hold secrets.
- Only the entries of PortBeacon are changed in the developer's files, byte by byte.

The [design](superpowers/specs/2026-12-24-projects-and-queue-design.md) has the reasons
and the measurements.

## Legacy app

```mermaid
flowchart LR
  UI["Window: React"]
  Tray["Tray menu"]
  Watch["watch.rs: 5 s poller"]
  OS["lsof / netstat + sysinfo"]
  Tools["docker, adb, simctl, ollama"]
  Watch --> OS
  Watch -->|"ports-changed"| UI
  UI -->|"invoke: cached read"| Watch
  Tray -->|"cached read"| Watch
  UI -->|"invoke"| Tools
  Tray --> Tools
```

- **One poller.** [`watch.rs`](../src-tauri/src/watch.rs) scans every five seconds, diffs the
  result into the history and emits `ports-changed`. The window and the tray read its cache.
- **Ports and kills** are in [`ports.rs`](../src-tauri/src/ports.rs): the scan, process families,
  the kill with its descendants, and the elevated retry.
- **Devices, runtimes and containers** each have a module (`avd.rs`, `sim.rs`, `runtimes.rs`,
  `docker.rs`) that runs the tool's own CLI. They refresh apart from the port scan because they
  are much slower.
- **The window** sends every kill through `killMany` in [`App.tsx`](../src/App.tsx), which asks
  through [`Confirm.tsx`](../src/Confirm.tsx) with the warnings from [`risk.ts`](../src/risk.ts).

## Pipelines

| Workflow | Runs on | Does |
|---|---|---|
| [`ci.yml`](../.github/workflows/ci.yml) | push to `main`, pull requests | Checks, lint, tests and debug bundles on Linux and Windows; macOS is built by `release.yml` |
| [`audit.yml`](../.github/workflows/audit.yml) | push to `main`, pull requests, weekly | Known vulnerabilities in npm, Cargo and Go dependencies |
| [`release.yml`](../.github/workflows/release.yml) | a `v*` tag | Drafts a release with notes, installers and build provenance |
