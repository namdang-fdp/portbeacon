# Queue and Projects Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** An agent's heavy command waits when the machine has no room for it, and a screen shows which project uses what.

**Architecture:** `portbeacon-core`, started under the name of a program such as `npm`, takes a place in a queue of locked files, waits, and then *becomes* the real command with `exec`. A detached copy of itself watches that process, measures it and gives the place back. The window reads and changes the same files through four new calls.

**Tech Stack:** Go 1.25, gopsutil 4.25.5 (no new dependency), React.

**Spec:** [the design](../specs/2026-12-24-projects-and-queue-design.md)

## Global Constraints

- Linux only. On macOS and Windows the package compiles, the calls answer "not supported", and the window shows no Projects entry and no switch.
- If anything in the queue fails, the real command runs.
- A light command gets less than 20 ms slower.
- Arguments are never stored, only their hash. A job is shown as `npm test`.
- Nothing stops or pauses a running command.
- The files of the developer are changed only after a yes, and `gate off` puts them back.
- Exit code 75 when the developer cancels a waiting command.
- User-visible text is English.

## Decided while planning

| Decision | Why |
|---|---|
| The stand-in becomes the real command instead of staying as its parent | Exit code, signals, terminal and PID are the real ones. A parent can only imitate them, and killing it would leave the command behind |
| The watcher is started before the lock is made inheritable, in a session of its own, with no input or output | Otherwise it holds the lock, or keeps the agent waiting for the end of the output |
| The lock is moved to descriptor 100 or above | A command may have been given descriptor 3 by its caller |
| The watcher keeps its measurements in the job's file | Codex's sandbox kills the watcher with the command. Whoever looks next then still has the numbers |
| The highest of the last **ten** runs counts, not five | Agents repeat a command while it fails early or is cached. Five quick runs in a row would make a heavy command look light |
| The folder inside the repository is part of the hash | `npm test` in `web` and in `api` are different commands |
| A waiting job not heard from for 10 seconds is passed over | A stopped (Ctrl+Z) stand-in would block everyone |
| The main lock is waited for at most 2 seconds, then the command runs | Same reason |
| The hook finds the stand-ins next to its own program | A session can have another `HOME` or `XDG_DATA_HOME` than the shell that turned the queue on |
| `gate off` also goes through the copies it kept | The files depend on the shell's environment, so the one that turns it off may not name the same ones |
| Projects and Settings are one pull request | The screen's button leads to the switch, so neither is finished without the other |
| A port outside Git is shown only beside something else | Desktop programs listen too, and would each become a project |
| The ports Docker publishes are read from Docker | Its own process holds them, so they lead to no folder |

## Review Focus

1. An agent runs a command with standard input or an open descriptor: it reaches the real command.
2. The queue folder exists but belongs to someone else, or is a link: the command runs without it.
3. A program is removed after `gate on`: "command not found", exit code 127, as a shell says it.
4. The settings file is a link, has no hooks, or is not valid JSON: followed, added, left alone with a message.
5. Someone changes the settings file between `gate on` and `gate off`: only PortBeacon's entry goes away.

## Part 1: the queue

All in `backend/internal/gate` unless a path is given.

### Task 1: Limits and the decision

**Files:** `limits.go`, `decide.go`, `decide_test.go`

**Produces:**
```go
type Limits struct { KeepFree uint64; Jobs int; Disk float64; Hold int } // bytes, count, percent, minutes
type Machine struct { RAM uint64; Threads int; HardDisk bool }
func Suggest(Machine) Limits
func (Changes) Apply(Limits) Limits            // Changes: the same fields as pointers, stored in limits.json
func (Limits) Check(Machine) error
type Reading struct { Available uint64; DiskWait float64 }
func decide(next Job, running []Job, now Reading, limits Limits) (start bool, reason string)
```

