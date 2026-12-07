# Heckl - Architecture

Local PR review with your opencode agents. One Go binary, embedded SolidJS UI,
SQLite.

## Stack

Go + sqlc + goose. SolidJS/Vite, TanStack Query and Router. `@pierre/diffs`
via the vanilla `FileDiff` API (see `docs/diffs-references/`). marked +
DOMPurify for PR bodies. Binds `127.0.0.1:7331` by default.

## Layout

```
cmd/heckl/          setup, doctor, serve, migrate. main.go embeds web/dist
internal/bundle/    agents/*.md + plugins/heckl.ts, embedded
internal/config/    TOML, defaults, commented template
internal/ghauth/    device flow, token resolution
internal/preflight/ Check list shared by doctor and serve
internal/github/    read-only API client
internal/checkout/  clone + worktree per (PR, sha)
internal/opencode/  client for `opencode serve`
internal/reviewer/  checkout -> session -> prompt -> parse -> store
internal/orchestrator/ lifecycle + SSE fan-out
internal/store/     sqlc queries, schema/ migrations
internal/server/    HTTP handlers
web/src/            components, queries, routes, style.css
```

`internal/bundle` is the source of truth for the embedded agents and plugin.
Local development can link `.opencode/plugins` to `../internal/bundle/plugins`.

## API

```
GET    /api/orgs | /api/repos | /api/repos/{owner}
POST   /api/repos                              {owner, name}
DELETE /api/repos/{owner}/{name}
GET    /api/prs/{owner}/{repo}[/{number}]      live, never cached
GET    /api/diff/{owner}/{repo}/{number}       proxy, raw unified patch
GET    /api/blob/{owner}/{repo}/{number}       ?path&prev&baseSha&baseRef&headSha&headRef
POST   /api/prefetch/{owner}/{repo}            {base,head}: {sha, ref, paths}
GET    /api/asset                              authenticated image proxy
POST   /api/review/{owner}/{repo}/{number}     returns immediately
GET    /api/review/{owner}/{repo}/{number}/stream   SSE, one PR
GET    /api/reviews/stream                     SSE, all PRs
GET    /api/reviews/history                    ?limit&offset[&owner&repo]
```

Routes: `/?page=N` history, `/$owner/$repo` list, `/$owner/$repo/$pr` detail.

Adding a repo validates `owner/name` syntax and checks GitHub access before
writing to SQLite. Missing or inaccessible repos and failed lookups are rejected.
Successful lookups use GitHub's canonical owner and name, including redirects
for renamed repos. Both add-repo interfaces display the server's error.

## Startup and config

TOML at `~/.config/heckl/config.toml`, `HECKL_CONFIG` overrides, generated from
a commented template so the file documents itself. Config and token under
`~/.config`; db and worktrees under `~/.local/share`. Setup only asks what it
cannot work out, and re-running preserves hand-edits.

`serve` runs the same `preflight` checks as `doctor` and refuses to start on a
failure. It never creates the db or applies migrations; the failure names the
command instead.

**Binds loopback by default.** There is no auth in front of the UI and it can
post comments as you. `0.0.0.0:7331` to expose it, or put a proxy in front.
`serve` logs the bound address only after `net.Listen` returns.

## Agents

`internal/bundle` embeds `agents/*.md` and `plugins/heckl.ts`. `setup` installs
missing files and updates changed files in `project_dir/.opencode/`. Before
replacing a file, it saves its previous contents under
`.opencode/heckl-backups/{sha256}/{relative-path}`. Identical files are left alone.
Startup checks installed contents against the embedded bundle and refuses stale
or modified files with instructions to run setup and restart OpenCode. This
prevents old system prompts from contradicting the current review tool protocol.
Keep custom review instructions in the agent settings rather than editing the
managed bundle. Setup prints backup paths and a restart reminder when it writes
files; already loaded OpenCode agents and plugins require a server restart.

`project_dir` defaults to `~/.local/share/heckl`. Every session explicitly uses
this location, including when connecting to an already running server. V2
discovers the plugin under `.opencode/plugins` and reloads watched changes.
The plugin uses a type-only import from `@opencode/plugin`, with no runtime npm
dependencies. Its tool input is JSON Schema.

## OpenCode V2

Heckl targets the V2 HTTP API. `GET /api/info` verifies the server version.
Session, agent, provider, and model responses use their V2 envelopes.

