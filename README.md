# ilo-pana

ilo-pana ("good tool" in Toki Pana) is an HTTP API testing tool with two front ends over one shared core:

- a **command-line client** in the spirit of curl and HTTPie: pipe-friendly output, curl-compatible exit codes, response assertions for CI, sessions with cookies and request chaining;
- a **desktop GUI** (Wails + Svelte) with collections, environments and importers.

Both send requests through the same Go code, so variables, sessions, redirects, masking of secrets and assertions behave the same way.

## Install

### CLI from GitHub Releases

Download the archive for your platform from the [releases page](https://github.com/hnkNkm/ilo-pana/releases/latest), unpack it and put the `ilo-pana` binary on your `PATH`.

Archives are named `ilo-pana_<version>_<os>_<arch>`:

| `<os>` | `<arch>` | format |
|---|---|---|
| `linux`, `macOS` | `x86_64`, `arm64` | `.tar.gz` |
| `windows` | `x86_64`, `arm64` | `.zip` |

Each release also has a `checksums.txt`.

```bash
tar xzf ilo-pana_<version>_macOS_arm64.tar.gz
sudo mv ilo-pana /usr/local/bin/
ilo-pana --version
```

### Desktop GUI from GitHub Releases

Prebuilt desktop bundles are published on the same [releases page](https://github.com/hnkNkm/ilo-pana/releases/latest). They are named `ilo-pana-gui_<version>_<os>_<arch>`:

| OS | Asset | What to do |
|---|---|---|
| macOS | `ilo-pana-gui_<version>_macOS_universal.zip` | Unzip and move `ilo-pana.app` to `/Applications`. The bundle is universal (Apple Silicon and Intel). |
| Windows | `ilo-pana-gui_<version>_windows_x86_64.zip` | Extract `ilo-pana.exe` and run it. It needs the WebView2 Runtime, normally already present with Edge on Windows 10 and 11. |
| Linux | `ilo-pana-gui_<version>_linux_x86_64.tar.gz` | Extract `ilo-pana` (it is at the root of the archive) and run it. It needs the GTK 3 and WebKitGTK 4.1 runtime libraries: on Debian/Ubuntu, `libgtk-3-0` (or `libgtk-3-0t64`) and `libwebkit2gtk-4.1-0`. |

The GUI bundles are currently built for macOS universal, Windows x86_64 and Linux x86_64 only; on other platforms, build from source.

The macOS app is ad-hoc signed and not notarized, so Gatekeeper warns on first launch. Right-click the app and choose **Open**, or clear the quarantine flag:

```bash
xattr -dr com.apple.quarantine /Applications/ilo-pana.app
```

`checksums.txt` covers the CLI archives only; the GUI assets are published separately under the `ilo-pana-gui_` prefix.

### Build from source

`go install` is not available: the Go module is called `ilo-pana`, not a repository URL. Clone and build instead. This is for development or for a platform without a prebuilt bundle.

Requirements: Go 1.26 or later (see `go.mod`). The desktop GUI additionally needs Node 22, pnpm and the [Wails](https://wails.io) CLI. `nix develop` provides all of them (see `flake.nix`).

```bash
git clone https://github.com/hnkNkm/ilo-pana.git
cd ilo-pana

# CLI
go build -o bin/ilo-pana ./cmd/ilo-pana

# Desktop GUI
cd frontend && pnpm install && cd ..
wails build
```

## Quick start

```bash
# GET (the response body goes to stdout, the exchange to stderr)
ilo-pana https://api.example.com/users

# POST JSON: -d implies POST and picks Content-Type for you
ilo-pana -d '{"name":"Ada"}' https://api.example.com/users

# Same thing with the JSON shortcut
ilo-pana --json '{"name":"Ada"}' https://api.example.com/users

# Use it in a pipe
ilo-pana -s https://api.example.com/users | jq '.[0].name'

# CI health check: fail on HTTP errors, check status, a field and the latency
ilo-pana -s --fail \
  --assert status_equals:200 \
  --assert json_path_equals:status=ok \
  --assert response_time_below:500 \
  https://api.example.com/health

# Log in, capture the token into a session, use it in the next request
ilo-pana --session ci --capture TOKEN=json:access_token \
  -d '{"user":"ada","password":"secret"}' https://api.example.com/login
ilo-pana --session ci -H 'Authorization: Bearer {{TOKEN}}' https://api.example.com/me
```

Flags may appear before and after the URL (`ilo-pana https://x.test -X PUT -d '{}'` works), `--` ends the flags, and anything left over after the URL is a usage error. The flags are Go-style: `-s` and `--silent` are the same.

## CLI reference

Run `ilo-pana --help` for the authoritative list.

### Request

| Flag | Description |
|---|---|
| `-X METHOD` | HTTP method: GET, POST, PUT, PATCH, DELETE, HEAD, OPTIONS, TRACE, CONNECT. Default GET, or POST when a body is given. |
| `-H 'Name: value'` | Add a header; repeatable. A `Host` header sets the request's Host. Names are case-insensitive: when one repeats, the last wins (with a warning). |
| `-timeout DURATION` | Whole-request timeout, e.g. `10s` (default `30s`, `0` = none). |

### Body

At most one of these families per request, otherwise it is a usage error. Any of them implies POST unless `-X` says otherwise.

| Flag | Description |
|---|---|
| `-d DATA` | Request body; repeatable (parts are joined with `&`). `@file` reads a file with CR/LF removed, like curl; `@-` reads stdin. Sets `Content-Type` to `application/json` if the body is valid JSON, otherwise `application/x-www-form-urlencoded`, unless you pass `-H`. |
| `--data-binary DATA` | Like `-d`, but `@file` and `@-` are sent verbatim. |
| `--data-raw DATA` | Like `-d`, but without any `@` handling. |
| `--json DATA` | Send `DATA` (or `@file`, `@-`) as the body with `Content-Type` and `Accept` set to `application/json`. Once only. |
| `-F key=value` | Multipart form field; repeatable. Files: `-F 'avatar=@me.png;type=image/png;filename=face.png'`. |
| `--data-urlencode name=content` | URL-encoded form field (`name@file` reads the value from a file); repeatable. |

Variables are expanded in text bodies and form values, never in binary data or file content.

### Authentication

| Flag | Description |
|---|---|
| `-u user:password` | HTTP Basic (`-u user` sends an empty password). |
| `--oauth2-bearer TOKEN` | Send `Authorization: Bearer TOKEN`. |

An explicit `-H 'Authorization: ...'` wins over both.

### Variables and environment files

`{{NAME}}` in the URL, headers and body is replaced by a variable. An undefined variable stays literal and produces one warning per name. Precedence, highest first:

1. `-var NAME=value` (repeatable)
2. variables stored in the session (`--session`, see below)
3. the env file: `--env-file FILE`, or `./.env` if it exists (`KEY=value` lines, `#` comments, quotes and `export` allowed)
4. the process environment

| Flag | Description |
|---|---|
| `-var NAME=value` | Set a variable; repeatable. |
| `--env-file FILE` | Load variables from `FILE`. It must exist; the implicit `./.env` is optional. |

### Sessions and capture

A session is a named file that keeps cookies, saved headers and captured variables between runs.

| Flag | Description |
|---|---|
| `--session NAME` | Use (and update) the session `NAME`. It is created on first use. A corrupt session file is an error, not silently replaced. |
| `--session-new` | Reset the session before use: discard its cookies, headers and variables. |
| `--session-save-headers` | Also store the `-H` headers of this request in the session and send them with later requests. |
| `--session-dir DIR` | Directory for session files (default `~/.ilo-pana/sessions`). |
| `--capture NAME=SOURCE:EXPR` | Take a value from the response; repeatable. |

Cookies are recorded for every response, including redirect hops, honour `Max-Age`/`Expires`, and host-only cookies stay host-only.

`--capture` sources:

| Spec | Captures |
|---|---|
| `NAME=json:PATH` | A value from the JSON body (see JSON paths below). Numbers keep their exact text, strings are unquoted, objects and arrays are compact JSON. |
| `NAME=header:Header-Name` | The first value of a response header (case-insensitive). |
| `NAME=status` | The status code. |
| `NAME=regex:PATTERN` | Group 1 of a Go (RE2) regular expression on the body, or the whole match if it has no group. |

Captures run for every HTTP status. With `--session` the values are stored in the session and usable as `{{NAME}}` by later requests that use the same session; without it they are only printed. Each captured value is printed on stderr, masked if the name looks secret (`token`, `secret`, `password`, `key`, `credential`) unless `-v`. A capture that finds nothing makes the command exit with 1 after printing the response, so a script stops at a broken chain.

Manage sessions with the `session` subcommand (it always uses the default directory):

```bash
ilo-pana session list
ilo-pana session show [-v] <name>     # -v unmasks secret values
ilo-pana session clear [-f] <name>    # -f, -y or --force skips the confirmation
```

Options must come before the session name. Sessions live in `~/.ilo-pana/sessions/<name>.json` (directories are `0700`, files `0600`).

### Transport, TLS and redirects

| Flag | Description |
|---|---|
| `-k`, `--insecure` | Skip TLS certificate verification. |
| `--cacert FILE` | PEM file of CA certificates to trust instead of the system's. |
| `--cert FILE`, `--key FILE` | Client certificate and key for mutual TLS (`--key` defaults to the `--cert` file). |
| `--proxy URL` | Proxy (`http`, `https` or `socks5`). Without it the `HTTP_PROXY`/`HTTPS_PROXY` environment applies. |
| `--max-redirs N` | Follow at most `N` redirects (default 10). `0` follows none. |
| `--no-follow` | Do not follow redirects (same as `--max-redirs 0`). |
| `--connect-timeout DURATION` | Limit for establishing the connection, e.g. `5s`; a bare number means seconds. |
| `--http1.1` | Never use HTTP/2. |

When a redirect changes host or port, secret headers (`Authorization`, `Cookie`, `X-Api-Key`, anything named like `*token*`, `*secret*`, `*key*`, `*auth*`, `*session*`) are not forwarded.

### Output

Output is split so that pipes just work:

- **stdout** carries only the response body, byte for byte. JSON is pretty-printed only when stdout is a terminal.
- **stderr** carries everything else: the request as it was written on the wire, followed redirects, the response status line and headers (sorted, one line per value), warnings, timing and assertion results.

| Flag | Description |
|---|---|
| `-s`, `--silent` | Silence the diagnostics on stderr (errors and assertion results are still shown). |
| `-i`, `--include` | Write the status line and response headers to stdout, before the body (instead of to stderr). |
| `-o FILE`, `--output FILE` | Write the body to `FILE` (overwritten) instead of stdout. |
| `--raw` | Never pretty-print, even on a terminal. |
| `--timing` | Show a timing breakdown (DNS, connect, TLS, first byte, download, total). |
| `-v` | Verbose: show secret header values unmasked, and the timing breakdown. |

Secret header values (`Authorization`, `Cookie`, `Set-Cookie`, `X-Api-Key`, `*-token`, ...) are masked, as the first 6 characters plus `***MASKED***`, in everything ilo-pana prints, unless you pass `-v`. Assertions always see the real values.

### Assertions

`--assert KIND:TARGET[=EXPECTED]` checks the response; repeat it for several checks. Each result is printed on stderr as `[PASS]` or `[FAIL]` (also with `-s`).

Everything after the first `:` belongs to the check. Kinds that compare a value (`json_path_equals`, `header_equals`, ...) split it at the first `=`: `TARGET` before, `EXPECTED` after; write `\=` for a literal `=` in `TARGET`. All other kinds take the whole text as `TARGET`.

| Kind | Syntax | Passes when |
|---|---|---|
| `status_equals` | `status_equals:200` | the status code matches |
| `status_range` | `status_range:2xx` or `200-299` | the status is in range |
| `body_contains` | `body_contains:text` | the body contains the text |
| `body_not_contains` | `body_not_contains:text` | it does not |
| `body_matches` | `body_matches:^ok` | the Go regular expression matches the body |
| `json_path_exists` | `json_path_exists:data.id` | the path exists |
| `json_path_not_exists` | `json_path_not_exists:error` | it does not |
| `json_path_equals` | `json_path_equals:data.id=42` | the value equals (numbers compare exactly) |
| `json_path_contains` | `json_path_contains:name=ada` | the value contains the text |
| `json_path_length` | `json_path_length:items=>2` | length of an array, string or object: `N`, `>N`, `<N`, `>=N`, `<=N` |
| `json_path_type` | `json_path_type:id=number` | `string`, `number`, `boolean`, `null`, `array` or `object` |
| `header_exists` | `header_exists:Content-Type` | the header is present (case-insensitive) |
| `header_equals` | `header_equals:Content-Type=application/json` | exact value |
| `header_contains` | `header_contains:Content-Type=json` | the value contains the text |
| `response_time_below` | `response_time_below:500` | the request took fewer milliseconds |

`ilo-pana --assert-list` prints this list.

JSON paths: `a.b`, `a[0]`, `a[-1]` (from the end), `a[*]` (every element or member), `["quoted.key"]`, `$` for the root. With `[*]`, `exists` and `contains` pass when any match qualifies; `equals`, `length` and `type` need every match to qualify.

### Exit codes

| Code | Meaning |
|---|---|
| 0 | success |
| 1 | other error (invalid URL, unreadable file, failed capture, ...) |
| 2 | invalid command-line usage |
| 3 | connection, DNS or TLS failure |
| 4 | timeout |
| 5 | an `--assert` check failed (takes precedence over 22) |
| 22 | HTTP status >= 400 with `--fail` (like curl) |

A plain HTTP 4xx/5xx response is not an error unless you pass `--fail`.

### Other

| Flag | Description |
|---|---|
| `--fail` | Exit with 22 when the response status is 400 or above. |
| `--assert-list` | List the assertion kinds and exit. |
| `--version` | Print version, commit and build date. |
| `-h`, `--help` | Print the usage (also `ilo-pana help`). |

## Desktop GUI

The GUI ships as prebuilt bundles in the GitHub releases (see [Install](#install)); it can still be built from source with `wails build`. It covers the day-to-day workflow on top of the same core.

**Requests**
- **Tabs**: open several requests side by side. Each tab keeps its own editor, response and request in flight, so you can send in one tab and keep working in another. Open tabs, including unsent edits, come back after a restart.
- Editor with method, URL (query parameters stay in sync with the Params tab), headers, **body types** (JSON, text, XML, HTML, form URL-encoded, multipart, none; `Content-Type` follows the type without overwriting one you wrote), authentication (basic, bearer), per-request timeout and **transport options** (verify TLS, follow redirects and their limit). JSON bodies get Beautify and live validity with line and column.
- **Variables**: `{{NAME}}` is highlighted in the URL, header values and raw bodies (defined or undefined, with a tooltip), typing `{{` completes names from the selected environment and the request's variables, and a Resolved URL line shows the result with secret-looking values masked. Header and variable rows can be switched off without deleting them, and duplicate header names are flagged.
- **Captures (chaining)**: take a value from the response (JSON path, header, status code, body regex) into a variable, for example a login token. It is saved into the selected environment, or into the request's variables when none is selected, and the Captures tab says which before you send.
- **Assertions** on the response, using the same rule kinds as `--assert`; sessions with cookies; cancelling a request in flight.

**Responses**
- Body as Raw, Pretty (re-indented from the original text, so large integers and number formats are never altered) or a JSON tree; search in the body (Cmd/Ctrl+F with the response pane focused); bodies of 10 MB stay responsive.
- Headers as a table (sensitive values masked, with a reveal toggle and per-row copy), **Cookies** parsed from `Set-Cookie`, **Timing** (DNS, connect, TLS, wait, download), the **Request** as it was sent (with the redirect chain), and **Captures** results.
- Images are previewed, other binary bodies show a hex view; any body can be saved to a file.

**Library**
- **Collections** of saved requests, with export and import as JSON files; the Save dialog picks an existing collection or creates one and says when it would overwrite a request.
- **Environments** (named variable sets such as dev/staging/prod) selectable per request.
- **History** of the last 50 requests, grouped by day with a filter (method, URL, status such as `404` or `2xx`) and per-entry removal.
- Import from **OpenAPI** 3.x/Swagger 2 specs, **cURL** commands and collection files (also by drag and drop), and copy a request as a cURL command.

**Desktop**
- Native open/save dialogs and clipboard access; on macOS a standard menu bar (App, File, Edit, Window).
- Light, dark or system theme; keyboard-operable throughout, with a resizable request/response split.
- Keyboard shortcuts (press `?` in the app to list them; Ctrl instead of Cmd on Windows and Linux):

| Key | Action |
|---|---|
| Cmd+Enter | Send the request (Enter in the URL field too) |
| Esc | Cancel the request in flight |
| Cmd+S | Save the request to a collection |
| Cmd+L | Focus the URL field |
| Cmd+T / Cmd+W | New tab / close the tab |
| Cmd+1 to Cmd+9 | Go to a tab (9 is the last one) |
| Ctrl+Tab / Ctrl+Shift+Tab | Next / previous tab |
| Cmd+F | Search the response body (response pane focused) |
| Cmd+/ or ? | Show the shortcuts |

The GUI never reads the process environment for `{{NAME}}` (so an imported collection cannot pull in your secrets); it uses the selected environment and the request's own variables. Collections and environments are stored as JSON under `~/.ilo-pana/collections/` and `~/.ilo-pana/environments/`; history, open tabs and preferences stay in the app's local storage. Secrets (auth passwords and tokens, file contents) are never saved with history, tabs or collections.

## Development

```bash
go test ./...                 # Go tests (the root package embeds frontend/dist: build the frontend first,
                              # or run: go test ./internal/... ./cmd/...)
go test -race ./...
golangci-lint run ./...

cd frontend
pnpm install
pnpm check                    # svelte-check
pnpm test                     # vitest
pnpm build                    # writes frontend/dist, required before building the GUI

wails dev                     # live GUI development (repository root)
```

[AGENTS.md](AGENTS.md) describes the architecture, conventions and gotchas in detail.
