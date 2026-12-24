<p align="center">
  <img src="public/portbeacon-logo.svg" alt="" width="96" height="96">
</p>

<h1 align="center">PortBeacon</h1>
<p align="center">Find what's using a port, and stop it.</p>

<p align="center">
  <a href="https://github.com/namdang-fdp/portbeacon/actions/workflows/ci.yml"><img src="https://github.com/namdang-fdp/portbeacon/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/namdang-fdp/portbeacon/actions/workflows/audit.yml"><img src="https://github.com/namdang-fdp/portbeacon/actions/workflows/audit.yml/badge.svg" alt="Audit"></a>
  <a href="https://github.com/namdang-fdp/portbeacon/releases/latest"><img src="https://img.shields.io/github/v/release/namdang-fdp/portbeacon" alt="Latest release"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-blue.svg" alt="License: MIT"></a>
  <a href="https://tauri.app"><img src="https://img.shields.io/badge/built%20with-Tauri%202-24C8DB.svg" alt="Built with Tauri 2"></a>
  <a href="#install"><img src="https://img.shields.io/badge/platforms-macOS%20%7C%20Linux%20%7C%20Windows-lightgrey.svg" alt="Platforms"></a>
</p>

<p align="center">
  <img src="docs/portbeacon.png" alt="The Listening ports view: every port with its bind address, process, directory, PID and memory, beside the host's CPU and memory" width="900">
</p>

**PortBeacon is a desktop app that shows every listening TCP port on your
computer, which process owns it and which directory that process was started
from, and lets you stop it.** It also manages the Android emulators, iOS
simulators and Docker containers that opened some of those ports. It runs on
macOS, Linux and Windows.

It is a graphical answer to `lsof -i :3000`, `netstat -ano` and
`EADDRINUSE: address already in use`, with a confirmation that names exactly
what is about to stop.

---

## Contents

