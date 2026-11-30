# Chromium (chroot + vnsee)

Teljes értékű böngésző modern JavaScripttel a reMarkable 2-n.

A Debian 11 armhf Chromium 120 egy chrootban fut (`/home/root/.local/share/debian`).
Egy Xvnc szerver rajzolja 1404×1872-es képre, ezt a `vnsee` jeleníti meg AppLoadon
keresztül (qtfb). Az app bezárásakor a Chromium és az Xvnc is leáll, így a memória
felszabadul.

## Mérések a tableten (3.29.2.1)

- Egy JS-es tesztoldal fejlécnélküli módban kb. 4 mp alatt fut le.
- Wikipédia vagy Hacker News betöltve kb. 120 MB-tal több RAM fogy, kb. 640 MB marad szabadon.
- A böngésző `oom_score_adj` értéke 1000, vagyis RAM-hiánynál a kernel a böngészőt állítja le, nem az xochitlt.

## Telepítés

Előfeltétel a Debian chroot. A csomag `postinstall` lépése telepíti bele a
`chromium`, `fonts-dejavu-core` és `tigervnc-standalone-server` csomagot.

Ha kell, a kezdőoldal is megadható: `CHROMIUM_START_URL` környezeti változó
a manifestben, vagy első argumentum a `launch.sh`-nak.

Napló: `/tmp/chromium-rm.log`.

## Billentyűzet

Az AppLoad billentyűzetét a vnsee rossz kódokra fordítja (minden nagybetű, jelek
nincsenek), ezért az app saját billentyűzetet hoz (`osk.py`, a chrootban
`/usr/local/bin/rm-osk`). Az X-en belül fut, magyar QWERTZ kiosztással, külön
jelpanellel (`?123`: jelek, nyilak, Esc, Tab). Összecsukva csak egy kis
„⌨ írás” fül látszik a jobb alsó sarokban; kinyitva a Chromium ablaka összemegy,
hogy ne takarjon ki semmit. Shift egyszer: egy nagybetű, kétszer: nagybetűs zár.

A leütéseket az `xdotool` küldi XTesttel, az X kiosztása `setxkbmap hu`, így
az ékezetes nagybetűk is helyesek. Tesztelve a tableten: ``ÁrvízŐŰÉÓyz !#{€@\|~^`"<§°„…``.

## Korlátok

- Nincs GPU-gyorsítás, a görgetés és az animációk lassúak (e-inken amúgy sem jók).
- A böngésző a chroot `browser` felhasználójaként, a setuid `chrome-sandbox`szal fut (chrootban user namespace nem használható).
- A Debian 11 Chromium 120 már nem kap biztonsági frissítést; érdemes a chrootot Debian 12-re emelni.
- A 3.29-es firmware-ben nincs QtWebEngine, ezért nem natív Qt-alkalmazás.
