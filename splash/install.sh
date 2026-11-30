#!/bin/sh
# Installs the system splash screens (power off, starting, battery empty).
# suspended.png is NOT touched: remarkable-calendar generates it.
# rebooting/overheating are restored from the stock backup.
# Re-run after a firmware update (updates restore the stock images).
set -e
DIR=$(cd "$(dirname "$0")" && pwd)
DST=/usr/share/remarkable
BAK=/home/root/splash-original
if [ ! -d "$BAK" ]; then
  mkdir -p "$BAK"
  cp -a "$DST"/*.png "$BAK"/
fi
for f in poweroff starting batteryempty; do
  cp "$DIR/$f.png" "$DST/$f.png"
done
for f in rebooting overheating; do
  [ -f "$BAK/$f.png" ] && cp "$BAK/$f.png" "$DST/$f.png"
done
echo "splash screens installed"
