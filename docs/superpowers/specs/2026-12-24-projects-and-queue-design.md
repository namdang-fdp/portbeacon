# Projects screen and a queue for heavy commands

Status: approved on 2026-12-24. What building it changed is
already in the text below, and the [plan](../plans/2026-12-24-queue-and-projects.md) says why.

## Why

One developer now runs ten coding agents in ten worktrees on one machine. Each
agent starts builds, tests and containers without knowing about the others, and
together they use up the RAM, the CPU or the disk.

An agent cannot be asked to hold back: it does not know what else is running and
it forgets. So the machine has to do it. When the next heavy command would
overload the machine, that command waits, and starts by itself when there is
room. The agent only sees a command that took longer.

The queue is hard to trust if it cannot be seen, so it comes with a screen that
shows each project: its worktrees, agents, containers, and what runs and waits.
Encrypted env files, a later feature, will live on that same screen.

What was measured on one 16-thread, 14.5 GB laptop:

- Three weeks of Claude history hold about 4,500 heavy commands. Half of the Go
  ones ended within 3 seconds, so a queue based on the command's name alone would
  mostly add delay.
- Two or more ran at once in 110 of 1,270 minutes. Overlap is rare, and it hurts.
- In 29 hours, something was stuck waiting for the disk for 90 minutes, for the
  CPU for 21, and for memory for 5. The disk counts as much as RAM.
- Containers stay after the command that started them. One had peaked at 2.6 GB.

## Goals

1. Any agent's heavy command waits when it does not fit, in the order it came.
2. A light command is not delayed: under 20 ms added.
3. The Projects screen answers "what is each project using, and who is waiting
   for what?"
4. Turning it off puts every file back as it was, apart from that one change.

## Not in this version

- macOS and Windows. The first version is for Linux. Elsewhere the Projects entry
  and the switch are not shown, and nothing else changes.
- Agents other than Claude Code and Codex.
- Hard memory limits. Linux can enforce them, but they kill instead of wait.
- Encrypted env files, and a skill that installs the queue. Both come later. The
  skill will call the same `gate on` command as the Settings switch.

## It must never

- **Break a command.** If anything in the queue fails, the real command runs.
- **Stop or pause a running command.** It only delays a start.
- **Touch the developer's own terminal.** Only commands an agent starts wait.
- **Store a full command.** Arguments can hold secrets. A job is shown as
  `npm test` or `docker compose up`, and its arguments are kept only as a hash.

## Approaches

