# Chromium (chroot + vnsee)

Teljes értékű böngésző modern JavaScripttel a reMarkable 2-n.

A Debian 13 (trixie) armhf Chromium 150 egy saját chrootban fut
(`/home/root/.local/share/chromium-root`), így a Debian biztonsági frissítéseit is megkapja
(a telepítő felveszi a `trixie-security` tárolót, a frissítést kézzel kell futtatni, lásd Korlátok).
Egy Xvnc szerver rajzolja 1404×1872-es képre, ezt a `vnsee` jeleníti meg AppLoadon
keresztül (qtfb). Az app bezárásakor a Chromium és az Xvnc is leáll, így a memória
felszabadul.

## Mérések a tableten (3.29.2.1)

- Egy JS-es tesztoldal fejlécnélküli módban kb. 4 mp alatt fut le.
- Chromium 120-szal Wikipédia vagy Hacker News betöltve kb. 640 MB RAM maradt szabadon,
  a 150-es verzióval két bővítménnyel együtt kb. 590 MB.
- A böngésző `oom_score_adj` értéke 1000, vagyis RAM-hiánynál a kernel a böngészőt állítja le, nem az xochitlt.

## Telepítés

Előfeltétel a Debian 13 armhf chroot. A tableten így készült: a meglévő Debian 11
chrootban (`/home/root/.local/share/debian`) feltelepítettük a `debootstrap`
csomagot, letöltöttük a `debian-archive-keyring_2025.1_all.deb`-et a
deb.debian.org-ról (a régi kulcskarikában nincs trixie-kulcs), majd:

```sh
debootstrap --variant=minbase --arch=armhf   --keyring=<kibontott deb>/usr/share/keyrings/debian-archive-keyring.gpg   --include=ca-certificates trixie /srv/trixie https://deb.debian.org/debian
mv /home/root/.local/share/debian/srv/trixie /home/root/.local/share/chromium-root
```

A csomag `postinstall` lépése telepíti bele a Chromiumot, a sandboxot, az
Xvnc-t és a billentyűzethez kellő csomagokat, majd létrehozza a `browser`
felhasználót. Kb. 1,2 GB helyet foglal a `/home`-on.

Indításkor az új lap nyílik. A Google-kereső alatti nagy csempéket (Gmail, Kréta,
Moodle, eTitán, Admin, Discord) a `shortcuts.py` írja a profilba, de csak ha még
nincsenek saját csempék. Újat az új lapon a „+ Add shortcut” csempével lehet
felvenni. Ha kell, kezdőoldal is megadható: `CHROMIUM_START_URL` környezeti változó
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

## Bővítmények

A `extensions-policy.json` szabályzat a chrootban
`/etc/chromium/policies/managed/rm-chromium.json` lesz. Előre telepíti a
**Bitwarden** jelszókezelőt a Chrome Webáruházból (eltávolítható). A korábban
fent lévő Floccust `removed` módban leszedi.
A Google-fiókos Chrome-szinkron a Debian Chromiumában nem működik.

## Eltávolítás

A csomag eltávolítása a chrootot meghagyja. Mielőtt kézzel törölnéd, győződj meg róla, hogy
a böngésző nem fut, és semmi nincs felcsatolva a chrootba, különben az `rm -rf` a tablet
élő `/dev` fájljait is törli (újraindításig):

```sh
for m in dev/shm dev/pts dev sys proc; do umount /home/root/.local/share/chromium-root/$m 2>/dev/null; done
mount | grep chromium-root    # nem írhat ki semmit
rm -rf /home/root/.local/share/chromium-root
```

Az app kilépéskor és a telepítő a végén maga is lecsatolja ezeket.

## Korlátok

- Nincs GPU-gyorsítás, a görgetés és az animációk lassúak (e-inken amúgy sem jók).
- A böngésző a chroot `browser` felhasználójaként, a setuid `chrome-sandbox`szal fut (chrootban user namespace nem használható).
- Frissítés: a chrootban `apt-get update && apt-get upgrade`.
- A 3.29-es firmware-ben nincs QtWebEngine, ezért nem natív Qt-alkalmazás.