- [Why](#why)
- [What it does](#what-it-does)
- [Install](#install)
- [Common tasks](#common-tasks)
- [FAQ](#faq)
- [Build from source](#build-from-source)
- [How it works](#how-it-works)
- [Contributing](#contributing)

## Why

You run `npm run dev` and get `Error: listen EADDRINUSE: address already in
use :::3000`. Something is on port 3000. You do not know what, and you have
four terminals open.

The usual path is `lsof -i :3000`, squint at a PID, `kill -9` it, discover the
real server was a *child* of the thing you killed and is still holding the
port. In PortBeacon you filter for `3000`, read which project it is, and stop
the process together with everything it started.

## What it does

- **Lists every listening port** with its bind address, process, working
  directory, PID and memory. Filter by any of them, save filters you reuse, and
  group rows by process family.
- **Stops one process or its whole family.** The parent goes first, so a
  supervisor cannot restart the server you just stopped.
- **Fast Kill.** Stop every listening Node.js, Python, JVM, .NET, Go, Ruby, PHP,
  Rust or Dart process at once, after a list that names each one.
- **Marks the risky ones.** Databases, editors, container hosts, AI tools and
  system services are labelled in that list. A process is identified by PID
  *and* start time, so a reused PID is never stopped by mistake.
- **Port activity.** What opened, what closed, and when a different program took
  a port over, for as long as the app has been running.
- **System.** Recent CPU, memory and home volume use, and each disk's read and
  write speed. macOS and Linux add its response time. Linux also adds its active
  time, its temperature, and how much of the time something was stuck waiting for
  a disk.
- **Docker.** Containers on the local Docker socket, grouped by Compose project:
  start, stop, restart, and follow their logs.
- **Projects** (Linux). What each Git repository uses right now, with all its
  worktrees: agents, containers, ports and RAM. Stop the containers of a worktree
  nobody works in any more.
- **A queue for coding agents** (Linux, off until you turn it on). When Claude Code
  or Codex starts a build, a test or a container and the machine has no room for it,
  the command waits and starts by itself later. [More below](#stop-ten-agents-from-overloading-the-machine).
- **Devices.** Start, stop, restart and reset Android emulators and iOS
  simulators, and read their logs.
- **Local tools.** Running AI tools such as Claude, Codex, Ollama and llama.cpp,
  with the memory each one holds together with the programs it started, such as MCP
  servers. Also Ollama models you can unload, and JVM build daemons.
- **Export** the port list as CSV or JSON to your Downloads folder.
- **Light and dark themes**, and start at login.
- **No telemetry and no account.** It reads your machine, and that is all.

## Install

Download an installer from the
[**latest release**](https://github.com/namdang-fdp/portbeacon/releases/latest).

| Platform | File | Notes |
|---|---|---|
| macOS 13+ (Apple silicon & Intel) | `.dmg` | Unsigned — see below |
| Windows 10 / 11 | `.msi` or `-setup.exe` | Unsigned — see below |
| Linux | `.deb`, `.rpm`, `.AppImage` | x86-64 |

The builds are not code-signed: signing certificates cost money per year and
this app takes none. Release installers are built by
[`release.yml`](.github/workflows/release.yml) from the tag you can read, so
you can also just [build it yourself](#build-from-source). Each one carries a
build provenance attestation:

```bash
gh attestation verify <file> --repo namdang-fdp/portbeacon
```

**macOS.** Gatekeeper will refuse the first launch. On macOS 15 (Sequoia) and
later, open it once, then go to **System Settings → Privacy & Security** and
click **Open Anyway**. On macOS 14 and earlier, right-click the app →
**Open**. Either way, this also works:

```bash
xattr -dr com.apple.quarantine /Applications/PortBeacon.app
```

**Windows.** SmartScreen shows "Windows protected your PC" — click
**More info → Run anyway**.

**Linux.** The builds need glibc 2.35 or newer (Ubuntu 22.04, Debian 12,
Fedora 36). To run the `.AppImage`, make it executable first.

## Common tasks

### Find out what is running on port 3000

Open PortBeacon and type `3000` in the filter. The row shows the process, the
directory it was started from, its memory and its PID.

The terminal equivalents, for reference:

```bash
lsof -nP -iTCP:3000 -sTCP:LISTEN
```

```bash
netstat -ano | findstr :3000
```

### Stop the process using a port

Open the row with **Inspect**, then **Stop family…** to stop the process and
everything it started, or **Stop process…** for that one alone. Stopping only
`npm run dev` or `dotnet watch` can leave the real server running and still
holding the port.

### Stop every Node.js (or Python, or JVM) process at once

**Fast Kill…** on the Listening ports view. Choose a runtime, read the list,
confirm.

### Stop an Android emulator or iOS simulator

The **Devices** view. Restart keeps the data. Reset erases it, and says so
before you agree.

### Stop ten agents from overloading the machine

Linux only. Turn on **Queue heavy commands from agents** in **Settings**. PortBeacon
first shows which files it changes and the exact lines: a hook in Claude Code's
settings, and one line in your shell's startup file that acts only for Codex.

From then on, a heavy command of an agent starts only when there is enough free RAM,
the disk is not busy, and not too many others run. Otherwise it waits in line, and the
agent is told to keep waiting. **Projects** shows who runs and who waits, with **Run
now** and **Cancel**. Your own terminal is never held back.

Settings suggests limits from your RAM, processor and disk, and you can change each one.
PortBeacon does not need to stay open. It remembers how much memory and time each kind
of command took, but never its arguments. Turning it off puts the files back, so do
that before you uninstall PortBeacon: the queue works without the app.

The same from a terminal, with the `portbeacon-core` that is installed next to the app:

```bash
portbeacon-core gate on       # shows the changes and asks
portbeacon-core gate status
portbeacon-core gate set jobs 3
portbeacon-core gate off
```

A command that an agent calls by its full path does not wait, and other agents than
these two are not covered yet.

## FAQ

### Is PortBeacon free?

Yes. MIT licensed, no paid tier, no account.

### Does it send anything over the network?

No. There is no telemetry, no update check and no analytics. It reads local
process and socket state. It writes when you export a file, and when you use the
queue for agents.

### Do I need sudo or admin rights?

Not for your own processes. PortBeacon does not ask for elevation, so a process
owned by another user shows up without its details and cannot be stopped here.

### Is it safe to stop a process from here?

For dev servers, yes: that is what it is for. Processes are force stopped, so
anything unsaved in them is lost. Nothing is stopped without a confirmation.

### Does it work with Docker, WSL or Podman?

The **Docker** view uses the current Docker context when that is a local socket.
Remote contexts are refused. Podman has no view of its own.

### Does it run in the background?

While the window is hidden, yes: use **Hide PortBeacon** in the tray menu.
Closing the window quits the app.

## Build from source

Prerequisites: [Rust](https://rustup.rs), [Go](https://go.dev/dl/) 1.25+, Node 24+, and the
[Tauri system dependencies](https://tauri.app/start/prerequisites/) for your
platform.

```bash
git clone https://github.com/namdang-fdp/portbeacon.git
```

```bash
cd portbeacon && npm install
```

```bash
npm run tauri dev          # the real app
```

```bash
npm run tauri build        # a bundle in src-tauri/target/release/bundle
```

[CONTRIBUTING.md](CONTRIBUTING.md) lists the tests and checks.

## How it works

A small [Tauri 2](https://tauri.app) shell in Rust opens a native webview and
starts `portbeacon-core`, a Go process that does the work. They talk over the
core's standard input and output, so PortBeacon opens no port of its own. The
core scans every few seconds, keeps the history, and calls `docker`, `adb`,
`emulator`, `xcrun` and `ollama` when they are installed. The window is React.

[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) maps the code. The repository also
holds the earlier Rust and TypeScript app, which is not released.

## Contributing

Issues and small focused pull requests are welcome — see
[CONTRIBUTING.md](CONTRIBUTING.md). By participating you agree to the
[Code of Conduct](CODE_OF_CONDUCT.md). Security reports go through
[SECURITY.md](SECURITY.md), privately.

## License

PortBeacon is based on [portiye](https://github.com/mustafasavul/portiye) by
Mustafa Savul. The upstream copyright notice and full [MIT license](LICENSE)
are included in the source and app bundles. See [NOTICE](NOTICE).
