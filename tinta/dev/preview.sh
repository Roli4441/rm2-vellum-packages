#!/bin/bash
# Renders every tab to dev/preview/shots/ from live fake-server data, without
# AppLoad and without a tablet. Set STATE to a JSON file to skip the backend.
set -euo pipefail
cd "$(dirname "$0")/.."
KAMU="${KAMU:-http://127.0.0.1:8765}"
export TINTA_DATA_DIR="$PWD/dist/dev-data"
mkdir -p dev/preview/shots
if [ -n "${STATE:-}" ]; then
    cp "$STATE" dev/preview/state.json
else
    (cd backend && go run . dev-login "$KAMU" && printf '{"status":"ready","view":%s}' "$(go run . dump)") > dev/preview/state.json
fi
python dev/preview/run.py # PySide6, with the app's resources.rcc
ls dev/preview/shots
