# Rendszerképernyők

Krétatáblás tervrajz-stílusú képernyők (1404×1872), a `/usr/share/remarkable/` mappába:

| Fájl | Kép |
|---|---|
| `poweroff.png` | retró rakéta (kikapcsolás) |
| `starting.png` | gőzmozdony (indulás) |
| `batteryempty.png` | kézi konzol robbantott nézetben (lemerült akku) |

A rajzokat ChatGPT-vel generáltuk, a keretet, feliratokat és jelmagyarázatot egy szkript tette rá.
Az újraindítás és a túlmelegedés kép gyári marad: amihez nincs kép a mappában, ahhoz a telepítő nem nyúl. Ha egy korábban feltett képet kiveszel a mappából, a következő futás a gyári mentésből teszi vissza.

Az alvóképernyőt (`suspended.png`) a `calendar` csomag állítja elő, ezt a szkript nem írja felül.

```sh
scp -r splash remarkable:/home/root/splash
ssh remarkable sh /home/root/splash/install.sh
```

Az első futás a gyári képeket a `/home/root/splash-original/` mappába menti.
Firmware-frissítés után újra kell futtatni.
