# Tinta reMarkable 2-re

Közös munka. Eszköz: reMarkable 2.

## Állapot

Az alap kész, de **igazi tableten és igazi AppLoadban még nem futott**. A kódolást Claude végezte.

| Rész | Állapot |
|---|---|
| Go háttérprogram (token, adatlekérés, helyi mentés) | kész, tesztek zöldek |
| AppLoad-protokoll | az AppLoad forrása alapján kész, helyi AppLoad-pótlóval végigpróbálva |
| QML-felület Tinta-stílusban (Ma, Órarend, Jegyek, Teendők, belépés) | kész, kamu adatokkal gépen kirajzolva, e-inken még nem látta senki |
| Belépés a tableten (iskola, felhasználónév, jelszó, saját billentyűzet) | kész, a mini kamuval végigpróbálva |
| ARMv7-es fordítás | megvan, tableten nem próbált |
| Valódi KRÉTA-belépés | a KRÉTA belépőoldalának mezőneveit a tulajdonossal kell kipróbálni |
| Vellum-csomag | nincs |

## Következő lépések

1. Ellenőrizd, hogy a tablet firmware-éhez van-e AppLoad + XOVI. Frissíteni ne frissítsd addig, amíg ez nem biztos.
2. Csináld végig az „Első próba a tableten” részt a mini kamuval, és javítsd, ami ott kiderül.
3. Próbáld ki a belépést a tablet billentyűzetén, mini kamuval.
4. Készíts Vellum-csomagot.
5. A valódi KRÉTA-próba a tulajdonossal egyeztetve jön, a fő Tintába pedig csak a kérésére kerül kód.

## Mi kell hozzá

- Tablet: Go 1.24 vagy újabb, Qt `rcc` (Qt 6), `make`
- Mini kamu: Python 3.9 vagy újabb, csak a standard könyvtár
- Gépi előnézet: Qt 6 `qml6`, vagy ha az nincs, Python `PySide6` (Windowson ez a könnyebb)

## Próba tablet nélkül

```
python3 -u dev/mini-kamu/server.py   # külön terminálban, csak kitalált adatok
make test
make preview                         # dev/preview/shots/
```

A `STATE=fájl.json make preview` a szerver nélkül, egy mentett állapotból rajzol. A belépőoldal a `login.png`.

A mini kamu belépése: iskola `teszt`, felhasználónév `diak`, jelszó `kamu`.

## Első próba a tableten

Először nézd meg, hogy a firmware-hez van-e AppLoad + XOVI. A tablet USB-n `10.11.99.1`.

```
make rm
scp -r dist/tinta root@10.11.99.1:/home/root/xovi/exthome/appload/
ssh -R 8765:127.0.0.1:8765 root@10.11.99.1        # a mini kamu elérhető a tabletről
/home/root/xovi/exthome/appload/tinta/backend/entry dev-fake http://127.0.0.1:8765
```

Utána az AppLoadból indítsd a Tintát, és lépj be a mini kamu adataival (`teszt` / `diak` / `kamu`). A kitalált
adatoknak kell megjelenniük. A valódi KRÉTA-ra az `entry dev-fake off` állítja vissza. Ezt kell megnézni:

- [ ] Elindul-e, és megjönnek-e az adatok
- [ ] Olvasható-e a betűméret, nem szellemképes-e a fülváltás
- [ ] Bezáráskor leáll-e a háttérprogram (`terminate()`)
- [ ] Kényelmes-e a saját billentyűzet tollal és ujjal, nem szellemképes-e gépelés közben
- [ ] Van-e a tableten CA-tanúsítvány a HTTPS-hez (a valódi KRÉTA-hoz kell)

## Kijelentkezés

A logóra koppintva nyílik a Fiók oldal, ott van a *Kijelentkezés* gomb, a megerősítő gomb pedig a képernyő
másik oldalán. A kijelentkezés azonnal törli a belépést és a mentett adatokat, és megpróbálja a szerveren is
érvényteleníteni a tokent. Net nélkül is törli a helyi adatokat.

## Betűtípus

A felület Outfit betűt használ, a `ui/fonts/` mappában, SIL OFL licenccel (`ui/fonts/OFL.txt`).

## Ami a valódi KRÉTA-hoz még hiányzik

