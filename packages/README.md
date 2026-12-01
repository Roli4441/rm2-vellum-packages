# Vellum csomagok

Külső programok [Vellum](https://github.com/vellum-dev/vellum) csomagként (Alpine `apk`, `VELBUILD` recept), AppLoad-integrációval.

| Mappa | Mi ez |
|---|---|
| [`chromium/`](chromium/README.md) | Chromium böngésző JavaScripttel (Debian chroot + vnsee) |
| [`netsurf/`](netsurf/README.md) | NetSurf, könnyű böngésző (Toltecből átvéve) |
| [`puzzles/`](puzzles/README.md) | Simon Tatham fejtörői (rmkit-dev build) |
| [`gmail-reader/`](gmail-reader/README.md) | Régi Gmail-olvasó szkript NetSurfhöz (helyette a `mail/` app ajánlott) |

## Általános build és telepítés

A csomagot a PC-n (vagy a tableten a Vellum saját eszközeivel) a `VELBUILD` alapján kell építeni, majd a tabletre:

```sh
scp <csomag>.apk remarkable:/tmp/
ssh remarkable /home/root/.vellum/bin/vellum add /tmp/<csomag>.apk
```

Eltávolítás: `ssh remarkable /home/root/.vellum/bin/vellum del <csomagnév>`. Telepítés után az AppLoadban *Reload*.
Az egyes csomagok sajátosságai a mappájuk README-jében vannak.
