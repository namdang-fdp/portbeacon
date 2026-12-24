# Contributing to PortBeacon

Thanks for taking the time. Bug reports and small focused pull requests are all welcome.

## The flow

1. **Open an issue** and wait for a yes before large work. Small fixes and
   translations can go straight to a pull request.
2. **Branch** from `main`.
3. **Open a pull request.** It merges when CI is green and it has a line in
   `CHANGELOG.md` under `## [Unreleased]` (skip that for changes no user would
   notice: CI, tests, typos).

New to the code? Read [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) first.

## Getting set up

Prerequisites: [Rust](https://rustup.rs), [Go](https://go.dev/dl/) 1.25+,
[golangci-lint](https://golangci-lint.run/), Node 24+, and the
[Tauri system dependencies](https://tauri.app/start/prerequisites/).

```bash
npm install
npm run tauri dev          # builds the Go core, then opens the app
```

```bash
npm run build              # tsc + vite
npm run check              # version, locale keys, kill warnings
go -C backend test -race ./...
cd backend && gofmt -l . && golangci-lint run
cd src-tauri && cargo fmt && cargo clippy --all-targets -- -D warnings
```

The earlier Rust and TypeScript app is behind the `legacy` feature. CI still
builds and tests it:

```bash
npm run legacy:dev
cd src-tauri && cargo test --features legacy
```

[`ci.yml`](.github/workflows/ci.yml) is the source of truth for what must pass.

Touching anything inside a `#[cfg(target_os = ...)]` block? Check the Windows
target too — CI compiles Linux and Windows, a release also macOS, and a variable that only one platform's
branch uses is an unused variable on the others, which `-D warnings` turns
into a red build. Homebrew's `llvm` ships the `llvm-rc` this needs:

```bash
PATH="/opt/homebrew/opt/llvm/bin:$PATH" cargo clippy --target x86_64-pc-windows-msvc --all-targets -- -D warnings
```

Linux cannot be checked from macOS — the GTK `-sys` build scripts want dev
headers — so CI is the only Linux check.

## Before you open a pull request

- **Run it in the real app.** `npm run dev` renders in Chromium; the app ships
  on WKWebView (macOS) and WebView2 (Windows). Behaviour has diverged before —
  `window.confirm` returns without showing anything in the Tauri webview, which
  is why `Confirm.tsx` exists. Never reach for `window.confirm` or
  `window.prompt`.
- **`harness.html` does this for the legacy app.** Open it with `npm run dev` at
  [/harness.html](http://localhost:1420/harness.html): it stubs
  `window.__TAURI_INTERNALS__.invoke` with fixtures, records every command
  call in `window.__calls`, and sabotages `window.confirm` / `window.prompt`
  into returning `undefined` the way the Tauri webview does. Cancel, Esc and
  a backdrop click must each leave `window.__calls` empty; confirming must
  send exactly the PIDs the dialog named.
- **Add a test for logic, not for plumbing.** Parsers, diffing, family roots
  and CSV escaping have Rust tests; the kill-warning table has
  `scripts/risk.test.mjs`. One runnable check that fails if the logic breaks is
  enough.
- **Touching `src/risk.ts`?** That table is the only thing standing between a
  bulk kill and someone's database. `npm run check` asserts every rule still
  matches and that ordinary dev processes still do not.
- **Keep the diff small.** One change per pull request.
- **Read [CLAUDE.md](CLAUDE.md)** — it records the decisions that already have
  an answer and the traps that already cost someone a day.

## Commit messages

[Conventional Commits](https://www.conventionalcommits.org/):
`type(scope): what changed`, in the imperative, lower case. Types in use:
`feat`, `fix`, `refactor`, `docs`, `test`, `ci`, `chore`. The scope is optional
and names an area, for example `fix(docker): ...`.

## Releasing (maintainers)

Version lives in two files: `package.json` and `src-tauri/Cargo.toml`.
`tauri.conf.json` reads it out of `package.json`, and `npm run check` fails if
the two disagree. Bump both, rename `## [Unreleased]` in `CHANGELOG.md` to
`## [X.Y.Z]`, leave a new empty
`## [Unreleased]` above it, merge that to `main`, then push a matching tag:

```bash
git tag vX.Y.Z && git push origin vX.Y.Z
```

Push that one tag, never `git push --tags`: a clone with portiye as a remote
also holds its old tags, and each would start a release.

`.github/workflows/release.yml` refuses a tag that does not match the version or
has no changelog section. Otherwise it drafts a release with that section as the
notes, and attaches the macOS, Linux and Windows installers. Check it, then
publish.

## Security

Do not open a public issue for a vulnerability. See [SECURITY.md](SECURITY.md).

## Code of Conduct

This project follows the [Contributor Covenant](CODE_OF_CONDUCT.md).