- A belépés a KRÉTA webes belépőoldalát tölti ki (`backend/login.go`). A mezőnevek (`UserName`, `Password`,
  `InstituteCode`, `__RequestVerificationToken`) a hivatalos oldal szerint készültek, éles fiókkal nincs kipróbálva.
  Ha a KRÉTA captchát kér vagy átírja az oldalt, a belépés „Hibás iskola, felhasználónév vagy jelszó” hibát ad.
- Az A/B hét és az órarend valódi adatokon nincs kipróbálva a tableten.

## Hogyan épül fel

- **AppLoad** (https://github.com/asivery/rm-appload): XOVI-bővítmény, ezzel lehet
  saját appot futtatni a tableten.
  - Felület: **QML** (a Tinta Flutteres felülete nem vihető át, ez külön készült)
  - Mellé lehet egy **háttérprogram** (backend), ami futva maradhat
  - Mappa: `manifest.json`, `icon.png`, `resources.rcc`, opcionális backend
- **Vellum** (https://github.com/vellum-dev/vellum): Alpine `apk`-alapú csomagkezelő
  reMarkable-re, ismeri az rM2-t. A kész appot Vellum-csomagként adjuk ki, ez még nincs meg.

## Javasolt felosztás

- **Backend:** KRÉTA-hívások, token frissítése, gyorsítótár (offline is mutasson
  valamit). Nyelv: Go, mert egyetlen statikus fájl lesz belőle, és könnyű ARMv7-re fordítani.
- **QML-felület:** e-inkre szabva: fekete-fehér, nagy betűk, kevés animáció
  (az e-ink lassan frissül), lapozás görgetés helyett.

## Belépés: a tableten, felhasználónévvel és jelszóval

Döntés (2026-11-08): a telefonos párosítás helyett a tablet maga lép be, telefon nem kell hozzá. (A párosítás
és a `phone/` app a git-történetben megvan.)

1. **Tablet:** a belépőoldalon megadod az iskolát, a felhasználónevet és a jelszót, a képernyőn lévő saját
   billentyűzettel.
   - **Iskola:** a KRÉTA-cím eleje, pl. `pelda-gimi` a `pelda-gimi.e-kreta.hu`-ból. Az OM-azonosító nem jó, mert
     egy OM alatt több iskola is lehet, a KRÉTA-cím viszont iskolánként külön van. A teljes cím is beírható.
2. **Háttérprogram:** úgy lép be, mint a hivatalos app böngészője: megnyitja a KRÉTA belépőoldalát, kitölti, és a
   visszakapott kódot PKCE-vel tokenre cseréli. Csak diákfiókot fogad el.
3. **Mentés:** csak a refresh token marad meg (0600-as fájlban), a jelszót semmi nem menti és nem írja logba.
   A tablet saját belépést kap, így a telefonos KRÉTA-app belépve marad.
4. Lejárt belépésnél a régi adatok a képernyőn maradnak, amíg újra be nem lépsz.

## Első kör (MVP) – csak olvasás

Megvan belépés, órarend (A/B hét, a következő hét is, az órák sorában jelzés a házira és a dolgozatra, az órára koppintva téma, házi és számonkérés), tanév rendje (közelgő szünetek), jegyek és átlagok (tantárgyanként minden jegy részletesen, átlagszámolóval), házi feladatok,
számonkérések, mulasztások és késések, kézi frissítés és a kijelentkezés. A belépés és a jegyek a tableten is futnak.

Később: feljegyzések, üzenetek olvasása, faliújság. Szülői fiók nem lesz, ez csak diákoknak készül, és nincs beállítások oldal.

## Biztonság

- Az rM2-n gyakran nyitva van az SSH (root jelszó a beállításokban). A tokent
  tartalmazó fájl csak root által olvasható legyen, és ne kerüljön a felhőbe
  szinkronizált mappába.
- Token soha ne menjen logba.

## Nyitott kérdések

- Mikor megy a kód a fő repóba, és milyen formában? (most privát repó)
- Melyik firmware-verzió van a tableten? (az AppLoad/XOVI firmware-függő)
- Hogyan viselkedik a felület valódi e-inken? (betűméret, vonalvastagság, szellemkép)
