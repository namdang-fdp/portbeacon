# Security Policy

## Supported versions

The latest release is the supported one. Fixes land on `main` and ship in the
next tag.

## Reporting a vulnerability

Please do **not** open a public issue. Use GitHub's
[private vulnerability reporting](https://github.com/namdang-fdp/portbeacon/security/advisories/new).

Include what you can: the version, your platform, reproduction steps, and what
an attacker gains. Expect an acknowledgement within a week.

## What it does on your machine

- **Runs other programs**: its own Go core, and `docker`, `adb`, `emulator`,
  `xcrun simctl`, `ollama` and, on macOS, `lsof`, whichever exist.
- **Ends processes when you ask**, and the processes they started if you choose
  the family. It never asks for administrator rights.
- **Writes** exports to your Downloads folder, its settings to the webview's
  storage, and a login item if you turn on start at login.
- **Has no telemetry and makes no network requests of its own.** It
  uses Docker only through a local socket.

## Scope worth knowing about

- Anything that lets untrusted input reach one of those command lines is in
  scope.
- A process is stopped only if its PID and start time match the ones that were
  confirmed. Anything that gets around that is in scope.
- The window renders process names, command lines, container logs and paths from
  the machine. A rendering path that executes them is in scope.

Denial of service against your own machine — killing your own processes — is
what the app is for, and is not a vulnerability.

## Verifying a download

Installers built by the release workflow carry a build provenance attestation:

```bash
gh attestation verify <file> --repo namdang-fdp/portbeacon
```
