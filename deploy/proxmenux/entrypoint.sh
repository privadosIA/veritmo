#!/bin/sh
# Entry point of the catalog image. `serve` updates the database (keeping a copy of it first when the program changed) and starts the server; any
# other argument is a command of veritmo. VERITMO_TOKEN is required: without it the server does not start and says so.
set -eu
if [ "${1:-}" != "serve" ]; then
    exec veritmo "$@"
fi
shift
cd /data
mkdir -p home config cache .orchestrator
db=.orchestrator/orchestrator.db
version="$(veritmo version 2>/dev/null || echo unknown)"
if [ -f "$db" ] && [ "$(cat .image-version 2>/dev/null || true)" != "$version" ]; then
    copy="backups/before-$(date +%Y%m%d-%H%M%S)"
    mkdir -p "$copy"
    cp -p "$db"* "$copy"/
    echo "veritmo: a copy of the database was kept in /data/$copy before updating it"
fi
veritmo data migrate --db "$db"
printf '%s\n' "$version" > .image-version
# shellcheck disable=SC2086  # SERVER_ARGS is a list of options on purpose
exec veritmo serve --addr "${SERVER_ADDR:-0.0.0.0:4666}" --projects-dir /data/projects --models-dir "$MODELS_DIR" --db "$db" ${SERVER_ARGS:-} "$@"