- [ ] Table test of `Suggest`: 8 GB and 8 threads give 1 GB, 2 jobs; 14.5 and 16 give 2 GB, 4; 64 and 32 give 8 GB, 8; a hard disk gives 15% instead of 30%; the hold is 10.
- [ ] Table test of `decide`, one row on each side of every rule: RAM, jobs, disk limit, two disk loaders, unknown beside one and beside two, nothing running starts always.
- [ ] Implement, run `go test ./internal/gate`, commit.

### Task 2: What a command is, and what it needs

**Files:** `kinds.go`, `runs.go`, `../projects/repository.go`, tests beside them

**Produces:**
```go
func kind(program string, args []string) (name string, heavy bool)
type run struct { Seconds float64; Peak uint64; Disk bool }
type guess struct { Needs uint64; Known, Disk, Light bool }
func (history) guess(arguments string, ram uint64) guess
func (*history) add(arguments string, r run)
func projects.Repository(folder string) (common, top string) // reads .git, starts no process
```

- [ ] Table test of `kind` with options that take a value (`docker compose -f a.yml up -d`, `go -C backend test`, `npm --prefix web run build`, `cargo +nightly check`), light uses (`docker ps`, `npm --version`, `go env`), the wrappers (`java … GradleWrapperMain`), and an argument that must not show.
- [ ] Test of `guess`: same arguments, other arguments, never seen, light, one heavy run among nine light ones, disk load.
- [ ] Test of `Repository`: a repository, a linked worktree, a folder below, a folder outside Git.
- [ ] Implement, test, commit.

### Task 3: The queue

**Files:** `queue_linux.go`, `queue_linux_test.go`

**Produces:** `openQueue(dir) (*queue, error)`, `(*queue) locked(func() error) error`, `(*queue) enter(Job) (Job, *os.File, error)`, `(*queue) jobs() []Job`, `(*queue) save(Job)`, `(*queue) remove(int)`.

- [ ] Tests: a folder with mode 0755 or a link is refused; numbers rise; an unlocked waiting job disappears; an unlocked running job is recorded and disappears; a job with an end time stays until then.
- [ ] Implement, test, commit.

### Task 4: The stand-in and the watcher

**Files:** `standin_linux.go`, `watch_linux.go`, `standin_linux_test.go`, `other.go`, `backend/cmd/portbeacon/main.go`, `backend/internal/host/memory.go` (the footprint function, moved from `tools`)

- [ ] Tests that build the real program and run it against fake programs in a temporary folder: exit code, death by signal, input, descriptor 3, arguments with spaces and line breaks; five jobs start in order; killing the command frees the place; a background process left behind does not keep it; a nested command does not wait; the queue folder unusable; the program missing.
- [ ] Implement, test, measure the added time, commit.

### Task 5: On, off, status, set

**Files:** `connect.go`, `connect_test.go`, `command.go`

- [ ] Tests on copies of realistic files: on then off gives the same bytes; off after someone else's change removes only the entry; no hooks yet; no file yet; a link; invalid JSON.
- [ ] Implement `gate on [--yes]`, `off`, `status`, `set <limit> <value|suggested>`; the core drops the stand-ins from its own `PATH` and refreshes the copy and the links at start.
- [ ] Try it with real agents without touching the developer's settings, then open the pull request.

## Part 2: the Projects screen

**Files:** `backend/internal/projects/projects.go`, `service.go`, `bridge.rs`, `src/workbench/Projects.jsx`, `main.jsx`, `workbench.css`

- [ ] Test of the grouping as a pure function: agents, ports, containers and jobs in, projects out; two worktrees of one repository; a folder outside Git; a container whose folder is gone.
- [ ] `projects` and `gateJob` (run now, cancel) calls; the screen as sketched in the design; every stop asks first.
- [ ] Check at 320, 768 and 1180 px and in the real window.

## Part 3: Settings and documentation

- [ ] `gate` and `gateSet` calls; the switch with a dialog that shows files and exact lines; the four limits with their suggestions.
- [ ] README, ARCHITECTURE, CHANGELOG.
