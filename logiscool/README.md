# Logiscool – tananyag és órarend a reMarkable 2-n

AppLoad app (xovi), backend nélkül. A tablet maga beszél a Logiscoollal.

- **Órarend**: a trainer saját naptár-feedje (dashboard.logiscool.com ICS), a következő 3 hét. Egy órára bökve megnyílik annak az órának az óravázlata.
- **Tananyag**: a MyLogiscool tananyaga (api.prod.scoolcode.com): tananyag › tantárgy › kurzus › óra › óravázlat (lépések, perc, szöveg, képek, kód).
- **Belépés** a tableten, saját billentyűzettel, a MyLogiscool felhasználónévvel és jelszóval (oauth.scoolcode.com). Ha a „Jelszó megjegyzése” be van pipálva, a jelszó a tableten marad (`/home/root/.config/logiscool-app.ini`), és lejárt tokennél az app magától újra belép. Kilépéskor a jelszó törlődik.

## Build és telepítés

```
python app/build.py https://dashboard.logiscool.com/d/calendar/<...>   # ICS nélkül csak Tananyag fül
scp -r app/dist/logiscool remarkable:/home/root/xovi/exthome/appload/
```
AppLoad menüben „Reload”. Az `app/dist/` a titkos naptár-URL-t tartalmazza, ne commitold.

## Teszt

`cd app && node test_logiscool.js [ICS_URL]`
