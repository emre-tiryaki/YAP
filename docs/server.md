# YAP Server: Feature Design and Implementation Plan

Status: approved design, implementation in progress.
Scope: accounts, team workspaces, invitations, custom roles, restricted visibility, sync, hosting.
Public address: `https://yetanotherplanner.tech`

---

# Part 1 — Feature Design

## 1. Problem

YAP works on a single device for a single user. Users need accounts, multi-device sync of their personal workspace, team workspaces they can invite others into by email, custom roles and restricted visibility inside those workspaces. The server must be hosted so the product can be tested with real users.

## 2. Requirements

### Functional

- Open registration (email + password), login, logout, password reset by email link.
- Anyone can create a team workspace. An invited person follows the link: without an account they set a password (account created), with an account they log in; the invitation is accepted.
- Users switch freely between workspaces. Personal and team workspaces are fully separate; a personal workspace is never shared with anyone.
- **Personal workspace**: offline-first. After login it syncs across the user's devices in the background. Conflicts: row-level last-writer-wins, where "last" is the order the server receives the rows (never the client clock). Every workspace shows its sync status.
- **Team workspace**: read-only while offline. Writes are online only and are accepted after the server checks permissions and business rules.
- **Custom roles**: a role is a named set of permissions per workspace. `owner` is fixed; `admin`, `member`, `viewer` are editable seed roles; new roles can be added.
- **Restricted visibility** on project and plan level; a task inherits the visibility of its plan. Access lists contain roles and teams. `owner` and roles with `access.bypass` see everything. Whoever makes a project or plan restricted must include their own role or one of their teams in the list — nobody can create something they cannot see.
- Changes by other members arrive almost immediately through an SSE signal.
- Soft-deleted rows are purged after 30 days, on the server and locally.
- Users run the local app from a single binary (backend with the frontend embedded).

### Non-functional

- Scale: test phase, tens of users, one server instance on a 1 GiB VPS.
- The server token never reaches the browser; it lives in the OS keychain.

### Out of scope (v1)

- Sync of resources (rows and files). Resources stay device-local in personal workspaces and are hidden in team workspaces. Blob storage is a separate design.
- Vector database / embeddings for better AI context. Separate design (`pgvector` in the same PostgreSQL is the expected direction).
- AI assistant in team workspaces.
- PostgreSQL backups and disaster recovery.
- Login with GitHub, changing email, deleting an account.
- Offline writes in team workspaces.

## 3. Existing system analysis

- Layering `handler → service → repository → database`, wired in `backend/cmd/backend/main.go`. Services declare their own repository interfaces; every repository method takes `database.DBTX`.
- `backend/internal/service` contains no SQLite-specific code; all SQL is in `backend/internal/repository`. The server can therefore reuse the services with PostgreSQL repositories.
- Session is fixed at startup: `SessionService.Bootstrap` returns one `model.Session{UserID, DisplayName, WorkspaceID, WorkspaceName, MembershipID}` that every handler receives in its constructor (`NewProjectHandler(session, svc)`). This is the main thing to change.
- `memberships.role` is a `CHECK` enum in `001_init.sql` and is never read by the service layer; there are no permission checks.
- `teams`, `team_members`, `project_teams` exist in SQLite but have no service or UI. `accounts` and `invitations` exist only in `docs/database.md` (server-only, correct).
- Reusable pieces: `AccountService.Export/Import/Reset` (`account.go`, `account_import.go`) for the first-login merge/replace flow; `internal/secrets` keychain pattern; `RepositoryService.Run` background-loop pattern; `handler/json.go` error mapping.
- Frontend: `apps/web/src/api/client.ts` is the only HTTP boundary; routes in `App.tsx` and TanStack Query keys carry no workspace.
- Nearest analogue for the sync client: `RepositoryService` (background loop, token in keychain, external HTTP client, `offline` state).
- Constraint: `docs/database.md` §8 lists project-level access control as out of scope; it must be updated first (convention rule).