V2 servers require Basic authentication with username `opencode`. Password
precedence is `OPENCODE_PASSWORD`, then `OPENCODE_SERVER_PASSWORD`, then
`opencode.password_file`. The default file is
`~/.local/share/heckl/opencode-password`. When spawning a server without an
existing password, Heckl generates one and writes it with mode 0600. It passes
the password to `opencode serve` through the environment, never command arguments.
An existing server must use the same password. Authentication or version errors
fail startup rather than spawning another process on the same port.

Session links go through `GET /api/opencode/session/{id}`. Heckl issues and
redeems a single-use OpenCode pairing code server-side, forwards the resulting
HttpOnly session cookie, then redirects to
`/server/<base64url(browser-facing-server-origin)>/session/<id>`. No password or
pairing code appears in the browser URL. The frontend supplies the browser-facing
origin, preserving remote HTTPS links. Both services must use the same browser
hostname, since cookies are shared across ports, not across hosts. The origin is
restricted to the request hostname on port 4420. Access to Heckl grants access to
its OpenCode server, consistent with the unauthenticated local UI.

To upgrade an existing installation, rebuild Heckl and run `heckl setup` to
install `plugins/heckl.ts`. Existing agent files remain untouched; V2 accepts
their V1 frontmatter. New bundled agents use native V2 permissions. Old
`.opencode/tools/report.ts` files are no longer used. Stop any old server on the
configured port before starting Heckl, or configure the password for an existing
V2 server. No Heckl database migration is needed.

## GitHub auth

`GITHUB_TOKEN`, then `token_file` (0600), then `gh auth token` if `use_gh_cli`.
First hit wins; the server logs the source.

Device flow is the front door. The OAuth client ID is baked in
(`ghauth.DefaultClientID`) because device flow has no secret and an ID is
public by construction; `github.oauth_client_id` overrides it for GHE. Scopes
are `repo read:org` - broad, but `repo` is the only classic scope that reads
private diffs, and device flow cannot issue fine-grained tokens.

Tokens do not expire, because expiry requires refresh handling that does not
exist yet. See `todo.txt`.

## Review pipeline

`POST /api/review/...` does no work. `orchestrator.Start` creates the review in
`running`, broadcasts, and returns. Everything else runs on the orchestrator
goroutine and reaches the client only on the stream.

```
fetch -> checkout -> session -> prompt -> parse -> store
```

Each stage broadcasts on entry and exit. `finish(err)` closes any stage still
`running`, so a failure cannot leave one spinning in the UI.

**Structured output comes from a tool call.** `plugins/heckl.ts` registers
`report`, called once as the agent's final action. Session permissions deny all
actions except `report`, `review_diff`, and `review_file`, independently of
existing agent files or global tools. The read tools accept only exact paths
from the PR's changed-file list. Shell, search, and edits remain denied.
The tool is exposed directly with Code Mode disabled, so its input is persisted
on the report call rather than hidden inside an `execute` invocation.
`reviewer.go` reads `state.input` from a completed report call. A completed
`report` call defines success, not the absence of an error.

The initial prompt contains changed-file paths and added/deleted line counts,
not the patch. Full per-file patches live in session metadata (`hecklFiles`),
outside model context, and `review_diff` returns them on demand. `review_file`
reads a changed file at the captured head SHA via a fixed `git show` invocation,
not arbitrary shell commands or mutable worktree contents. Both tools return
at most 12,000 characters per call with explicit continuation offsets and a
starting line number. Lockfiles are marked skipped by default but remain
accessible. Agents must inspect non-skipped changes, avoid unrelated exploration,
and disclose any incomplete coverage. Bundled agents have a 24-step budget,
including the final report. This bounds turns, not total provider spend.

The agent and optional model override are selected when creating the session.
Custom reviewer instructions are stored in session metadata as `hecklSystem`;
the plugin appends them to each agent-loop request's system instructions.
`POST /api/session/{id}/prompt` admits the text, then Heckl waits through
`POST /api/experimental/session/{id}/wait` and reads all pages of V2 messages.
V2 assistant `content` is adapted to the reviewer's existing parts representation.
Stopping calls `POST /api/session/{id}/interrupt?resume=false`. The session's
`interrupted` outcome also detects cancellation from OpenCode's own UI.

## Streams

