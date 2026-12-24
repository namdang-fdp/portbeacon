## What and why

<!-- What changes, and the problem it solves. Link the issue: "Closes #123". -->

## How it was tested

<!-- Commands you ran, and what you checked by hand. Tick what applies. -->

- [ ] `npm run check` and `npm run build`
- [ ] Rust: `cd src-tauri && cargo clippy --all-targets`, and `cargo test --features legacy` for the legacy app
- [ ] Go: `go -C backend test -race ./...`
- [ ] Ran in the real app (`npm run tauri dev`), not only in Vite
- [ ] UI: light and dark, at 320 / 768 / 1180 px

## Checklist

- [ ] CI is green
- [ ] `CHANGELOG.md` has a line under `## [Unreleased]` (or this change is invisible to users)
- [ ] The title is a conventional commit (`feat(scope): ...`, `fix(scope): ...`)

## Notes

<!-- Trade-offs, anything deliberately left out, anything you want a second
     pair of eyes on. -->