## 4. Architecture and backend changes

```mermaid
flowchart LR
    FE["Frontend"] -->|"/api/w/{ws}/..."| LB["Local backend"]
    LB -->|"personal: read + write"| SQ[("SQLite")]
    LB -->|"team: read (cache)"| SQ
    LB -->|"team write: proxy + Bearer token"| SV["yap-server"]
    LB <-->|"personal push/pull, SSE signal"| SV
    SV --> PG[("PostgreSQL")]
```

Same Go module (`github.com/emre-tiryaki/YAP/backend`), new entry point `backend/cmd/server`.

### Shared (both binaries)

- `model.Session` gains `WorkspaceKind`, `RoleID`, `Permissions`, `TeamIDs`, `Bypass`.
- `model/permission.go`: fixed permission list: `project.manage`, `project.delete`, `plan.manage`, `plan.delete`, `task.create`, `task.edit`, `task.delete`, `comment.create`, `label.manage`, `team.manage`, `member.invite`, `member.manage`, `role.manage`, `workspace.manage`, `access.bypass`.
- Per-request session: handlers take `handler.SessionFunc func(*http.Request) (model.Session, error)` instead of a fixed `model.Session`. Locally it resolves `{ws}` from the URL against the local user's memberships; on the server it resolves the user from the Bearer token and the membership from the URL.
- `service/authz.go`: `require(session, perm)` and visibility helpers. Every write method starts with a `require`. In a personal workspace the user is `owner`, so behaviour does not change.
- New services: `RoleService`, `TeamService`, `AccessService` (project/plan access lists), `MemberService` (change role, remove, leave; last-owner rule).

### Server only (`cmd/server`)

- `internal/pgrepo`: PostgreSQL implementations of the existing service interfaces, only for what the server needs: session/workspace, member, role, team, access, project, task, comment, label, task_activity, settings, search. Not resources, AI or GitHub.
- `service.AuthService` (register, login, device tokens, password reset), `InvitationService`, `SyncService` (push, pull, purge watermark).
- `internal/auth`: argon2id (`golang.org/x/crypto`; new dependency because the standard library has no argon2) and token generation.
- `internal/mail`: `Sender` interface; `LogSender` (development: logs the link and returns it in the API response) and `SMTPSender` (`net/smtp`).
- `internal/realtime`: in-memory SSE subscribers per workspace.
- `internal/webpages`: two server-rendered `html/template` pages: `/invite/{token}` (set password or log in, accept) and `/reset/{token}`.
- Daily purge job.

### Local only (`cmd/backend`)

- `internal/syncclient`:
  - `Client`: HTTP + SSE to the server; token in the keychain under service `yap-server`, keyed by user id.
  - `Pusher` / `Puller`: background loop started from `main.go` like `RepositoryService.Run`.
  - `Proxy`: forwards a team-workspace write with the same path to the server; on success it pulls that workspace before responding, so the user reads their own write.
- Router middleware: personal → local handlers; team `GET` → local handlers (cache); team write → proxy when online, `503 offline_read_only` when offline.
- `AccountService` gains server register/login and the first-login merge/replace flow (export → reset to server ids → import).
- `internal/webui`: embedded frontend build served by the backend (single-binary distribution).

## 5. Database changes

### Both databases (SQLite `015+`, PostgreSQL counterparts)

| Table / change | Columns |
| --- | --- |
| `roles` (new, synced) | `id, workspace_id, name, system_key NULL CHECK IN ('owner','admin','member','viewer'), permissions TEXT` (sorted JSON array, validated by the service), `created_at, updated_at, deleted_at`. Unique `(id, workspace_id)`; partial unique `(workspace_id, name)` for live rows. |
| `memberships` | `role` replaced by `role_id`, FK `(role_id, workspace_id) → roles`. SQLite: table rebuild (a column with a `CHECK` cannot be dropped). Migration seeds the four system roles per workspace and maps existing memberships. |
| `projects`, `plans` | `restricted INTEGER NOT NULL DEFAULT 0` |
| `project_access`, `plan_access` (new, synced) | `workspace_id, project_id / plan_id, role_id NULL, team_id NULL, created_at, updated_at, removed_at`; `CHECK ((role_id IS NULL) <> (team_id IS NULL))`; composite FKs. Re-adding clears `removed_at`. |

