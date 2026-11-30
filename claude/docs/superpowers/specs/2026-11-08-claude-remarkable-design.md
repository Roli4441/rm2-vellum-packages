# Claude reMarkable 2-re – terv

Dátum: 2026-11-08. Eszköz: reMarkable 2, firmware 3.29.1, XOVI + AppLoad, Qt 6.10.3.

## Cél

AppLoad-app, amivel a tableten lehet Claude-dal beszélni a tulajdonos claude.ai fiókjával:

- a claude.ai előzmények olvasása és folytatása, új beszélgetés indítása;
- írás kézírással (képként megy el) vagy a képernyő-billentyűzettel;
- Claude által készített PDF mentése a reMarkable könyvtárába;
- egy Claude-válasz mentése PDF-ként a könyvtárba;
- a könyvtárban lévő PDF elküldése Claude-nak.

Nem cél: ágak közötti váltás, modellválasztás, projektek, beállítások oldal, jegyzetfüzetek (`.rm`) küldése.

## Vállalt kockázat

A claude.ai-hoz nincs nyilvános API. Az app a webes felület belső hívásait használja a `sessionKey` sütivel.
Ez bármikor elromolhat, és a felhasználási feltételek az automatizált hozzáférést tiltják, így a fiók
felfüggesztése is előfordulhat. A tulajdonos ezt 2026-11-08-án vállalta.

## Próba (2026-11-08, Go-ból, Windowsról)

Minden hívás átment, a Cloudflare nem blokkolja a Go-klienst:

| Hívás | Cím |
|---|---|
| Szervezetek | `GET /api/organizations` (a `chat` képességű kell) |
| Beszélgetések | `GET /api/organizations/{org}/chat_conversations?limit=N` |
| Egy beszélgetés | `GET /api/organizations/{org}/chat_conversations/{conv}?tree=True&rendering_mode=messages&render_all_tools=true` |
| Új beszélgetés | `POST /api/organizations/{org}/chat_conversations` `{uuid, name}` |
| Küldés | `POST …/chat_conversations/{conv}/completion` `{prompt, timezone, attachments, files, rendering_mode, parent_message_uuid}`, SSE, `content_block_delta` |
| Törlés | `DELETE …/chat_conversations/{conv}` |
| Feltöltés | `POST /api/{org}/upload`, multipart `file` → `file_uuid` (PNG és PDF is) |
| Claude fájlja | a `SendUserFile` `tool_result` blokk `file_deliveries[].path` mezője → `GET /api/organizations/{org}/conversations/{conv}/wiggle/download-file?path=<urlencoded>` |

Kérésfejlécek: `Cookie: sessionKey=…`, böngészős `User-Agent`, `anthropic-client-platform: web_claude_ai`.

Egy beszélgetés üzenetei: `text`, `thinking`, `tool_use`, `tool_result` blokkok. A `parent_message_uuid` a
folytatáshoz nincs még kipróbálva meglévő beszélgetésen, ezt a megvalósítás elején kell ellenőrizni.

## Felépítés

Új privát repó (`claude-remarkable`), a `tinta-remarkable` mintájára. Átvett részek: AppLoad-protokoll
(`appload.go`), `Keyboard.qml`, `Pager.qml`, a Tinta e-inkes stílusa és betűje, Makefile, gépi előnézet.
Csak `QtQuick`, `QtQuick.Controls` nincs. A `resources.rcc` a Tintával azonos formátumban készül.

### Go háttérprogram

- `claudeai.go`: a claude.ai hívásai. Csak ez függ a belső felülettől; később a VPS-es közvetítőre ez cserélhető.
- `library.go`: a xochitl könyvtár (`/home/root/.local/share/remarkable/xochitl`): PDF-ek listája (`visibleName` a
  `.metadata`-ból), új PDF beírása `<uuid>.pdf`, `.metadata`, `.content` fájlokkal.
- `pdf.go`: egy válasz PDF-be, tiszta Go-könyvtárral, Outfit betűvel, magyar ékezetekkel. A markdown
  alapjai (címek, listák, félkövér, kód) megjelennek, a LaTeX sima szövegként marad.
- `app.go`: összeköti a fentieket a felülettel; a Tintához hasonlóan egy üzenet viszi a teljes állapotot.
- `store.go`: helyi mentés (beszélgetéslista, megnyitott beszélgetések, piszkozat).

