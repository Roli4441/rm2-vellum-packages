#!/bin/sh
# Installs system splash screens from the PNGs next to this script.
# Any of poweroff/starting/rebooting/batteryempty/overheating.png that is
# present gets installed. An image this script installed earlier and that
# is no longer here is put back from the stock backup; images it never
# replaced are left alone, so a firmware update's new ones stay.
# suspended.png is NOT touched: remarkable-calendar generates it.
# Re-run after a firmware update (updates restore the stock images).
set -e
DIR=$(cd "$(dirname "$0")" && pwd)
DST=/usr/share/remarkable
BAK=/home/root/splash-original
LIST="$BAK/.installed"
if [ ! -d "$BAK" ]; then
  # Copied aside first: a half-finished backup must not pass for a full one.
  rm -rf "$BAK.tmp"
  mkdir -p "$BAK.tmp"
  cp -a "$DST"/*.png "$BAK.tmp"/
  mv "$BAK.tmp" "$BAK"
fi
touch "$LIST"
# Written next to the target and renamed, so a full disk can't leave half a picture.
put() {
  cp "$1" "$2.new" || { rm -f "$2.new"; return 1; }
  mv "$2.new" "$2"
}
for f in poweroff starting rebooting batteryempty overheating; do
  if [ -f "$DIR/$f.png" ]; then
    put "$DIR/$f.png" "$DST/$f.png"
    grep -qx "$f" "$LIST" || echo "$f" >> "$LIST"
  elif grep -qx "$f" "$LIST" && [ -f "$BAK/$f.png" ]; then
    put "$BAK/$f.png" "$DST/$f.png"
    grep -vx "$f" "$LIST" > "$LIST.new" || true
    mv "$LIST.new" "$LIST"
  fi
done
echo "splash screens installed"
