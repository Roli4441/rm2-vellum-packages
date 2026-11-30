# Tinta reMarkable 2-re

Nem hivatalos KRÉTA-kliens rM2-re: AppLoad-app (QML felület + Go háttérprogram). A terv és a döntések a
`README.md`-ben vannak, azt olvasd el először.

A teendők sorrendje a README „Következő lépések” részében van. Válaszolj magyarul, közérthetően.

## Szabályok

- A refresh token belépés egy iskolai fiókba: soha ne kerüljön logba, hibaüzenetbe vagy commitba.
- Valódi KRÉTA-fiókkal csak a tulajdonos kifejezett kérésére tesztelünk, addig a mini kamuval.
- A jelszó csak a belépés idejére él: soha ne mentsd, és ne kerüljön logba vagy hibaüzenetbe.
- Az upstream AppLoad nem fogad AI-val írt kódot: oda nem küldünk PR-t, hibát issue-ként jelzünk.
- Személyneveket ne írj a repóba, a commitokba sem.
- A repó privát. Nyilvánossá tétel vagy a fő Tinta-repóba tolás csak a tulajdonos kérésére.

## Parancsok

- `make test`: Go-tesztek
- `make rm`: tabletes csomag a `dist/tinta/` mappába (ARMv7, statikus)
- `make preview`: az összes képernyő PNG-ben, tablet nélkül (`dev/preview/shots/`); kell hozzá a `dev/mini-kamu/server.py`

## Felépítés

- `backend/appload.go`: AppLoad-protokoll (`SOCK_SEQPACKET`, a fejléc és a tartalom külön csomag)
- `backend/kreta.go`: HTTP, token frissítése, a KRÉTA címei (`dev-fake` a mini kamura állítja)
- `backend/login.go`: belépés felhasználónévvel és jelszóval (a KRÉTA belépőoldala + PKCE)
- `backend/view.go`: nyers KRÉTA-adat → a felületnek szánt JSON, budapesti időben
- `backend/app.go`: belépés, szinkron, helyi mentés; a 100-as üzenetben a teljes állapot
- `dev/mini-kamu/`: kitalált adatok, csak azok a hívások, amiket az app használ
- `ui/`: QML. A Tinta stílusa e-inkre: Outfit, tintacsík, lekerekített kártyák. Fekete-fehér, nincs animáció,
  görgetés helyett lapozás (`Pager.qml`). Gépeléshez saját billentyűzet (`Keyboard.qml`).
  Csak `QtQuick`, a `QtQuick.Controls` megléte a tableten nincs ellenőrizve. A `resources.rcc` régi Qt-hez is
  olvasható formátumban készül (`--format-version 2`, zlib), ezen ne változtass, amíg a tablet Qt-verziója nem biztos.
- `dev/preview/`: az AppLoad QML-modul helyettesítője a gépi előnézethez
