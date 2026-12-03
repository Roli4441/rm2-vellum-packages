#!/bin/sh
# Install remarkable-calendar on the reMarkable 2
# Run this ON the device, from the folder the files were copied to (any name).

set -e

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
CONF="/home/root/.config/remarkable-calendar.conf"
PYTHON=/home/root/.python/bin/python3

if [ ! -x "$PYTHON" ]; then
    echo "No Python on the tablet: $PYTHON" >&2
    echo "Install it first (see README), then run this again." >&2
    exit 1
fi

# Copy systemd units; the service runs the script from this folder, whatever its name
sed "s|/home/root/remarkable-calendar/|$SCRIPT_DIR/|"     "$SCRIPT_DIR/systemd/remarkable-calendar.service" > /etc/systemd/system/remarkable-calendar.service
cp "$SCRIPT_DIR/systemd/remarkable-calendar.timer" /etc/systemd/system/
systemctl daemon-reload

# Config (don't overwrite existing)
if [ ! -f "$CONF" ]; then
    mkdir -p /home/root/.config
    cp "$SCRIPT_DIR/remarkable-calendar.conf" "$CONF"
    chmod 600 "$CONF"
    echo "Created config: $CONF"
    echo ">>> Edit it and set caldav_password (or ics_url)! <<<"
else
    echo "Config already exists: $CONF"
fi

echo ""
echo "Installed! Next steps:"
echo "  1. Edit $CONF and set caldav_password (or ics_url)"
echo "  2. Test:  /home/root/.python/bin/python3 $SCRIPT_DIR/remarkable-calendar.py --no-restart"
echo "  3. Enable timer:  systemctl enable --now remarkable-calendar.timer"
echo ""
