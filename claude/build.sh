#!/bin/bash
# Builds the AppLoad folder for the tablet into dist/claude/.
#   ./build.sh          ARMv7 for the rM2
#   ./build.sh pc       this computer, for trying the backend
# Needs Go and Qt's rcc (from Qt 6, or pyside6-rcc).
set -euo pipefail
cd "$(dirname "$0")"
OUT="${OUT:-dist/claude}"
RCC="${RCC:-$(command -v rcc || command -v pyside6-rcc)}"
rm -rf "$OUT" && mkdir -p "$OUT/backend"
cp icon.png manifest.json "$OUT/"
# The old format reads on every Qt the tablet might have.
"$RCC" --binary --format-version 2 --compress-algo zlib -o "$OUT/resources.rcc" application.qrc
if [ "${1:-}" = pc ]; then
    (cd backend && go build -o "../$OUT/backend/entry" .)
else
    (cd backend && GOOS=linux GOARCH=arm GOARM=7 CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o "../$OUT/backend/entry" .)
fi
echo "kész: $OUT"
