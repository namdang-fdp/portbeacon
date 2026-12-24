# Projects screen and a queue for heavy commands

Status: waiting for approval. Nothing here is built yet.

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

- Windows. Nothing here has been tried there.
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

The maintainer picked stand-ins. A trial with real Claude Code 2.1.354 and Codex
0.180.0 then showed that both go through them, that a command waiting about a
minute ends normally in both, and these points the design has to handle:

- Codex's sandbox numbers processes on its own, so a PID means nothing outside it.
- Its sandbox can write to `/tmp`, but not to the home folder.
- A plain file lock let a later command in first.
- When the stand-in was killed, its place was freed while the real command ran on.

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
of those names. It starts in about 2.5 ms, and the installers need no new file.

- `java` is there because `./gradlew` and `./mvnw` are called by path and start
  `java`. When `JAVA_HOME` is set they skip it, and are missed.
- A link exists only for a program the developer has, so `command -v pnpm` stays
  truthful. The links and the copy are refreshed when PortBeacon starts, from the
  `PATH` of the developer's shell.
- The stand-in finds the real program on `PATH`, skipping its own folder. It passes
  on arguments, input, output, signals and the exit code unchanged.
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
  terminal is unaffected. It applies from the next command on. Tried with zsh and
  `~/.zshenv` on Linux. macOS reorders `PATH` after that file, so zsh there needs
  `~/.zprofile`. Bash needs the file its login shell reads.

Both files belong to the developer. Before the first change, a dialog names the
files and the exact lines. Everything else in them stays as it is, a copy is kept,
a linked file is followed rather than replaced, and a settings file that does not
parse is left alone with a message. If the stand-ins' folder is ever deleted, both
changes do nothing.

`portbeacon-core gate on`, `gate off` and `gate status` do the same as the switch.

### The queue

The queue is a folder, `/tmp/portbeacon-<user id>`, readable only by its owner. It
works with the PortBeacon window closed. If the folder belongs to someone else or
cannot be written, the command simply runs.

- Each waiting or running job is one file with a number: the agent, the folder, the
  short name, what it is expected to need, and when it came and started.
- A job ends when the real command exits: the stand-in then removes the file. What
  the command leaves running, such as a server or the Gradle daemon, does not keep
  the place.
- The job also keeps its file locked, and hands that lock to the real command. This
  is for a stand-in that was killed. A file nobody has locked is a job that is gone,
  and the next one to look removes it. While the real command still holds the lock,
  the place is kept, for ten minutes at most. None of this needs a PID.
- One more lock, held for a moment, is taken to hand out numbers and to decide.
  A waiting job looks again every half second.

### When a job may start

Only the first in line is considered. It starts when all of these hold:

1. **RAM:** what is available now, minus what running jobs are still expected to
   take, minus what this job needs, leaves at least 2 GB.
2. **CPU:** fewer jobs are running than one for every four CPU threads, with a
   minimum of two.
3. **Disk:** in the last ten seconds, something was stuck waiting for the disk less
   than 30% of the time. Also, two commands known to load the disk never run
   together. Linux only.
4. **Unknown commands** run beside at most one other job, and count as 2 GB.

If no job is running, the first in line always starts, even when it does not fit.
Otherwise one large build could block everyone for good.

A job counts for at most ten minutes, or until it has listened on a port for 30
seconds, as a development server does. After that its memory still shows up as RAM
that is not available. So a server or a stuck test never blocks the line.

`docker compose up` keeps its place for 60 seconds after it ends, because its
containers fill their memory after the command returns. Its file then carries an
end time in place of a lock.

The 2 GB and the number of jobs can be changed in Settings. The other numbers are
first guesses. Each decision is written with its reason to a small log in the
queue folder, so they can be corrected from real use.

### What it learns

After each job the stand-in records the time taken, the most RAM used, and whether
it loaded the disk.

- **RAM** is the larger of two readings, taken every second: the job's own processes
  added up, and how far the machine's available RAM fell. The second is used only
  when the job ran alone. It is what catches Docker and the Gradle daemon, which do
  the work outside the command's own processes.
- **Loaded the disk** means that, while it ran alone, something was stuck waiting
  for the disk more than 20% of the time.
- **What a command needs** is the highest of its last five runs with the same
  arguments in the same repository. All worktrees of a repository share this. With
  other arguments, it is the highest of that command's last five runs there. With
  neither, the command is unknown.
- **Light** means under 300 MB, under 10 seconds and no disk load, with the same
  arguments. Light commands skip the line but are still measured, so one that grows
  stops being light.

The record is kept with the stand-ins, in PortBeacon's own data folder. Codex's
sandbox cannot write there, so a stand-in inside it leaves its result in the queue
folder, and the next one outside picks it up.

### What the agent sees

Once when it starts to wait, then once a minute, on the error stream so that pipes
keep working:

```text
[portbeacon] npm test is waiting, 2nd in line. It needs about 3 GB and 1.2 GB is free
for it. It starts by itself: do not cancel it or run it again.
```

Claude moves a command that takes over two minutes to the background and is told
when it ends. Codex stayed with the command for the 52 seconds it waited in the
trial.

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
- **Stop containers** appears where containers run without an agent. It lists each
  one and asks first.
- **Run now** skips the line. **Cancel** ends a waiting job with exit code 75 and
  tells the agent that the developer cancelled it. A running job has neither.
- Nothing on this screen is read while it is closed.
- When the queue is off, the top part is one line that says so, with a button to
  Settings.
- Env files will be a second part of the project's page.

**Settings** gets one switch, "Queue heavy commands from agents", which shows
whether Claude and Codex are connected, and the two numbers above. It starts off.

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

1. The queue and `gate on/off/status`, tried with real agents.
2. The Projects screen, with the queue on it.
3. The Settings switch and the user documentation.

Each step is a pull request that works on its own.

## How we know it works

- Table tests of the decision, one for each rule above and for its limit.
- Five waiting jobs start in the order they came.
- Killing a stand-in keeps its place until the real command ends.
- A command that leaves a process running in the background gives its place back.
- A job in a separate process namespace, as in Codex's sandbox, is seen as alive.
- Exit code, signals, input, and arguments with spaces and line breaks arrive
  unchanged. With the queue folder unusable, the command still runs.
- A light command takes less than 20 ms longer than without the queue.
- `gate on` then `gate off` leaves realistic settings and shell files identical.
- With real agents: Claude in a terminal, in auto mode and inside an orchestrator,
  and Codex both in a terminal and through its app server, each waiting more than
  two minutes. The trial covered none of these.
- Four jobs of 3 GB each started together on the 14.5 GB laptop: they take turns,
  and available RAM stays above 2 GB.

## Known limits

- About 3% of heavy commands call a program by its full path, and about 1% change
  `PATH` first, as `fnm env` does. These do not wait. Nor does `python -m pytest`.
- A first run is a guess. A wrong guess can still overload the machine.
- Of 9,200 heavy steps in three weeks of history, 53% came back with the same
  arguments in the same repository, 43% with new arguments, and 4% were new. So a
  quick test with new arguments is often taken for a big one. It waits only while
  the machine is short of room, and the log will show whether that is too careful.
- macOS reports no time stuck waiting for the disk, so only RAM and the number of
  jobs count there.
- How Codex behaves when a command waits for more than a minute is not known yet.
