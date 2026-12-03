# Hírek – Telex és 444 a reMarkable 2-n

AppLoad app, ami a Telex és a 444 RSS-feedjét mutatja, olvasható cikknézettel. Offline is működik.

- A tablet maga tölti le a feedeket. Szerver nem kell hozzá.
- A cikkek szövegét is letölti: a 444-ét a feedből, a Telexét a cikkoldalról (`app/ui/feeds.js`).
- Fülek: Mind, Olvasatlan, Telex, 444. A fejlécben látszik, hány olvasatlan van, a „Mind olvasott” gomb az éppen nézett fül cikkeit jelöli meg.
- Mindent a tabletre ment (a közös `design/ui/Cache.js`-sel, `app/ui/store.js`), 14 napig. Wifi nélkül is olvasható.
- Nyitáskor, a Frissítés gombra és nyitva hagyva félóránként frissít.

## Build és telepítés

1. `python app/build.py` (PySide6 kell hozzá)
2. `scp -r app/dist/hirek remarkable:/home/root/xovi/exthome/appload/`
3. Az AppLoad menüben a „Reload” után megjelenik a „Hírek”.

## Teszt

`cd app && node test_feeds.js` letölti az élő feedeket és egy-egy cikket, és ellenőrzi, hogy a feldolgozó
megtalálja-e a szöveget. Ha a Telex vagy a 444 átírja az oldalát, ez jelzi először.
Új forrás: `feeds.js` `SOURCES` és, ha a feed nem adja a teljes szöveget, `PAGES`.
