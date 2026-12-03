# rm-messenger – Facebook Messenger a reMarkable 2-n

Olvasás és válasz a tabletről, titkosított (E2EE) chatekkel és képekkel együtt.

Három rész:

- **VM**: az `rm-messenger` Go szolgáltatás (`server/`) tartja a kapcsolatot a Messengerrel. A mautrix-meta híd
  protokoll-könyvtárát (messagix) használja a sima chatekhez, a whatsmeow-t a titkosítottakhoz. A tabletnek JSON-t ad
  a `https://<host>/messenger/<MESSENGER_SECRET>/...` címen.
- **Tablet-alagút** (`tunnel/`): a szerver Meta felé menő forgalma **mindig a tableten át, az otthoni netről** megy ki.
  A tableten fut egy kis SOCKS5 proxy (`rm-socks`), és egy SSH-alagút (`rm-messenger-tunnel`), amitől a VM
  `127.0.0.1:1080` portja ezt a proxyt éri el. A szerver proxy nélkül el sem indul, és közvetlenül soha nem csatlakozik.
- **Tablet-app** (`app/`): „Messenger” AppLoad-app. Tiszta QML, a közös `design/` elemekkel (billentyűzet, offline mentés).

## Miért a tableten át

Egy fiókot a Meta zárolt, amikor ugyanaz a session egyszerre jelent meg magyar (laptop) és amerikai adatközponti IP-ről
(a VM), és ehhez jött pár gyors eszközregisztráció. Ezért:

- Minden Meta-forgalom (HTTP, Lightspeed és E2EE socket, képek) az alagúton megy, így a Meta a megszokott IP-t látja.
- A szerver saját sessiont kap (jelszavas belépés a tabletről), nem a böngésző sütijeit használja.
- A titkosított chatekhez egyetlen eszközt regisztrál, és megtartja. Újraregisztráció csak akkor van, ha a Meta
  kijelentkeztette, és két ilyen teljes újracsatlakozás között legalább 5 perc telik el.
- Ha a tablet alszik, a szerver nem éri el a Metát, és csak vár. Az üzenetek nem vesznek el, ébredéskor megjönnek.

## Használat

- **Belépés**: Messenger → Bejelentkezés, e-mail + jelszó. Ha kell, kétlépcsős kód vagy captcha (a képe megjelenik).
  „Hagyd jóvá a telefonodon” esetén a tablet magától vár (legfeljebb 15 percig), a lépések a szerveren futnak a háttérben.
- **Régi titkosított üzenetek**: a Messenger titkosított mentéséből tölthetők be, a 6 jegyű Messenger PIN-nel
  (a chatlista tetején „PIN megadása”). Ez nem kötelező. A Messenger csak pár hibás próbát enged.
- **Képek és matricák**: a szerver tölti le (a titkosítottakat visszafejti), 1000 px-re kicsinyíti, szürkévé alakítja,
  és 30 napig tárolja. Videó, hang és fájl csak címkével jelenik meg.
- **Offline**: az utolsó chatlista és 30 megnyitott chat a tableten marad (`design/ui/Cache.js`).
- **Olvasottság** csak a szerveren: a másik fél nem kap „látta” jelzést.
- **Kilépés**: a szerver mindent töröl (sütik, kulcsok, üzenetek, képek).
- Az `rm-socks` csak nyilvános címre csatlakozik: a tablet saját portjait és az otthoni hálózat gépeit nem éri el rajta senki.

## API

Minden a `/<MESSENGER_SECRET>` alatt van:

| Kérés | Mit csinál |
|---|---|
| `GET /state` | Állapot: `logged_out`, `login` (`step`: a következő lépés, `busy`: épp fut), `connecting`, `ready`, `error`; `e2ee`, `history_pin` |
| `POST /login/start`, `POST /login/submit`, `POST /login/cancel` | Jelszavas belépés lépésenként; a submit törzse `{"mező_id": "érték"}` |
| `GET /login/captcha` | A captcha-lépés képe |
| `POST /login/cookies` | Tartalék: belépés facebook.com sütikkel (`c_user`, `xs`, `datr`). Csak az alagúton át használd, ugyanarról a netről, ahol a böngésző van |
| `POST /history/pin` | `{"pin": "123456"}`: a titkosított mentés feloldása |
| `GET /threads` | Az utolsó 60 beszélgetés |
| `GET /thread/<id>` | Egy beszélgetés utolsó 100 üzenete; régebbieket chatenként legfeljebb 10 percenként kér le |
| `POST /thread/<id>/send` | `{"text": "..."}` elküldése |
| `GET /media/<thread>/<üzenet>/<n>` | Az üzenet n. képe szürke JPEG-ként |
| `POST /logout` | Kilépés és minden adat törlése |

## Build (a PC-n)

A VM-en nem fordítunk (1 GB RAM, swap nélkül: a Go fordító lefagyasztja).

