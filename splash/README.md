# Rendszerképernyők

Telepítő a kikapcsolás, indulás, újraindítás, lemerült akku és túlmelegedés
képernyőkhöz (`/usr/share/remarkable/*.png`).

A képek nincsenek a repóban (szerzői jogi okból), csak a tableten:
tedd őket a szkript mellé `poweroff.png`, `starting.png`, `rebooting.png`,
`batteryempty.png`, `overheating.png` néven (1404×1872, szürkeárnyalatos PNG).
Ami hiányzik, az a gyári képet kapja vissza.

Az alvóképernyőt (`suspended.png`) a `calendar` csomag állítja elő, ezt a szkript nem írja felül.

```sh
scp -r splash remarkable:/home/root/splash
ssh remarkable sh /home/root/splash/install.sh
```

Az első futás a gyári képeket a `/home/root/splash-original/` mappába menti.
Firmware-frissítés után újra kell futtatni.

Jelenleg a tableten: USS Enterprise tervrajz, a
[ahnyerkeester/reMarkbly-Random](https://github.com/ahnyerkeester/reMarkbly-Random)
alvóképéből, képernyőnként átírt felirattal.
