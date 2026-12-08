# Repository Guidelines

## Project Overview

**ilo-pana** is an HTTP API testing tool (curl/HTTPie-like) with two front ends over one shared core:

- **CLI**: `cmd/ilo-pana` (flags + `session` subcommand).
- **GUI**: Wails v2 desktop app at the repo root (`main.go`, `app.go`) with a Svelte 5 + TypeScript frontend in `frontend/`.

Single Go module named `ilo-pana` (go 1.24.0, NOT a github.com path): imports look like `import "ilo-pana/internal/config"`. Go deps: `wails/v2`, `golang.org/x/net` (publicsuffix), `gopkg.in/yaml.v3`.

## Architecture & Data Flow

```mermaid
flowchart LR
  CLI[cmd/ilo-pana] --> CFG[config.ParseWith] --> VAR[variables.Expander]
  CFG --> ENVF[env.Loader .env]
  CLI --> CL[client.New / Execute]
  GUI[Svelte UI] --> AC[lib/app-client.ts] --> APP[app.go App] --> SVC[internal/service]
  SVC --> EX[RequestExecutor] --> CL2[client.ExecuteForGUI]
  CL --> REQ[request.Build]
  CL --> RESP[response]
  CL2 --> REQ
  CL2 --> RESP
  CL --> SES[session.Manager]
  CL2 --> SES
  SVC --> ST[collection/environment FileStorage] --> JS[jsonstore.Store T] --> FS[(~/.ilo-pana)]
  SES --> FS
```

Pattern call-outs:
- **`App` (`app.go`) is a thin Wails facade.** No domain logic there. Logic goes in `internal/service`, which has no Wails types and is unit-tested without Wails. `App.ctx` (set in `startup`) is the parent context of requests, the handle for native dialogs and the target of runtime events. Native-only code lives next to it: `files.go` (save/open dialogs, path hygiene) and `menu.go` (macOS menu bar).
- **`frontend/src/lib/app-client.ts` is the single frontend boundary to `$wailsjs`** (builds DTOs, calls bindings). Components never import `$wailsjs` directly.
- **`client.Do(ctx)` is the single execution path.** It returns a `*client.Result` (final URL, proto, status, sorted multi-value response headers, body + `Truncated`, elapsed, redirect hops, and the request as written on the wire captured with `httptrace.WroteHeaderField`). `Execute`/`ExecuteContext` (CLI printing, honors `--fail`) and `ExecuteForGUI`/`ExecuteForGUIContext` (`(*Result).ResponseData()` in `internal/client/guidata.go` → `response.Build`; 10 MB cap, session-save problems in `.Warning`) are thin adapters. GUI code must use the latter.
- **DI**: storage interfaces (`collection.Storage`, `environment.Storage`, `session.Storage`) plus `service.Clock` (`service.RealClock()`). `NewFileStorage(dir)` takes a dir override; `""` means the default under `~/.ilo-pana/`.
- **Persistence**: `jsonstore.Store[T]` (collections, environments) writes atomically (temp file + rename) with dirs 0700 and files 0600. `internal/session` is built on the same store. Writers to one directory share a process-wide lock; `Store.Update(name, fn)` is the atomic read-modify-write used by the services and session `Save`. Writes reject names that `SanitizeName` would alter (and new names differing only by case); existing files still load.
- **Concurrency**: Wails runs bound calls concurrently, hence the per-directory store lock. `client.ExecuteContext` / `ExecuteForGUIContext` accept a `context.Context`; the GUI cancels through `RequestParams.RequestID` + `App.CancelRequest` (`RequestExecutor` tracks requests in flight), otherwise only `TimeoutMs` (default 30 s, clamped to 300 s) bounds a request. The only Wails event is `menu:action` (macOS menu → page, see `menu.go`).

## Key Directories

