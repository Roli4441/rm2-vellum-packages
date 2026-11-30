# Logiscool – tananyag és órarend a reMarkable 2-n

AppLoad app (xovi), backend nélkül. A tablet maga beszél a Logiscoollal. A kinézet a közös `design/` (lásd `design/README.md`).

- **Órarend**: a trainer saját naptár-feedje (dashboard.logiscool.com ICS), a következő 3 hét. Egy órára bökve megnyílik annak az órának az óravázlata.
- **Tananyag**: a MyLogiscool tananyaga (api.prod.scoolcode.com): tananyag › tantárgy › kurzus › óra › óravázlat (lépések, perc, szöveg, képek, kód).
- **Belépés** a tableten, saját billentyűzettel, a MyLogiscool felhasználónévvel és jelszóval (oauth.scoolcode.com). Ha a „Jelszó megjegyzése” be van pipálva, a jelszó a tableten marad (`/home/root/.config/logiscool-app.ini`), és lejárt tokennél az app magától újra belép. Kilépéskor a jelszó törlődik.
- **Mentett adatok:** a közös `design/ui/Cache.js`-sel. Az órarend, a tananyaglista, az óralisták és a megnyitott óravázlatok (a legutóbbi 80) elmentődnek. Nyitáskor azonnal ezek látszanak, a frissítés csak lecseréli őket. Net nélkül az állapotsor: „Hiba: … · mentett adat: 07:12”. Az órarend letöltésekor a következő hét óráinak vázlatát is előre letölti, ha be vagy lépve.

## Build és telepítés

```
python app/build.py https://dashboard.logiscool.com/d/calendar/<...>   # ICS nélkül csak Tananyag fül; a ../design/appbuild.py-t használja
scp -r app/dist/logiscool remarkable:/home/root/xovi/exthome/appload/
```
AppLoad menüben „Reload”. Az `app/dist/` a titkos naptár-URL-t tartalmazza, ne commitold.

## Teszt

- `cd app && node test_logiscool.js [ICS_URL]`: az ICS-, óravázlat- és tananyagfeldolgozó.
- `cd app && python dev/run_test.py`: a valódi `ui/main.qml` egy kamu Logiscool-szerver (`dev/mock_logiscool.py`) ellen, PySide6-tal. Végigmegy a belépésen (rossz jelszó is), az órarendből nyitott órán, a lejárt token utáni csendes újrabelépésen és a net nélküli mentett adatokon.

Fontos: `XMLHttpRequest.abort()` az `onreadystatechange`-en belülről összeomlasztja a Qt-t, a tableten így az egész xochitl újraindul. Ezt a `request()` elkerüli.