### SQLite only

- `sync_outbox(table_name, row_pk, queued_at)`: filled by triggers on insert/update of personal-workspace rows of synchronized tables. Trigger `WHEN`: row belongs to the personal workspace and `sync_apply.active = 0`.
- `sync_apply(active)`: silences the triggers while a pull is applied.
- `sync_state(workspace_id, cursor, access_epoch, last_pull_at, last_error)`.
- `sync_rejected(table_name, row_pk, reason, at)`.

### PostgreSQL only

- `accounts(user_id PK, email UNIQUE, password_hash, created_at)`.
- `device_tokens(id, user_id, token_hash UNIQUE, device_name, created_at, last_used_at, revoked_at)`.
- `invitations` as in `docs/database.md`, with `role_id` instead of `role`.
- `password_resets(token_hash, user_id, expires_at, used_at)`.
- `workspace_sync(workspace_id, last_seq, access_epoch, purged_before_seq)`.
- `server_seq BIGINT` on every synchronized table, index `(workspace_id, server_seq)`.
- Ordering guarantee: a writing transaction runs `UPDATE workspace_sync SET last_seq = last_seq + 1 WHERE workspace_id = $1 RETURNING last_seq` and stamps every row it writes with that value. The row lock is held until commit, so seq order equals commit order and a puller using `seq > cursor` never skips a row.
- Foreign keys are `DEFERRABLE INITIALLY DEFERRED`, so a pushed batch is accepted in any order within one transaction.

### Migration tooling

- SQLite: existing `PRAGMA user_version` mechanism, files in `internal/database/migrations/sqlite`.
- PostgreSQL: `schema_migrations(version)`, files in `internal/database/migrations/postgres`. Both embedded and applied on start.

## 6. API changes

Conventions unchanged: `snake_case`, `{"error": "<code>"}`, `http.ServeMux` patterns.

All workspace-scoped routes move from `/api/...` to `/api/w/{ws}/...` (for example `/api/w/{ws}/projects/{id}`). The server registers the same handlers under the same paths, so the local proxy forwards them unchanged.

### Local only

| Method + path | Purpose |
| --- | --- |
| `GET /api/workspaces` | Workspaces of the user with kind, role, permissions, sync status |
| `POST /api/workspaces` | Create a team workspace (online) |
| `POST /api/server/register`, `/api/server/login`, `/api/server/logout` | Account; token stored in the keychain |
| `POST /api/server/login/resolve` | `{"mode": "merge" \| "replace"}` for a device that already has personal data |
| `GET /api/sync/status` | Per workspace: `synced`, `pending`, `offline`, `error`, `rejected` |
| `GET /api/events` | SSE to the frontend: "workspace X changed" for query invalidation |

### Workspace administration (`/api/w/{ws}/...`; proxied for team workspaces)

- `members`: `GET`; `PATCH {id}` (`role_id`); `DELETE {id}`; `POST leave`.
- `roles`: `GET`, `POST`, `PATCH {id}`, `DELETE {id}` (`owner` rejected; a role in use → 409 `role_in_use`).
- `teams`, `teams/{id}/members`: CRUD.
- `projects/{id}/access`, `projects/{id}/plans/{planId}/access`: `GET`, `PUT {"restricted": bool, "role_ids": [], "team_ids": []}`. Project and plan create also accept this object as `access`. Only an owner may grant, change or remove the `owner` role.
- `invitations`: `GET`, `POST {email, role_id}` (in development mode the response contains `link`), `DELETE {id}`.

