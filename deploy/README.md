# Deploying the YAP server

Stack: Caddy (TLS, ports 80/443) -> server (Go, :8081) -> PostgreSQL 17 (not published).

## First time on the VPS

1. Point a DNS A record for `yetanotherplanner.tech` at the VPS.
2. Install Docker with the compose plugin. Allow ports 80 and 443.
3. Copy this `deploy/` folder to `/opt/yap`.
4. In `/opt/yap`: copy `.env.server.example` to `.env.server` and fill it in. Copy `.env.example` to `.env` and set `POSTGRES_PASSWORD` to the same password as in `DATABASE_URL`.
5. Push the server image (see "Releasing a new version") and make it pullable (public package, or `docker login ghcr.io` on the VPS).
6. `docker compose up -d`. The server applies database migrations on start.

## Releasing a new version

Deploys are manual. From the repo root, build and push the image (needs `docker login ghcr.io`):

```bash
TAG=$(git rev-parse HEAD)
IMAGE=ghcr.io/emre-tiryaki/yap-server
docker build -f backend/Dockerfile.server -t $IMAGE:$TAG -t $IMAGE:latest backend
docker push $IMAGE:$TAG
docker push $IMAGE:latest
```

Then on the VPS: `cd /opt/yap && docker compose pull server && docker compose up -d`.

## Rollback

`cd /opt/yap && TAG=<old sha> docker compose up -d`

Migrations only move forward; a rollback to an older image keeps the newer schema.