```
cd messenger/server
go test .
$env:GOOS="linux"; $env:GOARCH="amd64"; $env:CGO_ENABLED="0"; go build -o rm-messenger .

cd ../tunnel
$env:GOOS="linux"; $env:GOARCH="arm"; $env:GOARM="7"; $env:CGO_ENABLED="0"; $env:GO111MODULE="off"
go build -ldflags "-s -w" -o rm-socks socks.go
```

A `go.mod` `replace` sora a mautrix-meta saját `req` forkja, nélküle nem fordul.

## VM

| Mi | Hol |
|---|---|
| Bináris | `/opt/rm-messenger/rm-messenger` |
| Szolgáltatás | `rm-messenger.service`: DynamicUser, 127.0.0.1:8790, `MemoryMax=200M`, `GOMEMLIMIT=120MiB`, `UMask=0077` |
| Konfig | `/etc/rm-messenger.env` (0600): `MESSENGER_SECRET` (legalább 24 karakter), `MESSENGER_PROXY=socks5h://127.0.0.1:1080` |
| Adatok | `/var/lib/rm-messenger/` (SQLite + képek) |
| Alagút-felhasználó | `rmtunnel`: shell nélkül, csak a `127.0.0.1:1080` visszafelé továbbítását engedi |
| Caddy | `handle_path /messenger/*` → 8790 |

```
scp server/rm-messenger rm-messenger.service YOUR_USER@<VM IP>:
ssh YOUR_USER@<VM IP>
sudo install -D -m 755 rm-messenger /opt/rm-messenger/rm-messenger
sudo install -m 644 rm-messenger.service /etc/systemd/system/
printf 'MESSENGER_SECRET=%s\nMESSENGER_PROXY=socks5h://127.0.0.1:1080\n' "$(openssl rand -hex 24)" | sudo tee /etc/rm-messenger.env >/dev/null
sudo chmod 600 /etc/rm-messenger.env
sudo systemctl daemon-reload && sudo systemctl enable --now rm-messenger
```

Alagút-felhasználó (a tablet kulcsát lásd lent):

```
sudo useradd --system --create-home --home-dir /var/lib/rmtunnel --shell /usr/sbin/nologin rmtunnel
sudo install -d -m 700 -o rmtunnel -g rmtunnel /var/lib/rmtunnel/.ssh
echo 'restrict,port-forwarding,permitlisten="127.0.0.1:1080",command="/bin/false" ssh-ed25519 AAAA... rm-tablet-tunnel' \
  | sudo tee /var/lib/rmtunnel/.ssh/authorized_keys
sudo chown rmtunnel:rmtunnel /var/lib/rmtunnel/.ssh/authorized_keys && sudo chmod 600 /var/lib/rmtunnel/.ssh/authorized_keys
```

Caddyfile, a host blokkjába, a végső `handle` elé:

```
handle_path /messenger/* {
	reverse_proxy 127.0.0.1:8790
}
```

Ellenőrzés: `curl --socks5-hostname 127.0.0.1:1080 https://api.ipify.org` a VM-en az otthoni IP-t írja ki.
Napló: `sudo journalctl -u rm-messenger -n 50`.

## Tablet

Alagút (egyszer):

```
ssh remarkable "mkdir -p /home/root/rm-messenger-tunnel && cd /home/root/rm-messenger-tunnel && dropbearkey -t ed25519 -f id_tunnel && dropbearkey -y -f id_tunnel | grep ^ssh-"
scp tunnel/rm-socks remarkable:/home/root/rm-messenger-tunnel/
```

A kiírt kulcs megy a VM `rmtunnel` felhasználójához. A VM host kulcsát vedd fel a tablet `/home/root/.ssh/known_hosts`
fájljába (`<host> ssh-ed25519 ...`). A `tunnel/rm-messenger-tunnel.service`-ben a `VM_HOST` helyére a VM nevét írd, utána:

```
scp tunnel/rm-socks.service tunnel/rm-messenger-tunnel.service remarkable:/etc/systemd/system/
ssh remarkable "systemctl daemon-reload && systemctl enable --now rm-socks rm-messenger-tunnel"
```

App:

```
python app/build.py https://<host>/messenger/<MESSENGER_SECRET>
scp app/dist/rm-messenger/* remarkable:/home/root/xovi/exthome/appload/rm-messenger/
```

Utána AppLoad *Reload*. Az `app/dist/` a titkos címet tartalmazza, ne oszd meg.

## Ha valami nem megy

| Az app alján | Ok |
|---|---|
| `nem érhető el a szerver` | Nincs wifi, vagy a VM / Caddy nem fut. Ha van mentett adat, azt mutatja („mentett adat: HH:mm”). |
| `Nem sikerült csatlakozni: ... 127.0.0.1:1080 ...` | Az alagút nem él: a tablet aludt, vagy nem fut az `rm-socks` / `rm-messenger-tunnel` (`systemctl status` a tableten). |
| `A Facebook kiléptetett, jelentkezz be újra` | A Meta érvénytelenítette a sessiont (vagy ellenőrzést kér a facebook.com-on). Előbb azt intézd el, utána lépj be újra. |
| `A titkosított chatek nem érhetők el: ...` | Az E2EE kapcsolat hibája, a naplóban a részletek. |
