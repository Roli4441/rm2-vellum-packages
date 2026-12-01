# Claude reMarkable 2-re

AppLoad-app, amivel a tableten lehet Claude-dal beszélni a saját claude.ai fiókkal.

- claude.ai beszélgetések listája, olvasása, folytatása, új beszélgetés (projekt és modell választható)
- írás tollal (képként megy el) vagy a képernyő-billentyűzettel
- PDF küldése a reMarkable könyvtárából, Claude által készített PDF mentése a könyvtárba
- egy válasz mentése PDF-ként a könyvtárba
- Claude Code munkamenetek (claude.ai/code): új munkamenet indítása repóval, környezettel, modellel

A claude.ai-hoz nincs nyilvános API: az app a webes felület belső hívásait használja a `sessionKey` sütivel.
Ez bármikor elromolhat. A terv és a hívások leírása: [docs/superpowers/specs](docs/superpowers/specs/).

## Felépítés

| Rész | Hol |
|---|---|
| Go háttérprogram (claude.ai hívások, könyvtár, PDF) | `backend/` |
| QML-felület (a közös `design/` elemeivel) | `ui/`, `application.qrc` |
| Vellum-csomag készítése és telepítése | `vellum/install.sh` |
| Gépi előnézet kamu adatokkal | `dev/` |

Szerveroldali része nincs, a tablet közvetlenül a claude.ai-t hívja.

## Build (a PC-n)

Kell: Go 1.24+, és Qt `rcc` (Qt 6, vagy a PySide6 `rcc`/`pyside6-rcc`).

```sh
make test          # Go tesztek
./build.sh         # ARMv7 build -> dist/claude/
```

Windowson (Git Bash) a PySide6 rcc-jét add meg: `RCC=.../PySide6/rcc.exe ./build.sh`.

## Telepítés a tabletre

Az `ssh remarkable` hosztnévvel (a `~/.ssh/config`-ban a tablet):

```sh
./vellum/install.sh        # Vellum-csomagként (vellum del claude-remarkable törli)
# vagy kézzel:
scp -r dist/claude remarkable:/home/root/xovi/exthome/appload/
```

Utána az AppLoadban nyomj *Reload*-ot.

## Belépés

1. A gépen nyisd meg a claude.ai-t, és lépj be.
2. F12 → Application → Cookies → claude.ai: másold ki a `sessionKey` értékét.
3. `ssh remarkable /home/root/xovi/exthome/appload/claude/backend/entry set-key`, illeszd be, Enter.

A kulcs a tableten marad (`/home/root/.config/claude-remarkable/session`, 0600), soha ne commitold.
Ha lejár, az app „Lejárt a belépés” üzenetet ad: ismételd meg a fenti lépéseket.

## Hasznos parancsok a tableten

```
entry selftest [send]          minden hívás kipróbálása
entry inspect <conversation>   egy beszélgetés szerkezete (szöveg nélkül)
entry dev-fake <url>|off       kamu claude.ai-ra állítás
```

## Megjegyzés

Kilépéskor a QML ne hívja az `endpoint.terminate()`-et: ez versenyhelyzetben összeomlasztotta a xochitlt.
