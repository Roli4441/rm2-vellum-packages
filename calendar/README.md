# remarkable-calendar

ICS calendar suspend screen for reMarkable 2. Runs entirely on the device — no external computer needed.

Pure Python 3 with zero pip dependencies. Uses the system's FreeType library for nice text rendering, with an embedded bitmap font as fallback.

## Install

From your Windows PC:

```
scp -r remarkable-calendar root@10.11.99.1:~/remarkable-calendar
ssh root@10.11.99.1
cd remarkable-calendar
sh install.sh
```

## Configure

Edit `/home/root/.config/remarkable-calendar.conf` (keep it `chmod 600`).

CalDAV (Nextcloud) shows every event calendar of the account, including
shared calendars and webcal subscriptions. Recurring events are expanded
by the server.

```ini
[calendar]
caldav_url = https://cloud.example.com/remote.php/dav/calendars/USER/
caldav_user = USER
caldav_password = APP_PASSWORD
```

Use a Nextcloud app password (Settings > Security > Devices & sessions),
not your login password, and never commit it.

Alternatively (or additionally) set a plain ICS feed with `ics_url`.

## Test

```bash
/home/root/.python/bin/python3 ~/remarkable-calendar/remarkable-calendar.py --no-restart
```

## Enable auto-update

```bash
systemctl enable --now remarkable-calendar.timer
```

Updates daily at 4 AM and 2 minutes after boot.

## Check status

```bash
systemctl list-timers remarkable-calendar.timer
journalctl -u remarkable-calendar.service
```
