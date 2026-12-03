# remarkable-calendar

ICS calendar suspend screen for reMarkable 2. Runs entirely on the device — no external computer needed.

Pure Python 3 with zero pip dependencies. Uses the system's FreeType library for nice text rendering, with an embedded bitmap font as fallback.

## Install

From your Windows PC:

The tablet needs a Python 3 at `/home/root/.python/bin/python3` (the installer
checks for it and stops if it is missing).

From your Windows PC, in the repo's root (the folder here is called `calendar`):

```
scp -r calendar root@10.11.99.1:~/remarkable-calendar
ssh root@10.11.99.1
cd remarkable-calendar
sh install.sh
```

The installer points the systemd service at the folder it is run from. After a
firmware update run `sh install.sh` again and re-enable the timer: the update
replaces the system partition, and the service, the timer and the sleep screen
go with it. The config and the cache in `/home/root` stay.

## Configure

Edit `/home/root/.config/remarkable-calendar.conf` (keep it `chmod 600`).

CalDAV (Nextcloud) shows every event calendar of the account, including
shared calendars and webcal subscriptions. Recurring events of the account's
own calendars are expanded by the server. Webcal subscriptions and `ics_url`
feeds are expanded on the tablet: daily, weekly (with `BYDAY`), monthly (by
day of the month or "2nd Tuesday") and yearly rules, `EXDATE`, and moved or
cancelled occurrences. Rarer rules (`BYSETPOS`, `BYWEEKNO`, hourly) are not.

```ini
[calendar]
caldav_url = https://cloud.example.com/remote.php/dav/calendars/USER/
caldav_user = USER
caldav_password = APP_PASSWORD
```

Use a Nextcloud app password (Settings > Security > Devices & sessions),
not your login password, and never commit it.

Alternatively (or additionally) set a plain ICS feed with `ics_url`. A private
feed address works like a password: the script only ever logs its host name.

Times are shown in the tablet's own timezone (check with `date` on the tablet).
If that is UTC, every event is an hour or two off; add this line under
`[Service]` in `/etc/systemd/system/remarkable-calendar.service`, then run
`systemctl daemon-reload` (the value is Central European Time with summer time,
and needs no timezone files on the tablet):

```
Environment=TZ=CET-1CEST,M3.5.0,M10.5.0/3
```

An event with its own `TZID` is converted when the tablet's Python has the
timezone data for it; otherwise its time is taken as local time.

## Test

```bash
/home/root/.python/bin/python3 ~/remarkable-calendar/remarkable-calendar.py --no-restart
```

## Enable auto-update

```bash
systemctl enable --now remarkable-calendar.timer
```

Updates every hour while the tablet is awake (a run missed during sleep
happens right after wake-up) and 2 minutes after boot. It runs at low
priority so it does not slow down the UI.

If the calendar server can't be reached, the last fetched events
(`/home/root/.cache/remarkable-calendar/events.ics`) are drawn again with
the current date and weather, and the footer says "offline". If only one of
the calendars fails, the others are shown and the footer says how many are
missing. The PNG is written atomically, so the sleep screen is never half-written.

## What is on the screen

Today's weather at the top, then up to 14 days of events. Each day's header
has that day's forecast; two or more empty days in a row share one line. The
footer shows when it was drawn and the battery level (in black below 15%).

## Tests

```bash
python -m unittest test_calendar
```

Runs on a PC, without network or a tablet.

## Check status

```bash
systemctl list-timers remarkable-calendar.timer
journalctl -u remarkable-calendar.service
```