### Server only

- Auth: `POST /v1/auth/register`, `/v1/auth/login`, `/v1/auth/logout`, `/v1/auth/password-reset/request` (always 204), `/v1/auth/password-reset/confirm`.
- Workspaces (Bearer): `POST /v1/workspaces` (`{name}`, 1-50 characters) creates a team workspace with the four seeded roles and the caller as owner → 201 `{id, name, kind}`; `GET /v1/workspaces` lists the caller's workspaces with role and permissions.
- Invitations: `GET /v1/invitations/{token}` → `{workspace_name, invited_by_name, email, role_name, account_exists}`; `POST /v1/invitations/{token}/accept` with a Bearer token (its account email must match the invitation) or a body `{password, display_name?}` (creates the account when the email has none, otherwise the password must match) → `{workspace_id}`. An unknown, expired, used or revoked token is 410 `invitation_invalid`. Rate limits per IP: 60 views and 10 accepts per hour.
- Sync (all with a Bearer token; `{ws}` is resolved against the user's memberships, so a foreign workspace is 404):
  - `POST /v1/w/{ws}/sync/push` (personal workspace, its owner only, else 403 `forbidden`; body at most 8 MiB and 1000 rows, else 413 / 400): `{rows: [{table, row}]}` -> `{accepted, rejected: [{table, pk, reason}], cursor}`. `cursor` is the `server_seq` of the push's transaction, 0 when nothing was stored. One transaction; each row has its own savepoint; foreign-key failures are retried after the other rows, so the order of the batch does not matter. Last writer wins by arrival order. A row id that belongs to another workspace is never overwritten. Reasons: `not_allowed` (unknown table, `users`, or a team-only table: `teams`, `team_members`, `project_teams`, `project_access`, `plan_access`), `invalid_row` (unknown column, `server_seq`, missing primary key, a value that is not string, integer or null, `workspaces.kind` other than `personal`, a membership of another user, a value the column cannot hold), `workspace_mismatch`, `conflict` (id owned by another workspace), `foreign_key` (still missing after all passes), `unique`, `check` (check or NOT NULL violation). Any other database error fails the push with 500.
  - `GET /v1/w/{ws}/sync/pull?since=<seq>&limit=<n>` (`since` default 0, `limit` default and maximum 1000) -> `{rows: [{table, row}], users: [{id, display_name, updated_at}], next_cursor, more, access_epoch}`. `row` holds every column except `server_seq` (TEXT as string, INTEGER as number, NULL as null). A page never splits a transaction and may exceed `limit`. `users` lists every user with a membership (live or left) in the workspace, on every page. `410 resync_required` when `0 < since < purged_before_seq`.
  - `GET /v1/events`: SSE. The user's live workspaces are fixed at connect time (a new membership needs a reconnect). `event: changed`, `data: {"ws":"...","seq":N}`; a `: ping` comment every 25 s.
- Pages: `GET /invite/{token}`, `GET /reset/{token}`.
- `GET /healthz`.

### New error codes

`unauthenticated` (401), `invalid_credentials` (401), `forbidden` (403, exists), `email_taken` (409), `role_in_use` (409), `last_owner` (409, the change would leave the workspace without an owner), `access_list_excludes_self` (400, the access list would hide the item from the member who sets it), `invitation_invalid` (410), `resync_required` (410), `server_unavailable` (502), `offline_read_only` (503).

## 7. Frontend changes

- Routes move under `/w/:workspaceId/`. `/` redirects to the last used workspace (localStorage) or the personal one. Query keys become `["w", wsId, "projects", ...]`; `client.ts` functions take `workspaceId`.
- Sidebar: `WorkspaceSwitcher` (list, role, "+ team workspace"), `SyncStatusBadge`, `OfflineBanner` (team + offline: "Offline – read only").
- `SettingsAccount`: register, login, logout, devices. `LoginResolveDialog`: merge / back up and replace.
- Workspace settings: `SettingsMembers` (role select, remove), `SettingsRoles` (permission checkboxes), `SettingsTeams`, `SettingsInvitations` (email + role; "copy link" in development mode).
- `AccessEditor`: "Everyone / Restricted" + role and team multi-select; save is disabled while neither the user's role nor any of their teams is selected. Used in `ProjectDialogs`, `PlanDialogs`, `CreateProjectForm`, `CreatePlanForm`.
- `useWorkspace()` exposes permissions and online state; write controls are hidden or disabled without the permission or while a team workspace is offline (UX only, the backend decides).
- Team workspaces hide Resources, GitHub and the AI assistant.
- States: `Skeleton` while loading; toast on `server_unavailable` with the form kept open; "You don't have permission" on `forbidden`; `EmptyState` for empty lists; red badge with the list of rejected rows on sync rejections.
- Every new string in `en.json` and `tr.json`.

## 8. Data flow

### Team workspace write

```mermaid
sequenceDiagram
    participant FE as Frontend
    participant LB as Local backend
    participant SV as Server
    FE->>LB: PATCH /api/w/{ws}/tasks/{id}
    LB->>SV: same request + Bearer token
    SV->>SV: session, require(task.edit), visibility, service rules, tx, seq++
    SV-->>LB: 200
    SV-->>LB: SSE changed{ws, seq} (also to other devices)
    LB->>SV: GET sync/pull?since=cursor
    SV-->>LB: visible rows
    LB->>LB: sync_apply=1, upsert cache, sync_apply=0
    LB-->>FE: 200 (after the pull)
```

### Personal workspace write

1. Frontend → local service → SQLite; the trigger adds the row to `sync_outbox`; the frontend gets 200 immediately.
2. `Pusher` (short debounce) sends the current state of the outbox rows; the server upserts each row (row-level LWW) and stamps a seq.
3. Other devices get the SSE signal, pull, silence the triggers with `sync_apply`, upsert.

### Access changes

When a role's permissions, an access list, a member's role or teams change, or a task moves to a plan with different access, the server increments `access_epoch`. If the epoch in a pull response differs from the local one, the local backend drops that workspace's cache and pulls from zero, so revoked rows disappear from the device.

## 9. Error handling

- Validation, not found, conflict: existing sentinels. The server runs the same services, so team workspaces return the same codes and the proxy forwards them unchanged.
- Permission: `ErrForbidden` → 403. Invisible items return `ErrNotFound` (404) so their existence does not leak.
- Network failure in the proxy: `server_unavailable`; nothing was written; the user retries.
- Constraint violation on push (for example the same plan name created on two devices): the server applies rows with savepoints and returns the failed ones in `rejected`; the client stores them in `sync_rejected`, keeps the local data and shows them in the badge; after the user fixes the row it is pushed again.
- `resync_required`: push the outbox first, then reload the workspace from zero.
- Rejected or revoked token (401): token removed from the keychain, sync status "logged out"; personal data stays local.

## 10. Security

- All permission checks live in the service layer; the server runs its own copy and does not trust the client.
- Visibility filters in pull queries, list and search queries and single `Get` calls. To avoid forgetting one, every repository query uses a shared visibility subquery, covered by table-driven tests.
- Personal push: only the workspace owner; every row's `workspace_id` must equal the URL's workspace.
- Passwords: argon2id. Tokens: 32 random bytes, only SHA-256 hashes stored. Invitation link: 7 days, single use, the invited email must match the account email. Password reset link: 1 hour.
- Rate limits (in memory, per IP and email) on register, login, password reset, invitation accept.
- TLS by Caddy. The server API uses Bearer tokens only, no cookies, so no CSRF and no CORS. `MaxBytesReader` on every body. PostgreSQL is not exposed.
- Tokens, passwords and request bodies are never logged.

## 11. Performance

- Pull: index `(workspace_id, server_seq)`, pages of 1000 rows; visibility via joins over plan and project access; fine for the test scale.
- The per-workspace row lock serializes writes to one workspace; acceptable for tens of users.
- SSE carries only a signal; connections are cheap.
- Team-workspace reads come from the local cache, so the UI is as fast as today.

## 12. Testing strategy

Tests first, as the conventions require.

- Service tests (existing setup, SQLite): table-driven permission matrix (role × operation) for every write method; visibility (restricted project/plan, `access.bypass`, access through a team); "list must contain yourself"; last-owner rule; deleting a role in use.
- `pgrepo` tests against a real PostgreSQL; skipped without `YAP_TEST_PG_DSN`, failing in CI when `CI` is set (same pattern as `requireGit`). Where possible the same service tests run against both repository implementations.
- Sync end-to-end with an `httptest` server and two local databases: personal write → push → pull; same row edited on two devices (later arrival wins); constraint rejection; `resync_required`; cache cleared when access is revoked; team write while offline → `offline_read_only`.
- Auth and invitations: register, login, wrong password, rate limit, expired invitation, reused invitation, email mismatch.
- Frontend: `bun run lint`, `bun run build`, `bun run test`, manual checklist.

## 13. Migration and backward compatibility

- Docs first: `docs/database.md` (§8 drops project-level access control, new tables, §7 filled with the decisions), `docs/project_description.md`, `docs/architecture.md`.
- Migration 015 seeds the system roles and maps the existing `owner`; existing data is unchanged.
- Outbox triggers catch writes after the migration; on first login all personal rows are queued in one batch.
- API path change: frontend and backend are in the same repo; switched in one commit.
- The local app reads `SERVER_URL` from `.env`; when empty, account features are hidden and the app works as today. Rollback = empty `SERVER_URL`.

## 14. Decisions taken during design

| Topic | Decision |
| --- | --- |
| Scope | Accounts + team workspaces + roles; resources not synced in v1 |
| Personal sync | Offline-first, row-level LWW by server order, visible status |
| Team workspace | Online writes, offline read-only cache |
| Conflict archive / backups | None in v1 |
| Purge | 30 days |
| Auth | Email + password, email invitations, password reset by link |
| Registration | Open; anyone can create team workspaces and invite |
| First login with local data | Empty → replace silently; non-empty → ask merge / back up and replace |
| Realtime | SSE signal + pull; 30 s polling fallback |
| Business rules on server | Reuse `internal/service` with PostgreSQL repositories |
| Frontend → server | Always through the local backend |
| Roles | Custom roles as permission sets; `owner` fixed |
| Visibility | Project + plan level; lists of roles and teams; owner and `access.bypass` see all; the creator must include their own role or team |
| Invitation / reset links | Pages served by the server at `/invite/{token}`, `/reset/{token}` |
| AI in team workspaces | Off in v1 |
| Removed member / deleted workspace | Local cache deleted; workspace soft-deleted, purged after 30 days |
| Device tokens | No expiry, revocable from the devices list |
| Distribution | Single local binary with the embedded frontend, GitHub Releases |
| Hosting | One VPS, Docker Compose (server, PostgreSQL, Caddy), `yetanotherplanner.tech` |
| `user_settings` | Not synchronized in v1 (no `workspace_id`, so no server sequence); settings stay per device |

---

# Part 2 — Implementation Plan

Each step leaves the system working and is reviewable on its own. Every step: tests first, then `go vet ./...`, `go test -race ./...`, `gofmt -l .`, `bun run lint`, `bun run test`, `bun run build`.

## Step 0: Documentation

- Files: `docs/database.md`, `docs/project_description.md`, `docs/architecture.md` (modify), `docs/server.md` (new, this document).
- Changes: remove project-level access control from §8; add `roles`, `project_access`, `plan_access`, sync tables, server-only tables; fill §7 with the sync decisions.
- Done when: docs describe the target schema and rules.

## Step 1: Per-request session and workspace-scoped routes (local only)

- Files:
  - `backend/internal/model/model.go` (modify `Session`)
  - `backend/internal/handler/session.go` (new: `SessionFunc`, `{ws}` resolver)
  - every `backend/internal/handler/*.go` constructor and `Register` (modify: `SessionFunc`, `/api/w/{ws}/...`)
  - `backend/internal/service/session.go`, `backend/internal/repository/session.go` (resolve a membership by user + workspace)
  - `backend/cmd/backend/main.go`
  - `apps/web/src/App.tsx`, `apps/web/src/api/client.ts`, all `apps/web/src/hooks/use*.ts` (query keys), new `apps/web/src/hooks/useWorkspaceId.ts`
- Tests: update handler test helpers; unknown workspace → 404.
- Done when: the app behaves exactly as before under `/w/{personal-id}/...`.

## Step 2: Roles and permissions (local)

- Files:
  - `backend/internal/database/migrations/sqlite/015_roles.sql` (new: `roles`, rebuild `memberships` with `role_id`, seed system roles)
  - `backend/internal/model/permission.go` (new), `backend/internal/model/model.go` (`Role`)
  - `backend/internal/repository/role.go` (new), `backend/internal/service/role.go` (new), `backend/internal/service/authz.go` (new)
  - `require(...)` added to write methods in `project.go`, `task.go`, `comment.go`, `label.go`, `workspace.go`
  - `backend/internal/handler/role.go` (new)
- Tests: migration test (existing owner mapped); permission matrix; role CRUD; `owner` immutable; role in use.
- Done when: personal workspace unchanged; services reject missing permissions.

## Step 3: Teams, members, restricted visibility (local)

- Files:
  - `backend/internal/database/migrations/sqlite/016_access.sql` (new: `restricted` columns, `project_access`, `plan_access`)
  - `backend/internal/service/team.go`, `member.go`, `access.go` (new) + repositories
  - visibility subquery in `repository/project.go`, `task.go`, `search.go`, `comment.go`, `task_activity.go`, `label.go`
  - `backend/internal/handler/team.go`, `member.go`, `access.go` (new)
- Tests: visibility matrix; "list must contain yourself"; last owner; leaving closes `team_members` / `task_assignees`.
- Done when: rules work locally (exercised in tests with a synthetic team workspace).

## Step 4: PostgreSQL foundation

- Files:
  - `backend/go.mod` (add `github.com/jackc/pgx/v5`)
  - `backend/internal/database/postgres.go` (new: open via `pgx/v5/stdlib`), `backend/internal/database/migrate.go` (modify: PostgreSQL runner with `schema_migrations`)
  - `backend/internal/database/migrations/postgres/001_init.sql` (new: full equivalent schema + server-only tables + `server_seq` + `workspace_sync`)
  - `backend/internal/testdb/postgres.go` (new)
  - `.github/workflows/ci.yml` (new or modify: PostgreSQL service container)
- Done when: migrations apply on an empty PostgreSQL in CI.

## Step 5: PostgreSQL repositories

- Files: `backend/internal/pgrepo/*.go` (new): session, workspace, member, role, team, access, project, task, comment, label, task_activity, settings, search; `pgrepo/seq.go` (tx-scoped seq stamping).
- Tests: run the service test suites against both implementations.
- Done when: service tests pass on SQLite and PostgreSQL.

## Step 6: Server skeleton, auth, first deployment

- Files:
  - `backend/cmd/server/main.go` (new), `backend/internal/config/server.go` (new: `DATABASE_URL`, `SERVER_ADDR`, `PUBLIC_URL`, `MAIL_MODE`, SMTP settings)
  - `backend/internal/auth/` (new), `backend/go.mod` (`golang.org/x/crypto`)
  - `backend/internal/service/auth.go`, `backend/internal/pgrepo/account.go` (new)
  - `backend/internal/handler/auth.go`, `handler/ratelimit.go`, server `SessionFunc` from Bearer token (new)
  - `backend/Dockerfile.server` (new), `.github/workflows/deploy.yml` (new)
- Tests: register, login, wrong password, rate limit, token revocation.
- Done when: `https://yetanotherplanner.tech/healthz` answers from the VPS.

## Step 7: Team workspaces and invitations (server)

- Files: `backend/internal/service/invitation.go`, `backend/internal/mail/` (new), `backend/internal/handler/invitation.go`, `backend/internal/webpages/` (templates + handler), workspace-create endpoint in `handler/workspace.go`.
- Tests: create workspace (seeded roles, creator owner); invite, accept as new and existing user, expired, reused, email mismatch, revoked.
- Done when: an invitation can be accepted end to end against the server (with `LogSender`).

## Step 8: Sync on the server

- Files: `backend/internal/service/sync.go`, `backend/internal/pgrepo/sync.go`, `backend/internal/realtime/` (SSE hub), `backend/internal/handler/sync.go`, purge job in `cmd/server/main.go`.
- Tests: push (owner only, workspace check, savepoint rejections), pull (cursor, visibility, epoch), `resync_required`, purge watermark.
- Done when: sync endpoints behave as specified in tests.

## Step 9: Sync client and proxy (local)

- Files:
  - `backend/internal/database/migrations/sqlite/017_sync.sql` (new: outbox, triggers, `sync_apply`, `sync_state`, `sync_rejected`)
  - `backend/internal/syncclient/` (new: client, pusher, puller, proxy, SSE)
  - `backend/internal/secrets/server_keyring.go` (new)
  - `backend/internal/service/account_server.go` (new: register/login/resolve)
  - `backend/internal/handler/router.go` (new: personal / team-read / team-write routing), `handler/server_account.go`, `handler/sync_status.go`, `handler/events.go`
  - `backend/internal/config/config.go` (`SERVER_URL`), local purge job
- Tests: end-to-end with `httptest` server and two local databases (scenarios in §12).
- Done when: two local instances sync a personal workspace and share a team workspace.

## Step 10: Frontend

- Files (new): `WorkspaceSwitcher.tsx`, `SyncStatusBadge.tsx`, `OfflineBanner.tsx`, `LoginResolveDialog.tsx`, `SettingsMembers.tsx`, `SettingsRoles.tsx`, `SettingsTeams.tsx`, `SettingsInvitations.tsx`, `AccessEditor.tsx`, hooks `useMembers.ts`, `useRoles.ts`, `useTeams.ts`, `useInvitations.ts`, `useSyncStatus.ts`, `useServerEvents.ts`, types per resource.
- Files (modify): `SideBar.tsx`, `SettingsAccount.tsx`, `SettingsModal.tsx`, `SettingsCategories.tsx`, `ProjectDialogs.tsx`, `PlanDialogs.tsx`, `CreateProjectForm.tsx`, `CreatePlanForm.tsx`, `useWorkspace.ts`, `client.ts`, `en.json`, `tr.json`; hide Resources / AI / GitHub in team workspaces.
- Done when: manual checklist passes (switch workspaces, invite, accept, roles, restricted plan, offline read-only, sync badge).

## Step 11: Distribution

- Files: `backend/internal/webui/` (new: `embed` of the frontend build), `Makefile` (copy `apps/web/dist` into the package before `go build`), `.github/workflows/release.yml` (binaries for Linux, macOS, Windows on tag).
- Done when: a downloaded binary starts the full app and opens in the browser.

## Rollout

1. Server deployed after Step 6; each later server step redeploys through `deploy.yml`.
2. Local releases are cut only after Step 10; `SERVER_URL` defaults to `https://yetanotherplanner.tech` in release builds.
3. Rollback: server — redeploy the previous image tag; local — empty `SERVER_URL`.