`Hub` fans out to per-PR and `global` subscribers. **`Publish` must reach
`global` unconditionally**; an early return starves them silently.
`Subscription.pending` is keyed by PR and `Take()` returns a slice, because
coalescing into one slot drops events for an all-PR subscriber. `SubscribeAll`
registers before snapshotting: the reverse can lose an event, this order can
only duplicate one, and the client keys by PR.

History and liveness come from different places by necessity, since an
in-flight review has no db row. A PR appearing twice is legitimate. Paging
avoids `COUNT(*)` by asking for `limit+1`.

## Checkout

One clone per repo at `data/repos/{owner}/{repo}`, `--filter=blob:none
--no-checkout`; it is an object store and nothing is checked out into it.
Worktrees at `data/worktrees/{owner}/{repo}/{pr}-{sha:12}`.

Keying by sha replaced a shared checkout that force-checked-out under open nvim
buffers and discarded edits. **`git worktree prune` runs before every `add`**,
or a manually removed directory leaves a record that fails every later `add`. A
tree whose `rev-parse HEAD` does not match is torn down, not reused. Worktree
links are absolute and stored twice, so a moved data dir silently re-clones.

### Reaping

A worktree has two consumers: the review lifecycle and a tmux session with nvim
open in it. Review agents use the worktree's Git repository to read changed-file
blobs at the reviewed commit. Diff rendering and blob expansion read the **clone**, and review results are
rows in sqlite, so neither keeps a worktree alive. Once the review finishes and
no session points at it, the directory is dead weight.

Two triggers, both in `internal/server/reap.go`, both on their own goroutine
with `context.Background()` so a slow sweep never holds up a response:

- **PR closed**, swept on a repo's PR list request. A worktree whose PR is absent
  from the open set is reaped. `ListRepoPRs` fetches one page, so a result of
  exactly `github.PRPageSize` means the set may be truncated and the sweep is
  skipped rather than risk deleting a live PR's worktree.
- **tmux sessions killed**, swept after `POST /api/tmux/cleanup`.

A PR is pinned by an active review or a live tmux session. `reviewing` is
re-checked immediately before each delete, since a review can start after the
sweep began and yanking the directory from under a running agent is the one
failure this must not cause. `reapSessions` also asks tmux directly via the
deterministic session name, because the row is already deleted by then and a
failed `kill` would otherwise leave a live session unpinned.

The on-visit reaper works from the open PR set alone, so it cannot tell a
superseded sha from a current one. The scheduled sweep can, because the PR list
carries head shas.

### opencode sessions

The reviewer creates one opencode session per agent. They live in opencode's own
sqlite db, not on heckl's disk, so this is list hygiene rather than space.

**A session is dead when heckl can no longer navigate to it.** The only links are
on the PR detail route, fed by `pr_review_sessions.opencode_session_id` and
`review_agents.opencode_session_id`. `UpsertReviewAgent` overwrites the agent's
id on a rerun, so the previous session becomes unreachable at that moment.

Reachability alone is not enough to act on: heckl knows what it *references*, not
what it *created*, and the difference is exactly the set worth deleting.
`opencode_sessions` is that missing half, written at creation.
`UnreachableOpencodeSessions` is then a plain mark-and-sweep, ledger minus
referenced. Heckl never pattern-matches session titles, so it cannot touch a
session it did not create.

Swept on the 7h job and after every review completes, which is what collects a
rerun's casualty promptly. Both call the same function; it is idempotent.

### Scheduled jobs

`internal/server/jobs.go`. A worker ticks every 15 minutes (first run 30s after
start) and runs any job whose interval has elapsed. `sweep_worktrees` walks every
tracked repo every 12 hours, reaping worktrees whose PR has closed **or** whose
sha is no longer the head.

**`job_runs` stores `last_run_at`, not `next_run_at`.** Dueness is derived from an
interval in code. Storing the next run would mean a write after each run that,
if lost to a crash, stalls the job permanently with nothing to surface it.
Deriving it cannot stall: a crash mid-sweep just leaves the job due again, and
the sweep is idempotent. It also needs no seed row, since an absent row reads as
"never run", and an interval change applies immediately rather than waiting for
every stored schedule to drain.

No cron or systemd timer: both would need the server up anyway, and a machine
that was asleep through the window would simply miss it.

The clone's promisor packs are never reaped.

### Blob prefetch