| | For | Against |
|---|---|---|
| **MCP tool** the agent asks before heavy work | An agent can ask about the machine | It has to remember to ask, and permission is not tied to the command that then runs |
| **Hook that rewrites commands**, as [heavy-gate](https://github.com/MatiasGigena/heavy-gate) does | One setting, nothing on `PATH` | It guesses from text. Nearly every heavy command has several steps, so light steps hold a place too, and `docker` inside a script is missed |
| **Stand-ins on the agent's `PATH`** (chosen) | Only the heavy step waits, also inside scripts, for any agent, with the command unchanged | Misses programs called by full path |

The maintainer picked stand-ins. Two trials followed, with real Claude Code 2.1.354
and Codex 0.180.0. In the second, Orca ran four agents at once: Claude and Codex, each
as a chat and in a terminal. All four waited over two minutes behind two other jobs,
started in the order they came, two at a time, and reported the right result. The
trials also showed what the design has to handle:

- Codex's sandbox numbers processes on its own, so a PID means nothing outside it.
- Its sandbox can write to `/tmp`, but not to the home folder.
- A plain file lock let a later command in first.
- When the stand-in was killed, its place was freed while the real command ran on.
  Handing the lock to the real command fixes that: in a separate check it was held
  until the command ended, then let go.
- One Claude chat read "waiting, number 2 in line" as a second test run queued behind
  its own. The message has to say that this command has not started.

## How it works

```mermaid
flowchart TD
  A["Agent runs npm test"] --> B["Stand-in for npm"]
  B --> C{"Heavy kind, and not known to be light?"}
  C -->|no| R["Run the real npm"]
  C -->|yes| T["Take a number"]
  T --> D{"First in line, and does it fit?"}
  D -->|no| T
  D -->|yes| R
  R --> L["Record what it used"]
```

### The stand-ins

A folder holds one link for each of `docker`, `npm`, `npx`, `pnpm`, `yarn`,
`bun`, `bunx`, `cargo`, `go`, `mvn`, `gradle`, `java` and `pytest`. Each points to
a copy of `portbeacon-core`, which acts as a stand-in when it is started under one
of those names. The installers need no new file. It adds 2 ms to a command that is
never heavy and 7 ms to one it knows to be light, and 11 ms at the 95th percentile.

- `java` is there because `./gradlew` and `./mvnw` are called by path and start
  `java`. When `JAVA_HOME` is set they skip it, and are missed.
- A link exists only for a program the developer has, so `command -v pnpm` stays
  truthful. The copy is refreshed when PortBeacon starts, and a link for a program
  installed later is added when the next Claude session starts.
- The stand-in finds the real program on `PATH`, skipping every stand-in, and then
  *becomes* it. So arguments, input, output, signals, the exit code and even the PID
  are the real ones.
- A second copy of itself, which belongs to no one and has no output, watches the
  command from outside: it measures it and gives the place back.
- Some uses are never heavy, such as `docker ps` or `npm --version`. Those are
  replaced by the real program at once. Heavy kinds are: `docker` build, buildx, run
  and compose up/build/run; `npm`, `pnpm`, `yarn` and `bun` test, run, install, ci
  and exec; `go` and `cargo` build, test, run, vet, check, clippy and install; and
  everything from the others.
- A command started inside a job that already has its place passes straight through.
  Otherwise `npm test` calling `go test` would wait for itself.

### Reaching the agents

- **Claude Code:** one `SessionStart` hook in its settings adds the folder to `PATH`
  through `CLAUDE_ENV_FILE`. It applies to sessions started afterwards.
- **Codex:** one marked line at the end of the shell's startup file. It acts only
  when `CODEX_THREAD_ID` is set, which Codex does for its commands, so a normal
  terminal is unaffected. It applies from the next command on. For zsh the
  file is `~/.zshenv`, which was tried. For bash it is the one its login shell reads,
  which was not.
- **Orca** starts the same two programs, and its Claude chats read the developer's
  settings. An extra Claude account added in Orca reads its own copy of them, made by
  Orca at some earlier moment. So `gate on` adds the hook to those copies too, `gate
  off` removes it, and `gate status` lists each one. The Codex line sits in the
  shell's startup file, so it does not matter which settings folder Orca gives Codex.

These files belong to the developer. Before the first change, a dialog names the
files and the exact lines. Everything else in them stays as it is, a copy is kept,
a linked file is followed rather than replaced, and a settings file that does not
parse is left alone with a message. If the stand-ins' folder is ever deleted, the
changes do nothing.

`portbeacon-core gate on`, `gate off` and `gate status` do the same as the switch, and
`gate set` changes a limit.

### The queue

The queue is a folder, `/tmp/portbeacon-<user id>`, readable only by its owner. It
works with the PortBeacon window closed. If the folder belongs to someone else or
cannot be written, the command simply runs.

- Each waiting or running job is one file with a number: the agent, the folder, the
  short name, what it is expected to need, and when it came and started.
- A job ends when the real command exits: the watcher then removes the file. What
  the command leaves running, such as a server or the Gradle daemon, does not keep
  the place.
- The job also keeps its file locked, and hands that lock to the real command. This
  is for a watcher that is gone, as in Codex's sandbox, which ends it together with
  the command. A file nobody has locked is a job that is gone, and the next one to
  look removes it. None of this needs a PID.
- One more lock, held for a moment, is taken to hand out numbers and to decide.
  A waiting job looks again every half second. One that has not looked for ten
  seconds was stopped, and is passed over.

### When a job may start

Only the first in line is considered. It starts when all of these hold:

1. **RAM:** what is available now, minus what running jobs are still expected to
   take, minus what this job needs, leaves the *RAM to keep free*.
2. **CPU:** fewer jobs are running than the *jobs at once*.
3. **Disk:** in the last ten seconds, something was stuck waiting for the disk for
   less of the time than the *disk limit*. Also, two commands known to load the disk
   never run together.
4. **Unknown commands** run beside at most one other job, and count as an eighth of
   the machine's RAM, from 1 to 4 GB.

If no job is running, the first in line always starts, even when it does not fit.
Otherwise one large build could block everyone for good.

A job counts for no longer than the *longest hold*, or until it has listened on a
port for 30 seconds, as a development server does. After that its memory still shows
up as RAM that is not available. So a server or a stuck test never blocks the line.

`docker compose up` keeps its place for 60 seconds after it ends, because its
containers fill their memory after the command returns. Its file then carries an
end time in place of a lock.

### The limits belong to the developer

PortBeacon suggests four limits from the machine it runs on. Each can be changed in
Settings.

| Limit | Suggested | 8 GB, 8 threads | 14.5 GB, 16 threads | 64 GB, 32 threads |
|---|---|---|---|---|
| RAM to keep free | 15% of RAM, from 1 to 8 GB, to the nearest half | 1 GB | 2 GB | 8 GB |
| Jobs at once | One for every 4 threads, and no more than one for every 3 GB of the remaining RAM | 2 | 4 | 8 |
| Disk limit | 30%, or 15% when the home folder is on a hard disk | 30% | 30% | 30% |
| Longest hold | 10 minutes | 10 min | 10 min | 10 min |

- A limit nobody has changed follows the suggestion, also after a RAM upgrade. A
  changed one stays as it is, with the suggestion shown next to it and a button to go
  back to it.
- A change applies at once, also to jobs already waiting.
- Values that make no sense are refused with the reason: more RAM than the machine
  has, no jobs at all, or a hold of zero minutes. A disk limit of 100% turns that rule
  off.
- The suggestions are first guesses. Each decision is written with its reason to a
  small log in the queue folder, so they can be corrected from real use.

The numbers elsewhere in this document, such as what counts as light, stay inside the
program.

### What it learns

After each job the watcher records the time taken, the most RAM used, and whether
it loaded the disk.

- **RAM** is the larger of two readings, taken every second: the job's own processes
  added up, and how far the machine's available RAM fell. The second is used only
  when the job ran alone. It is what catches Docker and the Gradle daemon, which do
  the work outside the command's own processes.
- **Loaded the disk** means that, while it ran alone, something was stuck waiting
  for the disk more than 20% of the time.
- **What a command needs** is the highest of its last ten runs with the same
  arguments in the same repository. All worktrees of a repository share this. With
  other arguments, it is the highest of that command's last ten runs there. With
  neither, the command is unknown.
- **Light** means under 300 MB, under 10 seconds and no disk load, with the same
  arguments. Light commands skip the line but are still measured, so one that grows
  stops being light.

The record is kept with the stand-ins, in PortBeacon's own data folder. Codex's
sandbox cannot write there, so the result stays in the queue folder, and the next one
outside picks it up.

### What the agent sees

One line when it starts to wait, one every minute, and one when it starts. They go to
the error stream so that pipes keep working:

```text
[portbeacon] npm test has NOT started yet: the machine is busy. It is number 2 in line
and needs about 3 GB. It starts by itself. Keep waiting, and do not run it again.
[portbeacon] npm test starts now, after waiting 2 min 18 s.
```

Claude moves a command that takes over two minutes to the background and is told
when it ends. In the trial Codex stayed with the command for 140 seconds.

## The Projects screen

A new entry in the navigation, built from the cards, tables and dialogs the app
already has.

```text
Projects

Running 1    Waiting 2    Free RAM 3.4 GiB    Waiting for disk 4%

  Job                 Project     Worktree    Agent    State
  npm test            shop        checkout    Claude   Running, 2 min
  docker compose up   shop        search      Claude   1st, needs 3 GiB    [Run now] [Cancel]
  go test             blog        main        Codex    2nd                 [Run now] [Cancel]

  Project       Agents   Worktrees   Containers   RAM
  shop               2           3            6   3.0 GiB    [Open]
  blog               1           2            0   0.4 GiB    [Open]
```

Opening a project shows its worktrees, on a page of its own with a way back:

```text
< Projects    shop

  Worktree    Agents    Containers   Ports        RAM
  checkout    Claude             4   3000, 5432   1.9 GiB
  search      Claude             0                0.3 GiB
  old-login   none               2                0.8 GiB    [Stop containers…]
```

- **A project** is a Git repository, and all its worktrees belong to it. A folder
  outside Git is a project of its own.
- **Which ones are listed:** those with an agent, a listening port, a running
  container or a job. The disk is not searched for others.
- **Agents** are Claude and Codex processes, placed by the folder they run in.
  Several chats inside one process count as one.
- **Containers** are placed by the folder Docker Compose records on them. When that
  folder is gone, they are listed on their own, because those are the ones people
  forget.
- **RAM** is what the agents, everything they started, and the containers hold now.
  What they started matters: one Claude chat held 0.8 GB, 0.7 GB of it in the tool
  servers (MCP) it had opened.
- **Stop containers** appears where containers run without an agent. It lists each
  one and asks first.
- **Run now** skips the line. **Cancel** ends a waiting job with exit code 75 and
  tells the agent that the developer cancelled it. A running job has neither.
- Nothing on this screen is read while it is closed.
- When the queue is off, the top part is one line that says so, with a button to
  Settings.
- Env files will be a second part of the project's page.

**Settings** gets one switch, "Queue heavy commands from agents", which shows
whether Claude and Codex are connected, and the four limits. It starts off.

```text
Queue heavy commands from agents                                       [ On ]
Claude: connected    Codex: connected

RAM to keep free     [ 3 ] GiB    Suggested: 2 GiB   [Use suggested]
Jobs at once         [ 4 ]        Suggested for 16 threads and 14.5 GiB
Disk limit           [ 30 ] %     Suggested for a solid-state drive
Longest hold         [ 10 ] min   Suggested
```

## Where the code goes

| Part | Place |
|---|---|
| Queue, decision, learning, on/off | new `backend/internal/gate` |
| Acting as a stand-in, `gate` commands | `backend/cmd/portbeacon` |
| Projects and worktrees | new `backend/internal/projects` |
| New calls: `projects`, `gate`, `gateJob`, `gateSet` | `service.go` and the list in `bridge.rs` |
| Screen | new `src/workbench/Projects.jsx`, and `Settings.jsx` |

The decision is one function without side effects: jobs, readings and limits in,
"start" or "wait, because…" out. PortBeacon's own calls to `docker` leave the
stand-ins out of their `PATH`.

## Order of work

1. The queue, its limits and the `gate` commands, tried with real agents.
2. The Projects screen, with the queue on it.
3. The switch and the limits in Settings, and the user documentation.

Each step is a pull request that works on its own.

## How we know it works

- Table tests of the decision, one for each rule above and for its limit.
- Five waiting jobs start in the order they came.
- Killing the command frees its place at once. Killing the watcher keeps the place
  until the command ends.
- A command that leaves a process running in the background gives its place back.
- A job in a separate process namespace, as in Codex's sandbox, is seen as alive.
- Exit code, signals, input, and arguments with spaces and line breaks arrive
  unchanged. With the queue folder unusable, the command still runs.
- A light command takes less than 20 ms longer than without the queue.
- `gate on` then `gate off` leaves realistic settings and shell files identical.
- Table tests of the suggested limits, and that a changed limit survives a restart.
- With the finished program: Claude in auto mode and Codex inside its sandbox, each
  waiting more than two minutes. The first trials covered neither.
- Four jobs started together with room for only two: they take turns, and available
  RAM stays above the RAM to keep free. This was done with 500 MB each, because the
  laptop was in use.

Not repeated with the finished program: the four Orca agents, and an account of its
own in Orca. That needs the developer's real settings, so it is left to the first
days of use.

## Known limits

- About 3% of heavy commands call a program by its full path, and about 1% change
  `PATH` first, as `fnm env` does. These do not wait. Nor does `python -m pytest`.
- For zsh the Codex line runs before `~/.zprofile`. Programs in a folder that file puts
  first on `PATH`, as some version managers do, do not wait.
- A shell file that sets `ZDOTDIR` or `CLAUDE_CONFIG_DIR` is not known to an app
  started from the desktop. There `gate on` in a terminal finds the right files.
- A first run is a guess. A wrong guess can still overload the machine.
- Of 9,200 heavy steps in three weeks of history, 53% came back with the same
  arguments in the same repository, 43% with new arguments, and 4% were new. So a
  quick test with new arguments is often taken for a big one. It waits only while
  the machine is short of room, and the log will show whether that is too careful.
