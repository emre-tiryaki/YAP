#!/usr/bin/env bash
# Runs the sync server and two separate YAP "devices" on this machine, to watch
# sync work. Everything lives in .sync-demo/ and one Docker container; the
# database in .env is never touched.
set -euo pipefail
cd "$(dirname "$0")/.."

PG=yap-sync-demo-pg
PG_PORT=${PG_PORT:-55432}
SERVER_PORT=${SERVER_PORT:-8090}
A_PORT=${A_PORT:-8091}
B_PORT=${B_PORT:-8092}
DATA="$PWD/.sync-demo"
BIN="$PWD/bin"

if [[ "${1:-}" == clean ]]; then
	docker rm -fv "$PG" >/dev/null 2>&1 || true
	rm -rf "$DATA"
	echo "sync demo data removed"
	exit 0
fi

for bin in yap yap-server; do
	[[ -x "$BIN/$bin" ]] || { echo "bin/$bin is missing, run: make sync-demo"; exit 1; }
done
mkdir -p "$DATA/a" "$DATA/b"

pids=()
cleanup() {
	trap - EXIT INT TERM
	((${#pids[@]})) && kill "${pids[@]}" 2>/dev/null || true
	wait || true
	docker stop "$PG" >/dev/null 2>&1 || true
}
trap cleanup EXIT
trap 'exit 0' INT TERM

if ! docker start "$PG" >/dev/null 2>&1; then
	docker run -d --name "$PG" -p "127.0.0.1:$PG_PORT:5432" \
		-e POSTGRES_USER=yap -e POSTGRES_PASSWORD=yap -e POSTGRES_DB=yap postgres:17 >/dev/null
fi
# Over TCP: the image's init phase only answers on the unix socket.
for ((i = 0; ; i++)); do
	docker exec "$PG" pg_isready -q -h 127.0.0.1 -U yap -d yap && break
	((i < 60)) || { echo "postgres did not start"; exit 1; }
	sleep 0.5
done

wait_http() { # url pid
	until curl -sf "$1" >/dev/null; do
		kill -0 "$2" 2>/dev/null || { echo "failed to start: $1"; exit 1; }
		sleep 0.3
	done
}

DATABASE_URL="postgres://yap:yap@127.0.0.1:$PG_PORT/yap?sslmode=disable" \
	SERVER_ADDR="127.0.0.1:$SERVER_PORT" PUBLIC_URL="http://localhost:$SERVER_PORT" \
	MAIL_MODE=log TRUST_PROXY=0 "$BIN/yap-server" > >(sed -u 's/^/[server]   /') 2>&1 &
pids+=($!)
wait_http "http://localhost:$SERVER_PORT/healthz" $!

device() { # name port
	DB_PATH="$DATA/$1/app.db" RESOURCES_PATH="$DATA/$1/resources" BACKEND_PORT="$2" \
		DISPLAY_NAME="device-$1" SERVER_URL="http://localhost:$SERVER_PORT" \
		YAP_OPEN_BROWSER=0 "$BIN/yap" > >(sed -u "s/^/[device-$1] /") 2>&1 &
	pids+=($!)
	wait_http "http://localhost:$2/hello-world" $!
}
device a "$A_PORT"
device b "$B_PORT"

cat <<MSG

  Device A: http://localhost:$A_PORT
  Device B: http://localhost:$B_PORT
  Server:   http://localhost:$SERVER_PORT

  Ctrl+C stops everything and keeps the data; "make sync-demo-clean" deletes it.

MSG
wait -n "${pids[@]}"
