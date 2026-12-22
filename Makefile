SHELL := /bin/bash

-include .env
BACKEND_PORT ?= 8080

.PHONY: dev test build sync-demo sync-demo-clean

dev:
	@trap 'kill 0' EXIT INT TERM; \
	(cd backend && YAP_DEV=1 exec go run ./cmd/backend) & BACK=$$!; \
	until curl -sf http://localhost:$(BACKEND_PORT)/hello-world >/dev/null; do \
		kill -0 $$BACK 2>/dev/null || { echo "backend failed to start"; exit 1; }; \
		sleep 0.5; \
	done; \
	(cd apps/web && exec bun run dev) & WEB=$$!; \
	wait -n $$BACK $$WEB

test:
	cd backend && go test -race ./...
	cd apps/web && bun run test

build:
	cd apps/web && bun install --frozen-lockfile && bun run build
	mkdir -p backend/internal/webui/dist
	find backend/internal/webui/dist -mindepth 1 ! -name .gitkeep -delete
	cp -r apps/web/dist/. backend/internal/webui/dist/
	cd backend && go build -o ../bin/yap ./cmd/backend

# Sync server + two devices on this machine, with their own data.
sync-demo: build
	cd backend && go build -o ../bin/yap-server ./cmd/server
	@exec scripts/sync-demo.sh

sync-demo-clean:
	@scripts/sync-demo.sh clean
