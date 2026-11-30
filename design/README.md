# Közös design az rM2-appokhoz

Minden saját AppLoad-appunk ugyanúgy néz ki. Az alap a Tinta és a Claude app stílusa, ide gyűjtve és kiegészítve.
Az e-ink miatt minden mozgó pixel szellemképet hagy, ezért a szabályok a nyugodt, egyszeri rajzolást szolgálják.

## Szabályok

- **Csak fekete és fehér.** Nincs szürke szöveg vagy vonal. A kevésbé fontos dolgot kisebb méret jelzi, nem halványabb szín.
  A kiemelés inverz: fekete alapon fehér (kiválasztott gomb, fül, hibasáv).
- **Outfit betű**, három vastagság: Regular, SemiBold, Bold. Az olvasatlan, a kiválasztott és a cím vastagabb.
- **Nincs animáció és nincs sima görgetés.** A hosszú tartalom lapoz (`PageView`, `Pager`), a nyilak egyszerre egy oldalt ugranak.
- **Nagy célfelületek.** A gombok 88 px magasak és kerekek. Egy kártya bárhol megérinthető.
- **Minden képernyő teteje ugyanaz** (`Header`): nagy félkövér cím, alatta a tintacsík, alatta egy állapotsor
  (frissítés ideje, hiba, betöltés). A gombok jobbra fent vannak.
- Széltől 56 px margó, a blokkok között 28 px. A kártyák lekerekítése 28 px, a keretek 3 px vastagok.
- Magyar feliratok, rövid igék: Frissítés, Vissza, Bezár, Következő cikk.
- **Offline is mutat valamit.** Nyitáskor azonnal a legutóbb letöltött adat látszik, a frissítés csak lecseréli.
  Ha nincs net, az állapotsor mondja meg: „Hiba: … · mentett adat: 07:12”. Háttérprogram nélküli appban erre
  a `Cache.js` való (a Hírek saját adatbázist használ), a Claude és a Tinta Go-háttérprogramja maga ment.
- Mértékegység a tablet valódi pixele (1404 × 1872), a manifestben `"supportsScaling": false`.

## Elemek (`ui/`)

| Fájl | Mire |
|---|---|
| `Theme.js` | színek, méretek, betű egy helyen: `import "Theme.js" as Theme` |
| `AppWindow.qml` | az app gyökere: fehér lap, betűk betöltése, AppLoad `close`/`unloading` |
| `Header.qml` | cím + tintacsík + állapotsor, a beletett `PillButton`-ok jobbra fent |
| `PillButton.qml` | kerek gomb; `selected` = inverz (fülnek is) |
| `Card.qml` | lekerekített, keretes, érinthető blokk (listasor) |
| `Pager.qml` | lista, lapokra bontva, ‹ › gombokkal |
| `PageView.qml` | hosszú szöveg lapozva, alul balra saját gombokkal (`toolbar`) |
| `Label.qml` | szöveg Outfit betűvel, alapból 32 px |
| `InkStroke.qml` | a fejléc tintacsíkja |
| `Keyboard.qml` | saját billentyűzet (Tinta belépés, Claude) |
| `Cache.js` | az utoljára letöltött adat mentése a tabletre: `Cache.save("app/kulcs", adat)`, `Cache.load(...)`. Egy ini fájl (`~/.local/share/rm2-apps/cache.ini`, QtCore Settings), amit az `AppWindow` köt be. LocalStorage nem jó: a tablet Qt-jában nincs SQLite. |

## Használat

- **Háttérprogram nélküli app** (Hírek, Időjárás, Levelek): a `build.py` a `design/appbuild.py`-t hívja, ami a `design/ui`
  minden fájlját az app `ui/` mappája mellé teszi a `resources.rcc`-ben. Így a `main.qml` import nélkül látja őket.
- **Go-háttérprogramos app** (Claude, Tinta): az `application.qrc` aliasszal hivatkozik rájuk:
  `<file alias="ui/Label.qml">../design/ui/Label.qml</file>`.
- **Előnézet tablet nélkül:** `python design/preview.py <app>/app/dist/<mappa> <kimenet> list=5`
  PNG-t ment a tablet méretében, valódi hálózattal.

Ha egy elem változik, minden app újraépítendő, és fel kell tenni a tabletre.
