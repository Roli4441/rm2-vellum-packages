# gmail-reader (régi)

Python-szkript, ami IMAP-pal letölti az utolsó 30 levelet, és Gmail-szerű statikus HTML-t készít belőle,
amit a NetSurf helyi fájlként megnyit. **Elavult:** helyette a [`mail/`](../../mail/README.md) app ajánlott
(szerveroldali IMAP + AppLoad-app, a jelszó nincs a tableten).

## Használat a tableten

1. Gmailben kell a kétlépcsős azonosítás, utána app jelszó: https://myaccount.google.com/apppasswords
2. Konfig a tableten, `~/.config/gmail-reader.conf` (chmod 600, soha ne commitold):

   ```ini
   [gmail]
   email = yourname@gmail.com
   app_password = xxxx-xxxx-xxxx-xxxx
   ```

3. Másold fel és futtasd:

   ```sh
   scp gmail-reader.py remarkable:/home/root/
   ssh remarkable python3 /home/root/gmail-reader.py
   ```

4. NetSurfben: `file:///home/root/gmail/inbox.html`

Build nem kell, Python 3 kell a tableten (pl. a Debian chrootból vagy Entware-ből).
