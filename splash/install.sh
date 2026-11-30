#!/bin/sh
# Installs system splash screens from the PNGs next to this script.
# Any of poweroff/starting/rebooting/batteryempty/overheating.png that is
# present gets installed; missing ones are restored from the stock backup.
# suspended.png is NOT touched: remarkable-calendar generates it.
# Re-run after a firmware update (updates restore the stock images).
set -e
DIR=$(cd "$(dirname "$0")" && pwd)
DST=/usr/share/remarkable
BAK=/home/root/splash-original
if [ ! -d "$BAK" ]; then
  mkdir -p "$BAK"
  cp -a "$DST"/*.png "$BAK"/
fi
for f in poweroff starting rebooting batteryempty overheating; do
  if [ -f "$DIR/$f.png" ]; then
    cp "$DIR/$f.png" "$DST/$f.png"
  elif [ -f "$BAK/$f.png" ]; then
    cp "$BAK/$f.png" "$DST/$f.png"
  fi
done
echo "splash screens installed"
