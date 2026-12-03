# rm-mail – Gmail a reMarkable 2-n

Két rész:

- **VM (`<host>`)**: a `rm-mail` szolgáltatás IMAP-pal olvassa a Gmail fiókokat. Csak olvas, BODY.PEEK-kel, így semmit nem jelöl olvasottnak. Az eredményt JSON-ként adja a `https://<host>/mail/<MAIL_SECRET>/...` címen.
  - `/inbox`: fiókonként az utolsó 30 levél, a legújabb elöl. Ha egy fiók IMAP-ja épp nem megy, a szerver a legutóbbi jó listáját adja a hiba mellé.
  - `/msg/<fiók>/<uid>`: egy levél sima szövegként, a HTML-ből kinyert szöveggel
- **Tablet**: a „Levelek” nevű AppLoad app (xovi). Tiszta QML, backend nélkül, és csak ezt a JSON-t kéri le.

## VM

| Mi | Hol |
|---|---|
| Kód | `/opt/rm-mail/mail_server.py` (csak a standard könyvtárat használja) |
| Szolgáltatás | `rm-mail.service`: DynamicUser, 127.0.0.1:8789, max 128 MB |
| Konfig | `/etc/rm-mail.env` (`MAIL_SECRET`, `MAIL_ACCOUNTS`, opcionálisan `MAIL_PUSH_TOKEN`, `MAIL_LIMIT`, `MAIL_CACHE_S`, `MAIL_STALE_S`) |
| Caddy | `handle_path /mail/*` → 8789 |

Gmail fiókok beállítása. Mindkét fióknál kell a kétlépcsős azonosítás, utána app jelszót itt lehet kérni: https://myaccount.google.com/apppasswords

```
ssh <VM felhasználó>@<VM IP>
sudo nano /etc/rm-mail.env
#   MAIL_ACCOUNTS=elso@gmail.com:abcd efgh ijkl mnop,masodik@gmail.com:qrst uvwx yzab cdef
sudo systemctl enable --now rm-mail
curl -s https://<host>/mail/$(sudo grep ^MAIL_SECRET= /etc/rm-mail.env | cut -d= -f2)/inbox | head -c 400
```

Frissítés: másold a `mail_server.py`-t a `/opt/rm-mail/` mappába, utána `sudo systemctl restart rm-mail`.

Teszt gépen, hálózat nélkül: `cd mail && python3 -m unittest test_mail_server`.

### Iskolai (Workspace) fiók IMAP nélkül: Apps Script

Ha egy fióknál nincs IMAP vagy app jelszó, a fiók maga küldi fel a leveleit 5 percenként.

1. A VM-en a `/etc/rm-mail.env`-be: `MAIL_PUSH_TOKEN=` és egy legalább 24 karakteres véletlen szöveg (`openssl rand -hex 24`), utána `sudo systemctl restart rm-mail`.
2. Abban a fiókban nyisd meg a https://script.google.com oldalt, új projekt, és másold be az `apps-script/Code.gs` tartalmát.
3. A `@PUSH_URL@` helyére: `https://<host>/mail/push/<MAIL_PUSH_TOKEN>/<név>`, ahol a `<név>` kisbetűs azonosító, pl. `suli`.
4. Futtasd egyszer a `setup` függvényt, és engedélyezd a hozzáférést. Ez beállítja az 5 perces frissítést.

Ha egy feltöltött fiók 30 percnél régebbi (`MAIL_STALE_S`), a tablet fejlécében, az állapotsorban figyelmeztetés jelenik meg.

Egy feltöltött fiók addig marad a listában, amíg a VM-en a `/var/lib/rm-mail/<név>.json` fájlt nem törlöd (utána `sudo systemctl restart rm-mail`).

## Ha nem jön be egy levél sem

A fejléc állapotsora (a cím alatt) mutatja a hibát. Ha a szerver nem érhető el, a legutóbb letöltött levelek maradnak a képernyőn.

| Üzenet | Ok |
|---|---|
| `nem érhető el a szerver` | A tablet nem éri el a VM-et: nincs wifi, rossz cím, vagy HTTPS-hiba. Próbáld ki a címet gépről `curl`-lel. |
| `szerverhiba: ...` | A szolgáltatás hibát dobott: `sudo journalctl -u rm-mail -n 50` |
| `<fiók>: ...` | Az adott fiók IMAP-belépése nem sikerült, pl. rossz app jelszó. A többi fiók levelei ettől még látszanak. |
| `Nincs levél a beérkezettek között` | A szerver válaszolt, de nincs `MAIL_ACCOUNTS` és feltöltött fiók sem, vagy üres a postafiók. |

## Tablet

Szükséges hozzá: xovi + qt-resource-rebuilder + AppLoad (https://github.com/asivery/rm-xovi-extensions, rM2-re az arm32 build).

1. App build: `python app/build.py https://<host>/mail/<MAIL_SECRET>`. Ehhez PySide6 kell, mert abban van az `rcc`.
2. Másolás: `scp -r app/dist/rm-mail root@10.11.99.1:/home/root/xovi/exthome/appload/`
3. A tableten: `systemctl restart xochitl`, ha xovi alatt fut, akkor `xovi/start`. Utána az AppLoad menüben megjelenik a „Levelek”.

A listában a fiókok fülekkel szűrhetők (ha több van), a „Csak olvasatlan” gomb pedig csak az olvasatlanokat mutatja. Az app semmit nem jelöl olvasottnak.

A xovi újraindítás után nem indul el magától. A gyorsindításhoz a xovi-tripletap használható. OS-frissítés után a `xovi/rebuild_hashtable` parancsot újra le kell futtatni.

`app/dist/` a titkos URL-t tartalmazza, ne oszd meg.
