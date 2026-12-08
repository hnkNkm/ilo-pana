# CLAUDE.md

**[AGENTS.md](AGENTS.md) is the single source of truth** for this repository: architecture, directories, conventions, commands, testing and gotchas. Read it before changing anything. This file only repeats the rules that are most costly to miss, for tools that read nothing else.

- **Build the frontend before `go build ./...`.** `main.go` embeds `frontend/dist` (gitignored): run `cd frontend && pnpm install && pnpm build` first, or build only `./cmd/ilo-pana`.
- **After adding or changing a Wails-bound method** (`app.go`): run `wails generate module`, commit the `frontend/wailsjs/` diff, and keep the typed wrapper in `frontend/src/lib/app-client.ts` (the only importer of `$wailsjs`) in step.
- **Use the Wails CLI from the Nix flake** (`nix develop`, or direnv); never `go install` it. Frontend uses **pnpm only**.
- **One unit of work per commit**, with English conventional-commit messages. Before finishing: `gofmt -l .` (must be empty), `go vet ./...`, `go test -race ./...`, and in `frontend/`: `pnpm check && pnpm test && pnpm build`.