The clone is blobless, so blobs are not local and `git show <sha>:<path>` on a
missing one lazily fetches it from the promisor remote as **one object per
network roundtrip**. Measured on `ghostty-org/ghostty`: 1288 ms cold, 2 ms warm.
The blob endpoint reads both sides, so an unwarmed expand paid two of those plus
a `GetPR` call, which is where the multi-second first click per file came from.

`git archive --format=tar <sha> -- <paths>` goes through git's bulk promisor
path and pulls every missing blob in a single request. It is flat in file count:
6 files 2642 ms, 40 files 1949 ms, against 7852 ms for the same 6 one at a time.
`cat-file --batch` does **not** batch (7693 ms for 6) and is not an alternative.
The tar goes to `/dev/null`; the point is the objects it leaves behind.

Consequences that shaped the design:

- **Warm is 5 ms**, so `Prefetch` is called unconditionally and needs no cache
  state, TTL or invalidation. The in-flight map only stops concurrent duplicates.
- **`git archive` is fail-fast on a pathspec that matches nothing**, so a file
  added or deleted by the PR would abort the whole prefetch for the side it is
  absent from. `existingPaths` filters via `ls-tree`, which reads only trees and
  costs 3 ms. Do not use `ls-tree -l`: reporting size needs the blob, so it
  lazy-fetches every one (17.9 s on 1351 entries).
- **Fetched objects are permanent and reachability does not matter.** Verified:
  `gc --prune=now` took 36 promisor packs to 1 and kept a blob reachable from no
  ref at all. Git retains promisor-pack contents regardless of refs. So PR head
  commits can stay `FETCH_HEAD`-only, revisiting a PR is warm forever, and `gc`
  is safe to run against the pack growth.
- **The per-repo lock covers the clone only.** `FileAt` and `Prefetch` run their
  git commands unlocked, or an expand would queue behind an in-progress prefetch
  or review checkout and end up slower than before. Git's object store is safe
  for concurrent reads and pack writes.
- Content addressing means a PR that gains commits is cold only for content that
  genuinely changed; the base side and untouched files stay warm.

Prefetch is client-driven: the frontend has already parsed the patch into files
and holds the shas, so the server does no diff parsing and makes no GitHub call.
Capped at `maxPrefetchPaths` (50) per side, beyond which expand falls back to
per-click fetching. A viewport-aware scheme that warms files as they approach the
screen is the intended follow-up.

Three layers cover the rest:

- `/api/blob` is a real query (`blobOptions`, `staleTime: Infinity`, keyed on the
  head sha so a force-push invalidates naturally) and `loadDiffFiles` goes
  through `fetchQuery`. Re-expanding a file after leaving and reopening a PR
  is a cache hit rather than a refetch. Theme changes reuse the file instances.
- Hovering an expand button `prefetchQuery`s that file. This is what covers files
  past the 50 cap, moving their cost from the click to the hover. Delegated from
  a single `mouseover` on the host: the buttons live in per-file shadow roots,
  but the event is composed, so `composedPath` finds both the button and the
  shadow host, and the host's slotted `.diff-collapse-slot[data-file]` names the
  file. Repeat mouseovers are free, tanstack dedupes in-flight and fresh keys.
- A spinner on the button after `SPINNER_DELAY_MS`, since a warm expand is 2ms
  and would only flicker. `pointer-events: none` while in flight, styled from
  `unsafeCSS` through `:host([data-expanding])`, which is the only way to reach
  inside the shadow root. `FileDiff.loadFilesIfNecessary` already drops a second
  load for a file with one pending, so this is feedback, not request control.

## tmux

The top-bar repo-config modal shows each tracked repo's complete setup Bash,
Squire notes, last request, and outcome. `GET /api/repo-config` reads SQLite,
not TOML or external script files. Requests to Squire are the editing interface;
there is no manual script editor. Saved snippets take effect without a restart.
Squire activity is returned from the in-memory job with repo config polling:
snapshot fetching, session startup, file inspection, validation, and saving.
The modal keeps an activity banner visible while scrolling, then shows a
persistent completion or failure banner. Saved setup and notes have explicit
labels; commands changed by a request submitted in that modal are highlighted.
Activity and saved-state indicators require no additional database columns.
The same modal can delete a repo after an explicit confirmation. This removes
the tracked repo and saved setup, cancels its active Squire request, and keeps
checkout files and review history. The remaining repo list updates immediately.

