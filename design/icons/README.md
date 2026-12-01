# Ikonok

Minden saját AppLoad-appunk ikonja innen jön, hogy egy készletet alkossanak.

- Fekete, lekerekített csempe (240 px, 56 px-es sarok), rajta fehér jel. Csak fekete és fehér, mint a többi design.
- 14 px-es vonal, kerek vég és sarok. A jel kb. 150 px-es dobozban, középen.
- Ha egy fehér alak egy másik elé kerül, fekete rés választja el (`knock()`).

## Új ikon vagy módosítás

1. Rajzold meg a jelet az `icons.py` `GLYPHS` szótárában (256-os koordinátákban).
2. `python design/icons/icons.py` → `svg/<app>.svg`
3. `node design/icons/render.js` → `png/<app>.png` (Playwright kell), majd szürkeárnyalatosra mentve.
4. Másold az app `icon.png`-jának helyére, és tedd fel a tabletre (`/home/root/xovi/exthome/appload/<app>/icon.png`), utána AppLoad „Reload”.

| App | Fájl | Tablet mappa |
|---|---|---|
| Claude | claude.png | claude |
| Tinta | tinta.png | tinta |
| Levelek | levelek.png | rm-mail |
| Hírek | hirek.png | hirek |
| Időjárás | idojaras.png | idokep |
| Logiscool | logiscool.png | logiscool |
| Messenger | messenger.png | rm-messenger |
| Chromium | chromium.png | chromium |
| Discord | discord.png | rm-discord |
| Naptár | naptar.png | nextcloud-calendar |
