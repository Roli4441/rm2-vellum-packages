# rm-mail – Gmail a reMarkable 2-n

Két rész:

- **VM (`<host>`)**: a `rm-mail` szolgáltatás IMAP-pal olvassa a Gmail fiókokat. Csak olvas, BODY.PEEK-kel, így semmit nem jelöl olvasottnak. Az eredményt JSON-ként adja a `https://<host>/mail/<MAIL_SECRET>/...` címen.
  - `/inbox`: az összes fiók utolsó 30 levele, a legújabb elöl
  - `/msg/<fiók>/<uid>`: egy levél sima szövegként, a HTML-ből kinyert szöveggel
- **Tablet**: a „Levelek” nevű AppLoad app (xovi). Tiszta QML, backend nélkül, és csak ezt a JSON-t kéri le.

## VM

| Mi | Hol |
|---|---|
| Kód | `/opt/rm-mail/mail_server.py` (csak a standard könyvtárat használja) |
| Szolgáltatás | `rm-mail.service`: DynamicUser, 127.0.0.1:8789, max 128 MB |
| Konfig | `/etc/rm-mail.env` (`MAIL_SECRET`, `MAIL_ACCOUNTS`, opcionálisan `MAIL_LIMIT`, `MAIL_CACHE_S`) |
| Caddy | `handle_path /mail/*` → 8789 |

Gmail fiókok beállítása. Mindkét fióknál kell a kétlépcsős azonosítás, utána app jelszót itt lehet kérni: https://myaccount.google.com/apppasswords

```
ssh -i ~/.ssh/szbi_gcp szbi@34.138.28.151
sudo nano /etc/rm-mail.env
#   MAIL_ACCOUNTS=elso@gmail.com:abcd efgh ijkl mnop,masodik@gmail.com:qrst uvwx yzab cdef
sudo systemctl enable --now rm-mail
curl -s https://<host>/mail/$(sudo grep ^MAIL_SECRET= /etc/rm-mail.env | cut -d= -f2)/inbox | head -c 400
```

Frissítés: másold a `mail_server.py`-t a `/opt/rm-mail/` mappába, utána `sudo systemctl restart rm-mail`.

## Tablet

Szükséges hozzá: xovi + qt-resource-rebuilder + AppLoad (https://github.com/asivery/rm-xovi-extensions, rM2-re az arm32 build).

1. App build: `python app/build.py https://<host>/mail/<MAIL_SECRET>`. Ehhez PySide6 kell, mert abban van az `rcc`.
2. Másolás: `scp -r app/dist/rm-mail root@10.11.99.1:/home/root/xovi/exthome/appload/`
3. A tableten: `systemctl restart xochitl`, ha xovi alatt fut, akkor `xovi/start`. Utána az AppLoad menüben megjelenik a „Levelek”.

A xovi újraindítás után nem indul el magától. A gyorsindításhoz a xovi-tripletap használható. OS-frissítés után a `xovi/rebuild_hashtable` parancsot újra le kell futtatni.

`app/dist/` a titkos URL-t tartalmazza, ne oszd meg.
