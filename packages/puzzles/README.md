# Puzzles – Vellum csomag

Simon Tatham Portable Puzzle Collection a reMarkable 2-re (16 logikai játék tollal: aknakereső, sudoku stb.),
a [rmkit-dev/remarkable_puzzles](https://github.com/rmkit-dev/remarkable_puzzles) v0.2.4 kész buildjéből.
AppLoadból indul, a `qtfb-shim`-en keresztül rajzol.

## Build és telepítés

A `VELBUILD` letölti a kiadott `puzzles.tar.gz`-t (sha512 ellenőrzéssel), és a
`/home/root/xovi/exthome/appload/puzzles/` mappába teszi. Függ az `appload` csomagtól.

```sh
scp puzzles-0.2.4-r1.apk remarkable:/tmp/
ssh remarkable /home/root/.vellum/bin/vellum add /tmp/puzzles-0.2.4-r1.apk
```

Utána az AppLoadban *Reload*, és megjelenik a **Puzzles**.

## Fájlok a tableten

| Mi | Hol |
|---|---|
| Program, ikonok, súgó | `/home/root/xovi/exthome/appload/puzzles/` |
| Beállítások | `.../puzzles/config/*.ini` |
| Mentett játékok | `.../puzzles/save/` |

Eltávolítás: `vellum del puzzles` (a `VELLUM_PURGE=1` a mentéseket is törli).