### QML-felület

1. **Beszélgetések**: a claude.ai előzmények lapozva, *Új beszélgetés* gomb.
2. **Beszélgetés**: üzenetek lapozva; a stream kb. másodpercenként frissül. Gondolkodás és eszközhívás
   összecsukva. Válasz mellett *Mentés PDF-be*, Claude fájlja mellett *Mentés a könyvtárba*.
3. **Írás**: alapból írófelület tollal (PNG-ként megy el), gombbal billentyűzet. Innen csatolható PDF a könyvtárból.

### Belépés

A `sessionKey` a gépről kerül a tabletre, a `/home/root/.config/claude-remarkable/session` fájlba (0600), a
felhőbe szinkronizált mappán kívül. Belépőképernyő nincs, a README írja le a lépéseket.

## Adatfolyam

- **Indítás:** a helyi mentés azonnal megjelenik, a lista a háttérben frissül.
- **Megnyitás:** a mentett változat, majd a friss. Az aktuális ág látszik (várhatóan a `current_leaf_message_uuid` mező alapján, a megvalósítás elején ellenőrizni).
- **Küldés:** kézírás PNG → feltöltés; csatolt PDF → feltöltés; küldés az aktuális ág végére; stream
  gyűjtése, kb. 1 mp-enként a felületre; a végén a beszélgetés újratöltése, a fájlokkal együtt.
- **Piszkozat:** az írófelület és a szöveg küldésig megmarad, bezárás és netvesztés után is.
- **PDF a könyvtárba:** átmeneti fájlba írás, majd átnevezés, így félkész dokumentum nem kerül be. Ha nem
  jelenik meg magától: „A következő újraindítás után jelenik meg”, és *Megjelenítés most* gomb, ami
  megerősítés után újraindítja a xochitlt (az app is bezárul, a piszkozat megmarad).

## Hibakezelés

| Helyzet | Viselkedés |
|---|---|
| Nincs net | Mentett beszélgetések olvashatók, küldés szürke, piszkozat marad |
| 401/403, rossz `sessionKey` | „Lejárt a belépés” + teendő, mentett adatok látszanak |
| Cloudflare-blokk (`cf-mitigated`) | „A claude.ai blokkolja az appot” (jelzés a B változathoz) |
| Ismeretlen válaszformátum | „Ismeretlen válasz a claude.ai-tól (hívás neve)”, nincs összeomlás |
| Használati korlát | A claude.ai üzenete, és ha van, az újra használható időpont |
| Megszakadt stream | A beszélgetés újratöltése |
| Kevés hely | A PDF nem kerül be, hibaüzenet |

A napló csak hívásneveket és állapotkódokat ír. A `sessionKey` és az üzenetek tartalma soha nem kerül
naplóba, hibaüzenetbe vagy commitba.

## Tesztelés

Gépen (`make test`, `make preview`):

- `claudeai.go` egy kamu claude.ai szerver ellen, a próbában látott formátumokkal: lista, elágazó fa, stream,
  `file_deliveries`, 401, Cloudflare-blokk, korlát, megszakadt stream.
- `library.go` ideiglenes mappán: `.metadata`/`.content` helyes, nincs félkész dokumentum, a lista olvasható.
- `pdf.go`: érvényes PDF, a „ő”, „ű” megjelenik.
- Teszt, hogy a `sessionKey` nem kerül naplóba és hibaüzenetbe.
- Gépi előnézet minden képernyőről, a kamu szerverrel.

Tableten (`ssh remarkable`):

1. Első lépésként: eljutnak-e a tollvonások a QML-hez az AppLoadban, és megjelenik-e egy könyvtárba tett
   próba-PDF újraindítás nélkül. Ha a toll nem megy, csak a billentyűzet marad.
2. A kész appal: előzmények, új beszélgetés kézírással, PDF küldése, válasz PDF-be, Claude PDF-je a
   könyvtárba, net nélkül. A képernyő kinézetét és a toll kényelmét a tulajdonos nézi meg.

A próba-beszélgetések neve „rM próba”, a végén törlődnek.

## Telepítés

`make rm` → `dist/claude/`, majd `scp -r dist/claude remarkable:/home/root/xovi/exthome/appload/`. A kész app
a tulajdonos kérésére felkerül a tabletre.
