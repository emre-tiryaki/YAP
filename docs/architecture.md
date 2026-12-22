# Project Architecture

```mermaid
flowchart LR
    n1["User"] --> n2
    subgraph Local
        n2["Frontend"] --> n3["Backend"]
        n3 --> n4["SQLite"]
    end
    n3 --> n5["Server"]
    n5 --> n6["PostgreSQL"]

    n1@{ icon: "fa:user", pos: "b"}
    n2@{ shape: text}
    n3@{ shape: text}
    n4@{ shape: disk}
    n5@{ shape: text}
    n6@{ shape: db}
```

Project is a personal and team project planner.

For personal use it will only use Frontend, Backend and SQLite.

For accounts, team workspaces and device sync, the local backend talks to the server (`backend/cmd/server`), which uses PostgreSQL. The frontend never calls the server directly; it always goes through the local backend.

```mermaid
flowchart LR
    FE["Frontend"] -->|"/api/w/{ws}/..."| LB["Local backend"]
    LB -->|"personal: read + write"| SQ[("SQLite")]
    LB -->|"team: read (cache)"| SQ
    LB -->|"team write: proxy + Bearer token"| SV["yap-server"]
    LB <-->|"personal push/pull, SSE signal"| SV
    SV --> PG[("PostgreSQL")]
```

Both binaries live in one Go module and share `model`, `service` and `handler`; only the repositories differ (`repository` for SQLite, `pgrepo` for PostgreSQL). Details in `docs/server.md`.

## Frontend

Frontend will be written in React + TypeScript.
Bun is the package manager for it

## Backend

Backend will be written in go

It will use SQLite for local database

Handlers take a per-request session (`handler.SessionFunc func(*http.Request) (model.Session, error)`), resolved from the `{ws}` segment of `/api/w/{ws}/...`. Locally it matches `{ws}` against the local user's memberships; on the server it resolves the user from the Bearer token and the membership from the URL.

Sync client and proxy (`internal/syncclient`, local only):

- Personal workspace: triggers fill `sync_outbox`; a pusher sends the rows and a puller applies server changes (triggers silenced by `sync_apply`). Row-level last-writer-wins by server arrival order.
- Team workspace: reads come from the local cache; writes are proxied to the server with the user's Bearer token (token in the OS keychain), then the workspace is pulled before answering. Offline, writes fail with `offline_read_only`.
- An SSE signal from the server makes the client pull almost immediately; polling every 30 s is the fallback.
- The frontend build is embedded in the binary (`internal/webui`) for single-binary distribution.

## Server

Will be written in go

Will use PostgreSQL for team management and synchronizing devices

Entry point `backend/cmd/server`. It reuses the services of `internal/service` with PostgreSQL repositories (`internal/pgrepo`) and adds accounts and device tokens (`internal/auth`), invitations and password reset (`internal/mail`, `internal/webpages`), sync endpoints and an SSE hub (`internal/realtime`), and a daily purge job. Permissions and visibility are checked in the service layer on the server; the client is not trusted. Hosting: one VPS with Docker Compose (server, PostgreSQL, Caddy for TLS).