A click in the diff records one pick per file. Sessions are named
`owner/repo/number`, sanitised, since tmux forbids `.` and `:`; targets use
`=name` because matching is otherwise prefix-based. Commands are argv, never a
shell string. `tmux_sessions.worktree` is absolute.

Optional trusted Bash bodies in `repos.setup_bash` prepare editor dependencies
before any nvim windows open. Configured repos return a
workflow immediately from the tmux POST (HTTP 202); work continues independently
of the browser in a background goroutine, with a 20-minute overall timeout.
Duplicate requests join the currently running workflow for that PR. Repos
without a setup command retain normal synchronous tmux creation.

The modal's skip-setup option sends `skipSetup: true` and creates tmux directly,
without dependency installation or package builds. It leaves existing worktree
dependencies and preparation markers alone. A raw request is rejected while
setup for the same PR is still running, avoiding concurrent changes to the same
worktree. Completed workflow state is cleared when opening a raw session.

The workflow tracks fetch, checkout, setup, and tmux stages. Setup stdout and
stderr stream through `GET /api/tmux/{owner}/{repo}/{number}/workflow` as SSE
snapshots, with a bounded 32 KB output tail. Each connection receives the current
snapshot and subsequent updates. The tmux modal can be closed while work runs;
the PR's tmux button shows preparation in progress and becomes live when ready.
Returning to the PR reconnects to the latest workflow, including errors and the
result. Workflow state is in memory and lasts until Heckl restarts. Running
workflows pin their worktrees against cleanup, alongside active reviews and
live tmux sessions. The existing session stays untouched until setup succeeds.

Commands run via `bash -c` in the
PR worktree with Heckl's environment, a 15-minute timeout, and no dev server.
Preparation is serialized. A successful command is fingerprinted in the
worktree's Git metadata as `heckl-editor-prepared`, so subsequent opens skip it,
including across Heckl restarts. A new commit gets a new worktree; changing the
command also invalidates preparation. Failures appear in the modal and leave
any existing tmux session untouched. Remove the marker to force preparation
again after manually removing dependencies or generated types.

Each PR/head worktree has its own dependencies and generated outputs. pnpm's
shared package store and Go's module cache reuse downloads across worktrees,
but repo setup does not share compiled package outputs across
PRs. Successful preparation is reused only within the same worktree.

Installation and package builds execute PR-controlled code with Heckl's server
environment. Enable preparation only for trusted repos. Agent-generated Bash is
not sandboxed or runtime verified. Review the visible snippet before opening a
prepared tmux session. Skip setup to open a worktree without executing it.

### Squire

`POST /api/repos/{owner}/{repo}/squire` accepts `{request}` and starts one fresh
OpenCode session. `DELETE` at the same path cancels it. Only one request per repo
can run at once. The bundled `squire` agent has 32 steps; a five-minute context
bounds fetching, prompting, and tool calls. Cancellation and timeout interrupt
the session. The result and latest request survive in SQLite; the session is
deleted after finishing. Failed deletions stay tracked for the session sweep,
which skips live Squire sessions and interrupts abandoned ones before deletion.
After a Heckl restart, persisted running requests become explicit errors and
an immediate Squire-only sweep interrupts and deletes abandoned sessions.

The session stays in Heckl's managed OpenCode project so the bundled plugin and
agent load reliably. The checkout manager captures the repo's default-branch
HEAD and tracked paths under its per-repo lock. Squire reads immutable blobs
from that commit, not a mutable PR worktree or the server's filesystem. This
does not create a worktree or interact with worktree reaping.

The plugin exposes only `squire_files`, `squire_file`, `squire_setup`, and
`squire_save` to these sessions. The tools call `POST /api/squire/{token}` with
a request-scoped random capability stored in session metadata. It cannot select
another repo, expires on completion or cancellation, and is redacted from
request logs. OpenCode must be on the same server and able to reach Heckl's
configured listen address. File lists and contents are paginated. Actual `.env`
files are denied; `.env.example`, `.env.sample`, and `.env.template` are allowed.
No shell, editing, networking, or general filesystem tools are permitted.

`squire_save` validates the complete snippet with `bash -n`, then saves Bash and
notes together. It never executes setup. Notes record inspected files, tool and
environment prerequisites, blockers, and the lack of runtime verification. Empty
Bash explicitly means no preparation. A save ends tool access for that request.
Subsequent requests receive the saved snippet and notes, not conversation history.

