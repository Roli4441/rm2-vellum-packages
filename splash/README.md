# Rendszerképernyők

Kikapcsolás, indulás és lemerült akku képernyő a
[engeir/remarkable-splashscreens](https://github.com/engeir/remarkable-splashscreens)
„fractal tree” készletéből (MIT, lásd `LICENSE-engeir`).

Az alvóképernyőt (`suspended.png`) a `calendar` csomag állítja elő, ezt a szkript nem írja felül.
Az újraindítás és túlmelegedés kép gyári marad.

Telepítés (firmware-frissítés után újra kell futtatni):

```sh
scp -r splash remarkable:/home/root/splash
ssh remarkable sh /home/root/splash/install.sh
```

Az első futás a gyári képeket a `/home/root/splash-original/` mappába menti.