| Path | Purpose | Used by |
|---|---|---|
| `cmd/ilo-pana/` (`commands/session.go`) | CLI entry; `session list/show/clear` | CLI |
| `internal/config` | Flag parsing → `Config`, `BodyFormat`, `FormField`, `ErrUsage` | CLI (types shared) |
| `internal/env` | `.env` file parser (`Loader`) | CLI via `config` |
| `internal/variables` | `{{VAR}}` `Expander`, `ParseVariables` | CLI + GUI |
| `internal/request` | `Build`, `ValidateURL`, `ValidateMethod`, multipart/urlencoded bodies | CLI + GUI |
| `internal/client` | `New`, `Do`, `Execute`, `ExecuteForGUI`, `Result` | CLI + GUI |
| `internal/response` | `ResponseData` (+ `Header`, `Timing`, `SentRequest`, `Hop`, `Cookie`), `Build`, `ParseCookies`, `MaskValue`, 10 MB cap (`MaxResponseSize`, GUI path only) | CLI + GUI |
| `internal/session` | Cookie/header sessions (`Manager`, `FileStorage`, recording cookie jar) | CLI; GUI via `client.New` |
| `internal/sensitive` | `IsSensitiveHeader`, `ShouldStripOnRedirect`: the one list of secret header names | response, session, client |
| `internal/jsonstore` | Generic `Store[T]`, `ErrNotFound`, `SanitizeName` | GUI |
| `internal/collection`, `internal/environment` | Saved requests / named variable sets + `Storage` + `FileStorage` | GUI |
| `internal/service` | `RequestExecutor`, `CollectionService`, `EnvironmentService`, `OpenAPIImporter`, `Clock` | GUI |
| `internal/openapi`, `internal/curl`, `internal/assertion` | OpenAPI 3.x/Swagger 2 import; curl generate/parse; response assertions | GUI |
| `internal/capture` | Capture rules (`Rule`, `Extract`, `Sources()`): values from a response into variables | CLI (`--capture`) + GUI |
| `frontend/src/` | `App.svelte` (layout, global shortcuts), `lib/state/*.svelte.ts` (runes state), `lib/components/` (feature components), `lib/components/ui/` (shadcn-svelte primitives), `lib/*.ts` (pure logic + colocated tests): see *Frontend architecture* | GUI |
| `frontend/wailsjs/` | Generated Wails bindings, committed | GUI |

Assertion notes (`internal/assertion`): `Kinds()` lists every rule kind for the UI; JSON bodies are decoded once per `Evaluate` with exact numbers (`UseNumber`); JSON paths support `a.b`, `[0]`, `[-1]`, `[*]` and `["quoted.key"]` (wildcards: exists/contains pass on any match, equals/length/type need all); response headers are read through `lookupHeader`, the one place that knows how `ResponseData.Headers` is stored.

OpenAPI import notes: local `$ref`s are resolved for parameters, request bodies and schemas; media-level `example(s)` beat schema-generated examples; server variable defaults are substituted; a relative/missing server URL becomes a `{{baseUrl}}` prefix (reported in `Document.Warnings` / `ImportDetailed`); the media type is chosen deterministically (`application/json`, then `*+json`, then first sorted) and sets `Content-Type`; re-import only adds endpoints whose name is new (`Import` returns the number added).

## Frontend architecture

Svelte 5 (runes) + TypeScript + Vite 6 + Tailwind v4 + shadcn-svelte/bits-ui, in `frontend/`.

