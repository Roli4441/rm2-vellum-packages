# rm2 csomagok és appok

reMarkable 2-re írt saját programok, mindegyik a saját mappájában, saját README-vel
(mi ez, hogyan kell buildelni, telepíteni és használni, és ha van, a szerveroldali része).

| Mappa | Mi ez | Szerveroldal |
|---|---|---|
| [`packages/`](packages/README.md) | Vellum csomagok: Chromium, NetSurf, Puzzles, régi gmail-reader | – |
| [`claude/`](claude/README.md) | Claude-kliens (claude.ai beszélgetések, Claude Code) AppLoad-appként | – |
| [`tinta/`](tinta/README.md) | KRÉTA-kliens (órarend, jegyek, mulasztások) AppLoad-appként | – |
| [`mail/`](mail/README.md) | Levelek: Gmail-olvasó AppLoad-app | `rm-mail` a VM-en + Apps Script |
| [`discord/`](discord/README.md) | Discord-kliens AppLoad-app, QR-belépés | `rm-discord` a VM-en |
| [`messenger/`](messenger/README.md) | Facebook Messenger-kliens: chatek, válasz, titkosított chatek, képek | `rm-messenger` a VM-en, Meta felé a tablet-alagúton át |
| [`weather/`](weather/README.md) | Időjárás az idokep.hu-ról | – |
| [`rss/`](rss/README.md) | Hírek: Telex és 444 RSS-olvasó, offline is | – |
| [`logiscool/`](logiscool/README.md) | Logiscool tananyag-böngésző és órarend | – |
| [`calendar/`](calendar/README.md) | Alvóképernyő naptárral (Nextcloud CalDAV / ICS) és időjárással, systemd timerrel | – |
| [`splash/`](splash/README.md) | Kikapcsolás, indulás, lemerült akku képernyők | – |
| [`design/`](design/README.md) | Közös kinézet: QML-elemek, téma, ikonok, build és előnézet segéd | – |

## Közös szabályok

- **Build mindig a PC-n** (Go, PySide6 `rcc`). A VM-en (1 GB RAM) nem fordítunk, oda csak kész fájl megy.
- **Telepítés a tabletre** `ssh remarkable` / `scp ... remarkable:` hosztnévvel (a `~/.ssh/config`-ban a tablet,
  USB-n `10.11.99.1`). Az AppLoad-appok helye: `/home/root/xovi/exthome/appload/<app>`; másolás után AppLoad *Reload*.
- **Titkok soha nem kerülnek a repóba.** Jelszavak, `sessionKey`, app jelszavak, `MAIL_SECRET`, `DISCORD_SECRET`, `MESSENGER_SECRET`
  csak a tableten vagy a VM `/etc/*.env` fájljaiban vannak (0600). A README-k `<host>`, `<VM IP>`, `YOUR_USER`
  helyőrzőket használnak.
- Az AppLoad-appok QML-je kilépéskor ne hívja az `endpoint.terminate()`-et (összeomlasztja a xochitlt).
