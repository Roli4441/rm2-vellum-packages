# rm-discord – Discord a reMarkable 2-n

Két rész, a Messenger mintájára:

- **VM (`<host>`)**: az `rm-discord` Go szolgáltatás egy böngészőfülhöz hasonlóan tartja a kapcsolatot a Discorddal
  (gateway + REST API), és JSON-t meg szürke képeket ad a tablet felé a `https://<host>/discord/<DISCORD_SECRET>/...` címen.
- **Tablet**: a „Discord” nevű AppLoad app (xovi). Tiszta QML, backend nélkül: privát üzenetek, szerverek és csatornák,
  üzenetek képekkel, válasz a saját magyar billentyűzettel.

## A Discord a tablet otthoni IP-jét látja

A szerver minden kapcsolata (gateway, API, képek) a `127.0.0.1:1080` SOCKS5 proxyn megy, ami a Messengerhez épített
tablet-alagút (`messenger/tunnel`: `rm-socks` + `rm-messenger-tunnel`). Közvetlenül sosem csatlakozik: ha a tablet alszik,
a szerver vár, és növekvő szünetekkel próbálja újra (legfeljebb 5 percenként; ha a Discord bontotta a kapcsolatot, 10 perc múlva).
Ha a tablet legalább egy perc csend után újra kér valamit (felébredt), a szerver azonnal újrapróbál.
Képet csak a Discord saját címeiről tölt le (`*.discordapp.net`, `*.discordapp.com`, `*.discord.com`), így egy üzenet nem nyittathat meg vele más címet.

## Belépés: QR-kód

Az app QR-kódot mutat, ezt a telefonos Discord appal kell beolvasni (Beállítások → Kód beolvasása), és ott jóváhagyni.
Jelszó és captcha nem megy át a tableten. A szerver csak a kapott tokent tárolja (`/var/lib/rm-discord/token`, 0600).
Óránként legfeljebb 5 belépési próbát enged.

A „Kilépés” a Discordnál is érvényteleníti a tokent, és törli a mentett képeket.

**Kockázat:** a Discord szabályzata tiltja a felhasználói fiók nem hivatalos klienssel való használatát. Ez a szerver
úgy viselkedik, mint egy megnyitott discord.com fül (olvasás, küldés, olvasottnak jelölés), automatikus üzenetküldés
nincs benne, de a fiók letiltásának kis esélye ettől még megvan.

## API

Minden a `/<DISCORD_SECRET>` alatt van:

| Kérés | Mit csinál |
|---|---|
| `GET /status` | `logged_out` (a `login.stage`: `starting`, `scan`, `confirm`, `done`, `error`), `connecting`, `ready`, `waiting`, `error` |
| `POST /login/start`, `POST /login/cancel`, `GET /login/qr.png` | QR-belépés |
| `POST /logout` | kilépés (a Discordnál is) |
| `GET /home` | privát üzenetek (legutóbbi 80) és a szerverek, olvasatlan / említés jelzéssel |
| `GET /guild/<id>` | egy szerver szöveges csatornái, amiket látsz |
| `GET /channel/<id>` | az utolsó üzenetek (`?reload=1` friss, `?before=<id>` régebbiek) |
| `POST /channel/<id>/send` | `{"text": "..."}` elküldése |
| `POST /channel/<id>/ack` | olvasottnak jelölés, mint amikor a böngészőben megnézed |
| `GET /img/<kulcs>.jpg` | kép, szürkén, legfeljebb 1000 px (30 napig a VM-en tárolva) |

Egy csatorna `rev`-je csak akkor változik, ha abban tényleg jött valami, így a tablet csak ekkor rajzol újra.
A listáknál a tablet magát a listát hasonlítja össze, mert a közös `rev` bármelyik szerver üzenetére változik.
A `home` és a `guild` is belépést kér (401, ha nincs), az azonosítók csak számok lehetnek.

## VM

| Mi | Hol |
|---|---|
| Bináris | `/opt/rm-discord/rm-discord` |
| Szolgáltatás | `rm-discord.service`: DynamicUser, 127.0.0.1:8791, max 180 MB |
| Konfig | `/etc/rm-discord.env` (`DISCORD_SECRET`, legalább 24 karakter) |
| Caddy | `handle_path /discord/*` → 8791 |

**A VM-en ne fordíts** (1 GB RAM, swap nélkül). Fordítás a gépen:

```
cd discord/server
$env:GOOS="linux"; $env:GOARCH="amd64"; $env:CGO_ENABLED="0"; go build -o rm-discord .
```

Telepítés:

```
scp server/rm-discord rm-discord.service <VM felhasználó>@<VM IP>:
ssh <VM felhasználó>@<VM IP>
sudo install -D -m 755 rm-discord /opt/rm-discord/rm-discord
sudo install -m 644 rm-discord.service /etc/systemd/system/
echo "DISCORD_SECRET=$(openssl rand -hex 24)" | sudo tee /etc/rm-discord.env
sudo chmod 600 /etc/rm-discord.env
sudo systemctl daemon-reload && sudo systemctl enable --now rm-discord
```

A Caddyfile-ba a `<host>` blokkba, a többi `handle_path` mellé:

```
handle_path /discord/* {
	reverse_proxy 127.0.0.1:8791
}
```

Napló: `sudo journalctl -u rm-discord -n 50`. Teszt egy ál-Discorddal, hálózat nélkül: `cd server && go test ./...`.

## Tablet

1. App build: `python app/build.py https://<host>/discord/<DISCORD_SECRET>` (PySide6 kell az `rcc` miatt).
2. Másolás: `scp app/dist/rm-discord/* remarkable:/home/root/xovi/exthome/appload/rm-discord/`
3. AppLoad „Reload”, és megjelenik a „Discord”.

Előnézet tablet nélkül: `python design/preview.py discord/app/dist/rm-discord <kimenet>`.

`app/dist/` és a `.secret` fájl a titkos címet tartalmazza, ne oszd meg.