The original repo migration owns the new columns. Existing local databases
need `heckl migrate reset` followed by `heckl migrate up`; this deletes local
repos, reviews, and settings, so it is a manual action. Startup detects the
outdated schema. `[tmux.prepare]` is no longer read, and the standalone Sensoteq
setup file is removed. For Sensoteq, tell Squire to use `/usr/bin/mise`, require
Node 26.13.0, pnpm 10.33.4, and Go 1.27.1 without auto-installation, install
locked dependencies, build shared workspace packages excluding the branding
showcase, and download Go modules. Credentials must already be available in the
server environment; never put their values in the saved snippet.

**tmux is the authority on liveness**, not the db: `GET` verifies with
`has-session` and deletes stale rows.

**Removed lines degrade to a file-level pick.** The worktree is at head, so a
deleted line has no honest number. Same reasoning as `resolve.go` falling back
to `fileLevel()`.

Picking semantics come from `@pierre/diffs`: pointerdown must land in the line
number gutter (`requireNumberColumn: true`), and re-clicking fires the callback
with `null`. That `null` is the only un-pick gesture and carries no file id, so
`DiffView` tracks the last selected file. `setSelectedLines(..., { notify:
false })` stops a side-panel click registering as a pick.

The attach command is built per request: `r.Host` is loopback exactly when the
browser is local, and otherwise already resolves here. `REMOTE_HOST` overrides
the SSH target and never applies to a local request.
`server.remote_user` defaults to the build-time username `schultz`; build with
`make build SSH_USER=other` to change that default. A `user@host` remote host
keeps its explicit username. Local attach commands never use SSH.

## Frontend notes

Themes need registering in three places: the CSS block, `web/src/theme.ts`,
`internal/server/theme.go`. `FileDiff` is locked to a single Shiki theme name
rather than a `{dark, light}` pair, so it cannot follow OS
`prefers-color-scheme` against a light app chrome.

Signals holding arrays of objects break `<For>`; use `createStore`. Icons live
in `web/src/components/icons.tsx`. `navigator.clipboard` is undefined on http
to a non-localhost host, so use `clipboard.copyText`.

**Avoid dividers.** Separate with spacing, grouping and colour, not border lines.
The exceptions are structural: the tab strip's bottom edge and the rail's
`border-left`, which mark panel boundaries rather than list items.

File icons come from your local mini.icons via `make icons`, which runs
`scripts/icons` (its own Go module, so `x/image` stays out of the app).
`nvim --headless` dumps the glyph/highlight tables, `sfnt` extracts the outlines,
and `web/src/fileIcons.ts` is generated with a uniform `viewBox` (the union bbox
of every glyph, so relative sizes hold) and deduped path data. No font ships and
nothing depends on a Nerd Font being installed. The generator fails loudly on an
unmapped highlight group or a missing glyph.

`.pr-tabs` has no left padding; the gutter is on `.pr-tab:first-child`.
`display: contents` is what makes `.agent-picker` children grid items. A
`<select>` has an intrinsic min-width from its widest option, so `min-width: 0`
is required for a mobile cap to hold.

## Verification

`make vet` - `go build`, `go vet`, `tsc -b`. Never a bare `tsc --noEmit`: the
root tsconfig is solution-style and passes vacuously.

`cmd/heckl/dist` must exist before `go build`, since `//go:embed` reads at
compile time. The `all:` prefix matters; plain `//go:embed dist` skips dotfiles
and 404s at runtime with no build error.

`make redo` for schema edits, not `make reset` (which is goose reset, not a
state wipe). `goose.CollectMigrations` returns `ErrNoMigrationFiles` when
nothing is pending; zero pending is not an error.

## Decisions

- **No agent shell commands.** git and other deterministic work runs in Go
  (`internal/checkout`), never delegated via `bash`.
- `@pierre/diffs` via vanilla API. Each file uses a non-virtualized `FileDiff`.
  The browser owns the diff container's scrollbar. There are no estimated
  heights, virtual scroll offsets, scroll restoration, or scroll event handlers.
  Only explicit file, concern, and search navigation writes the scroll position.
  Theme and annotation updates reuse the mounted file instances.
- **modernc/sqlite**, pure Go, so cross-compiling is `CGO_ENABLED=0` plus
  `GOOS`/`GOARCH`.
- **DiffsHub** dropped as an iframe embed: localStorage auth cannot be injected
  for private repos. Replicated with a Go proxy and local rendering.

See `todo.txt`.
