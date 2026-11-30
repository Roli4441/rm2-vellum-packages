#!/bin/sh
# Install remarkable-calendar on the reMarkable 2
# Run this ON the device after copying files to ~/remarkable-calendar/

set -e

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
CONF="/home/root/.config/remarkable-calendar.conf"

# Copy systemd units
cp "$SCRIPT_DIR/systemd/remarkable-calendar.service" /etc/systemd/system/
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
