# Időjárás – Időkép a reMarkable 2-n

AppLoad app (xovi), ami egy vagy több település időjárását mutatja az idokep.hu-ról:

- most: hőmérséklet, égkép, napkelte és napnyugta, fronthatás
- órás előrejelzés a következő kb. 36 órára (lapozható), széllel és figyelmeztetéssel
- napi előrejelzés kb. 3 hétre, minimum és maximum hőmérséklettel és figyelmeztetéssel (köd, ónos eső stb.)
- az első napoknál az Időkép szöveges, országos előrejelzése

Szerver nem kell hozzá. A tablet maga tölti le a két nyilvános oldalt (`/idojaras/<település>` és `/elorejelzes/<település>`), és az `app/ui/idokep.js` szedi ki belőlük az adatokat. Az ikonokat is az Időkép oldaláról tölti be. Nyitáskor, a Frissítés gombra és nyitva hagyva félóránként frissít (alvás után is, amint a tablet felébred). Frissítéskor nem ugrik vissza az oldal tetejére.

## Telepítés

Szükséges hozzá: xovi + qt-resource-rebuilder + AppLoad (https://github.com/asivery/rm-xovi-extensions, rM2-re az arm32 build).

1. Build: `python app/build.py Budapest`. Több település is megadható, ilyenkor fülekkel lehet váltani: `python app/build.py Budapest Győr`. A nevet úgy kell írni, ahogy az Időkép címében szerepel. Ehhez PySide6 kell, mert abban van az `rcc`.
2. Másolás: `scp -r app/dist/idokep remarkable:/home/root/xovi/exthome/appload/`
3. A tableten az AppLoad menüben a „Reload” gomb után megjelenik az „Időjárás”.

## Ha valami nem jó

A fejléc alatti állapotsor mutatja a hibát.

| Üzenet | Ok |
|---|---|
| `nem érhető el az Időkép` | Nincs wifi, vagy a tablet nem éri el az idokep.hu-t. |
| `Nincs ilyen település az Időképen` | Az Időkép ismeretlen névre Budapestet adja vissza, ezt az app észreveszi. Nézd meg a nevet az idokep.hu címsorában, és buildeld újra. |
| `Az Időkép oldala megváltozott, nem található: ...` | Az Időkép átírta az oldalát. Az `app/ui/idokep.js` reguláris kifejezéseit kell igazítani. |

## Teszt

`cd app && node test_idokep.js` a kis, kézzel írt mintaoldalakon futtatja a feldolgozót hálózat nélkül.

`node test_idokep.js Budapest` letölti az élő oldalakat, és kiírja, amit az app mutatna. Ha az Időkép változtat valamit, ezzel lehet a leggyorsabban megnézni, mi romlott el.
