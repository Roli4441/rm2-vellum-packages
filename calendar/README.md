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

Edit `/home/root/.config/remarkable-calendar.conf` and set your ICS URL:

```ini
[calendar]
ics_url = https://calendar.google.com/calendar/ical/YOUR_ID/basic.ics
```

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