- **Layout** (`App.svelte`): `TopBar` (sidebar toggle, environment select, shortcuts, theme), `Sidebar` (accordion: `CollectionsPanel`, `HistoryPanel`, `EnvironmentPanel`), and `main` = `TabStrip` + `SplitView` (draggable ARIA separator, ratio in `ui`) with `RequestEditor` on top (URL bar pinned; tabs Params/Headers/Auth/Variables/Assertions/Captures/Body) and `ResponseViewer` below (Body, Headers, Cookies, Timing, Request, Captures, Assertions). Dialogs: `SaveDialog`, `EnvironmentDialog`, `ShortcutsDialog`, `ConfirmDialog`; plus `Toaster` and `DropOverlay`. Feature components are in `lib/components/`, shadcn primitives in `lib/components/ui/` (generated: don't restyle).
- **State** (`lib/state/*.svelte.ts`, runes classes, module singletons):
  - `RequestState` (`request-state.svelte.ts`): one request's editor fields, derived rules, `snapshot()` / `apply(draft)` (the `RequestDraft` format), `toRequestInput()` for sending, `setBodyKind()` (keeps `Content-Type` in step).
  - `RequestTab` (`tab.svelte.ts`: its `RequestState`, `lastResult`, `isLoading`, `savedAs`, cancellation handles) and `TabsState` (`tabs.svelte.ts`, singleton `tabs`: open next to the active tab, close, activate, cycle, snapshot/restore, at most 20).
  - `request` (`request.svelte.ts`) is a proxy onto the **active tab's** `RequestState`, so components read and bind it like a plain object (`request.url`, `bind:value={request.timeoutSec}`); tests build `RequestState` directly.
  - `AppState` (`app.svelte.ts`, singleton `app`): global data (history, collections, environments and their variables, assertion kinds, capture sources) and the actions on them: `send()`/`cancel()` act on the shown tab through `sendTab(tab)`, so a request keeps running in its tab and results never mix; loading from history/collections/imports (shown tab, or a new one), save, `closeTab` (confirms, cancels), `applyCaptures`.
  - `ui` (`ui.svelte.ts`): theme (`light|dark|system`), sidebar, split ratio, dialog flags, the editor sub-tab. `confirm` (`confirm.svelte.ts`): `await confirm.ask({title, description, confirmLabel, destructive})`, rendered by `ConfirmDialog`.
- **Boundary**: `lib/app-client.ts` is the only importer of `$wailsjs`: DTO construction, binding wrappers, clipboard (Wails runtime, `navigator.clipboard` fallback) and `onMenuAction`. Messages to the user go through `lib/notify.ts` (toasts); blocking questions through `confirm.ask`.
- **Shortcuts**: pure matching in `lib/shortcuts.ts` (`matchShortcut`, `matchTabShortcut`, `isFindShortcut`); App-wide keys are handled once in `App.svelte`, Cmd/Ctrl+F in the response pane. The `SHORTCUTS` list feeds the help dialog: update it with any new key.
- **Drafts and persistence**: `RequestDraft` (`request-draft.ts`, `DRAFT_VERSION = 5`) is the one format for tabs, history, saved requests and imports (v2 auth, v3 transport options, v4 enabled flags + raw body type, v5 captures; older entries load with defaults). Never stored: auth passwords/tokens, file contents, `sessionNew`; sensitive header values are masked in history and tabs. `ilo-pana-tabs` (`tabs-persistence.ts`, replaces the old `ilo-pana-working-draft`, which is migrated) holds the open tabs; `ilo-pana-request-history` keeps 50 entries deduplicated by method + URL. Saved requests go through `toSavedRequest`/`fromSavedRequest`: disabled rows in `disabledHeaders`/`disabledVariables`, raw body type read back from `Content-Type` (None saves no body), transport options only when not default.
- **Backend data**: `ExecuteRequest` returns `service.ExecuteResult{response, assertions, captures}`. `ResponseData` carries `status`, `proto`, `url`, headers as an ordered `[{name,value}]` list (unmasked), `contentType`, `sizeBytes`, `truncated`, `body` (text) or `bodyBase64` + `isBinary`, `elapsedMs`, `warning`, plus `timing`, `request` (as sent), `redirects` and parsed `cookies`.
- **Rendering rules**: never `JSON.parse` + `stringify` for display (it rounds big integers): Pretty is the tokenizer re-indenter in `json-format.ts`, only the tree parses (lazily, with a precision note). Bodies over 256 KB use the windowed `VirtualText`; the JSON tree is windowed too (`tree-nav.ts`). Anything shown with `{@html}` must come from an escaping function with a test.
- **Variables and chaining**: `variables.ts` mirrors the Go expander (`{{NAME}}`, request variables over the selected environment, secret-looking values masked in previews); `VarField` colours, explains and completes them. Capture rules (`captures.ts`) are sent with the request; results are written into the selected environment (`SaveEnvironment`) or, with none, the request's variables.
- **Theme and a11y**: semantic tokens in `app.css` (`text-success`, `bg-warning`, ...; light/dark), checked by `contrast.test.ts`. Icon-only buttons need `aria-label`, messages `role="status"`/`alert` (or a toast), custom controls a `focus-visible` ring.

## Development Commands

```bash
# Go (repo root)
go build -o bin/ilo-pana ./cmd/ilo-pana          # CLI
go test ./...                                    # all Go tests
go test ./internal/... ./cmd/...                 # works without frontend/dist
go test -run TestValidateURL ./internal/request  # single test
go test -race ./...
golangci-lint run                                # defaults only; no config file

# Frontend (inside frontend/, pnpm only)
pnpm install
pnpm check        # svelte-check
pnpm test         # vitest run
pnpm build        # outputs frontend/dist (required before building the GUI)

# GUI (repo root)
wails dev         # live dev; wails.json runs `pnpm install` / `pnpm dev`
wails build            # `-clean` for a fresh bundle; build/bin is gitignored
wails generate module   # regenerate frontend/wailsjs after changing App methods
```

Release: push a `v*` tag; `.github/workflows/release.yml` runs GoReleaser v2 (`.goreleaser.yml`, CLI only). `.github/workflows/ci.yml` runs gofmt, `go vet`, golangci-lint and `go test -race` (with `-tags webkit2_41` on Linux) plus the frontend check, tests and build on every push and PR. There is no Makefile and no scripts/.

## Code Conventions & Common Patterns

- **Errors**: wrap with `fmt.Errorf("context: %w", err)`. Sentinels and helpers:
  - `config.ErrUsage`: `main.go` exits 2 and prints nothing more (the flag package already printed usage).
  - `jsonstore.ErrNotFound` with `jsonstore.IsNotFound` (storages return it wrapped; use it directly, there are no per-package wrappers except `session.IsNotExist`).
  - `session.IsNotExist` delegates to `jsonstore.IsNotFound`; `jsonstore.ErrInvalidName` / `ErrNameConflict` mark rejected names.
  - Other errors are plain `fmt.Errorf`; there are no custom error types.
- **Constructors** are `NewX` (`NewApp`, `NewManager`, `NewFileStorage`, `NewRequestExecutor(environments)`, `NewCollectionService(storage, clock)`); `client.New`, `variables.New`, `response.New` and `jsonstore.New[T](dir, kind)` follow the same idea.
- **Variable expansion** `{{VAR}}` (regex `[a-zA-Z_][a-zA-Z0-9_]*`, spaces allowed). Undefined variables stay as literal `{{X}}`.
  - CLI (`config.ParseWith`): `-var` > session variables (`--session`, unless `--session-new`) > env file (`--env-file`, else `./.env` if present) > system env. Undefined variables in URL, headers and body are warned about once per name. `os.LookupEnv` is used, so an empty env value counts as defined.
  - GUI (`service.RequestExecutor.Execute`): request `Variables` > selected `Environment` > system env. The GUI never reads `.env` and never reads the process environment (`variables.NewIsolated`, so shared collections cannot exfiltrate secrets). Expansion always runs; undefined variables are reported as `undefined variables: A, B` in `ResponseData.Warning` (or appended to the error if the request fails).
- **Sensitive headers**: `internal/sensitive.IsSensitiveHeader` (exact names incl. set-cookie, proxy-authorization, x-csrf-token, plus suffixes like `*-token`, `*-api-key`) drives CLI response masking (first 6 chars + `***MASKED***`, or just `***MASKED***` for values of 10 chars or fewer; `-v` disables it) and `session show`. The GUI receives response and request headers **unmasked** and masks them in the view (per-row reveal); the frontend gets the rule list from `App.SensitiveHeaderRules()` (`lib/sensitive-headers.ts`, whose built-in defaults mirror Go's). On a redirect that changes hostname or port, `client.checkRedirect` also drops every header matching `ShouldStripOnRedirect` (sensitive set + names containing token/secret/key/auth/session/cookie); limit 10 hops.
- **Wails DTOs**: `service.RequestParams`, `service.ExecuteResult`, `response.ResponseData` and `collection.SavedRequest` have lowercase camelCase JSON tags; optional fields are `omitempty` and additive so older saved files keep loading. `[]byte` (form file contents, `bodyBase64`) travels as base64 strings. Only `app-client.ts` builds DTOs.
- **Frontend state**: Svelte 5 runes classes in `frontend/src/lib/state/`, no `svelte/store`, no callback/`bind:this` wiring between components (see *Frontend architecture*).
- **Persistence**: `~/.ilo-pana/{sessions,collections,environments}/<name>.json`. Names containing `/ \ .. ~ : * ? " < > |`, control characters, empty/`.`/`..` or >128 bytes are rejected on write, and a new name that differs only by case from an existing one is rejected. `Load`/`Delete` still sanitize so older files stay reachable. Browser-side keys (`localStorage`): `ilo-pana-tabs`, `ilo-pana-request-history`, `ilo-pana-theme`, `ilo-pana-sidebar-open`, `ilo-pana-split-ratio`.
- **Language**: English for code, comments, docs and commits.
- **Commit in work units**: one issue/feature/bugfix per commit; don't batch unrelated changes or leave several units uncommitted together.

## Important Files

- `app.go`: all Wails-bound methods. `main.go`: Wails options and `//go:embed all:frontend/dist`. `menu.go`: macOS menu bar. `files.go`: native file dialogs.
- `internal/client/client.go` (`New`, redirect policy, adapters) and `do.go` (`Do`, trace recorder): the shared request pipeline.
- `internal/config/config.go`: all CLI flags (`newFlags`), header and variable parsing.
- `internal/service/request.go`: GUI request execution, variable merging, timeout clamp.
- `internal/jsonstore/store.go`: generic JSON storage.
- `frontend/src/lib/app-client.ts`: frontend/Go boundary. `frontend/src/lib/request-draft.ts`: draft format. `frontend/src/lib/state/app.svelte.ts`: send/cancel, tabs, history, collections.
- `frontend/wailsjs/go/main/App.{js,d.ts}`, `frontend/wailsjs/go/models.ts`: generated.
- `wails.json`, `flake.nix`, `.goreleaser.yml`, `.github/workflows/{ci,release}.yml`.
- `docs/*.md` (Japanese design/roadmap notes) are partly stale: not current truth.

## Runtime/Tooling Preferences

- Dev shell: Nix flake + direnv (`.envrc` = `use flake`) provides go, gopls, golangci-lint, delve, nodejs_22, pnpm, wails and svelte-language-server. After editing `flake.nix`: `nix flake update nixpkgs` + `direnv reload`. Without Nix, install Go 1.24+, Node, pnpm and the wails CLI manually.
- **Wails CLI comes from the Nix flake.** Do NOT `go install` it: a stray `~/go/bin/wails` shadows the nixpkgs one.
- **pnpm only** (`frontend/pnpm-lock.yaml`, v9). No `packageManager` field; don't add npm/yarn lockfiles.
- Frontend: Vite 6, Svelte 5, Tailwind v4 via `@tailwindcss/vite` (no `tailwind.config.js`), shadcn-svelte (`frontend/components.json`) with bits-ui. Aliases `$lib` → `frontend/src/lib`, `$wailsjs` → `frontend/wailsjs` (also in `tsconfig.json`).
- No eslint, prettier or golangci config exists. CI requires `gofmt -l .` to be empty: format Go files you touch.

## Testing & QA

- `go test ./...` passes (about 40 Go test files). `internal/session` has a real suite (use `newManagerWithClock` and a fixed clock in the far future, since the std cookie jar uses real time).
- Style is mixed: some table-driven with `t.Run`, some plain table loops. No `testdata/` (fixtures are inline, e.g. OpenAPI specs as string consts), no build tags, no `t.Skip`, no `t.Parallel`.
- HTTP tests use `net/http/httptest` (no real network): `app_test.go`, `internal/client`, `internal/service/request_executor_test.go`. `app_test.go` exercises the `App` facade end to end via `newTestApp(t)` with `t.TempDir()` storages.
- Tests must never touch the real home dir: use `t.TempDir()` and `NewFileStorage(dir)`.
- `internal/service/helpers_test.go` has `fixedClock` and a `failingEnvironmentStorage` fake for error paths. Reuse them.
- `internal/variables` tests use `os.Setenv`; prefer `t.Setenv` for new tests. The client timeout test uses a 100 ms server delay against a 10 ms timeout.
- Frontend: Vitest 4 (node environment, default config), about 40 colocated `*.test.ts`. Rules: (1) logic worth testing lives in pure `lib/*.ts` (no DOM, no Svelte, no `$wailsjs`) with a `*.test.ts` beside it; (2) state classes (`lib/state/*.svelte.ts`) are tested by constructing them directly (`new RequestState()`, `new AppState(new TabsState(req))`) with `vi.mock('../app-client')`; (3) there are no component tests (no jsdom/testing-library): check UI changes in a browser against `pnpm exec vite preview` with an init script that mocks `window.go.main.App` (and `window.runtime`); (4) `contrast.test.ts` reads `app.css` and guards palette contrast in both themes, so new colour tokens need to pass it.
- Before finishing: `go test ./...`, and for frontend changes `pnpm check && pnpm test` in `frontend/`.

## Gotchas

- **Fresh clone breaks `go build ./...`**: `main.go` embeds `frontend/dist`, which is gitignored. Run `cd frontend && pnpm install && pnpm build` first, or build only `./cmd/ilo-pana`.
- **Adding or changing a bound method** needs three steps: edit `app.go`, run `wails generate module` (or `wails dev/build`) and commit the `frontend/wailsjs/` diff, and add a typed wrapper in `app-client.ts`. Every bound method has a wrapper in `app-client.ts`; keep it that way.
- **`internal/config/parser.go` was dead code and is deleted.** The live paths are `parseHeaders()` in `config.go` and `request.ValidateURL()` in `internal/request/request.go`; edit those. `ValidateURL` only warns on localhost/127.0.0.1/0.0.0.0/::1 (stderr); it does not block. It runs once per request, in `Build`.
- **Verbose is the `-v` flag.** There is no `API_TESTER_VERBOSE` env var, although `CLAUDE.md` still shows one.
- **CLI arguments** (`config.ParseWith`): flags may appear before and after the URL (curl style; `--` ends flags); extra positionals are a usage error (exit 2). Flags: `-X -d --data-binary --data-raw --json -F --data-urlencode -u --oauth2-bearer -H -var -timeout -v -s -i -o --raw --timing --env-file --session --session-new --session-save-headers --fail -k --cacert --cert --key --proxy --max-redirs --no-follow --connect-timeout --http1.1 --assert --assert-list --capture --session-dir --version -h`. Body flags (`config/body.go`): `-d` (repeatable, joined with `&`; `@file` strips CR/LF, `@-` is stdin), `--data-binary` (verbatim), `--data-raw` (no `@`), `--json` (one, adds JSON `Content-Type`/`Accept`), `-F key=value|key=@path[;type=][;filename=]` (multipart), `--data-urlencode key=value|key@file`; the families cannot be mixed (usage error); any of them implies POST, and `-d`-style bodies get `Content-Type` JSON if valid JSON else form-urlencoded unless `-H` gives one. `-u user[:pass]` / `--oauth2-bearer TOKEN` set `Authorization` unless `-H` does. Transport flags (`config.TransportOptions`, built by `client/transport.go`): `-k`, `--cacert`, `--cert/--key`, `--proxy` (default: environment proxy), `--max-redirs N` (0 / `--no-follow` = return the 3xx itself; N = redirects followed, default 10), `--connect-timeout`, `--http1.1`. Zero options share `http.DefaultTransport`; any option gets a dedicated clone, so call `Client.Close()` afterwards to drop its idle connections. Variables are expanded in text bodies and form values, never in file content of `-F` or binary data. An explicit `--env-file` must exist; the implicit `./.env` is optional. `-H 'Host: x'` sets `req.Host`; header names differing only in case: last wins (CLI warns). `-timeout` must not be negative. `--fail` exits 1 on HTTP ≥ 400.  `cmd/ilo-pana.run()` holds the logic (testable); `version/commit/date` vars are set by GoReleaser ldflags.
- **CLI output and exit codes** (`client.ExecuteContext`): stdout carries only the response body (raw bytes; JSON is pretty-printed only when stdout is a terminal and `--raw` is not set; `-o FILE` writes the body to a file, overwriting). The request as sent, redirect hops, response status line + headers (sorted, one line per value, secrets masked unless `-v`), session warnings and timing go to stderr; `-s` silences them (errors still print); `-i` writes the status line + headers to stdout instead. `-v` = unmasked secrets + timing. `--assert KIND:TARGET[=EXPECTED]` (`assertion.ParseSpec`; kinds that take an expected value split at the first unescaped `=`, `\=` escapes; others take the whole text as TARGET) is evaluated by `client.checkAssertions` against the raw body and unmasked headers; `[PASS]/[FAIL]` lines go to stderr even with `-s`, a failure beats `--fail`. `--capture NAME=SOURCE:EXPR` (`internal/capture`; sources `json:PATH`, `header:NAME`, `status`, `regex:PATTERN`; JSON values are exact literals) runs in `cmd/ilo-pana/capture.go` through `Client.OnResult`, for any HTTP status; values are stored in the session's `Variables` (`session.SetVariables`) and usable as `{{NAME}}` by later requests with the same `--session`, printed to stderr (masked for secret-looking names unless `-v`), and a rule that finds nothing makes the CLI exit 1 (after printing the response). `--session-dir` overrides the session directory (the `session` subcommands always use the default). Exit codes (`client.ExitCode`): 0 ok, 1 other, 2 usage, 3 connection/DNS/TLS, 4 timeout, 5 assertion failed, 22 HTTP >= 400 with `--fail`. Tests inject `Client.Stdout/Stderr` and override `isTerminal`.
- **Sessions**: `--session NAME` creates a missing session on first save; `--session-new` (`RequestParams.SessionNew`) discards the stored one; a corrupt file is an error (file untouched) suggesting `--session-new`. A recording `http.CookieJar` wrapper journals every `SetCookies` (including redirect hops); `Save` merges that journal into the file (Max-Age/Expires, deletions, expired pruning, host-only flag). The directory is injectable (`Config.SessionDir`, `RequestExecutor.SessionDir`).
- **`session clear` accepts `-f`, `-y` or `--force`.** Its flags (and `session show -v/--verbose`) must precede the name: `ilo-pana session clear --force <name>`, because each uses its own `flag.FlagSet` and `flag` stops at the first non-flag (`commands/session.go`: `fs.Parse(args)` then `fs.Arg(0)`).
- `Config.Variables` is set (CLI and `service.RequestExecutor`) but never read. `deadcode ./...` (in the Nix shell) lists unreachable functions.
- **CLI body reading is unbounded** (`Client.MaxBodyBytes` is 0 for `Do`); `ExecuteForGUI` enforces the 10 MB limit.
- `config.Methods` is the single method list (`-X` help and `request.ValidMethods`); it includes TRACE and CONNECT.
- **Release/CI**: `release.yml` pins Go `1.21` (go.mod is 1.24.0). GoReleaser builds the CLI only (`CGO_ENABLED=0`, linux/darwin/windows × amd64/arm64). Its ldflags `-X main.version/commit/date` target variables that don't exist, and the archive lists `LICENSE*` but no LICENSE file exists.
- **macOS menu**: Wails v2.12 leaves the menu bar empty when `options.App.Menu` is nil (no Edit menu, so no Cmd+C/V in WebKit text fields, and no Cmd+Q). `menu.go` sets App/File/Edit/Window on darwin only; File items carry no accelerators and there is no Close Window, because Cmd+T/W/S belong to the page.
- **Stale docs**: `CLAUDE.md` is outdated (see above); `docs/` are partly stale. Trust the code.
