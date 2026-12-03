#!/bin/sh
# Chromium a reMarkable 2-n: a Debian chrootban futó Chromium képét egy
# Xvnc szerver adja át a vnsee-nek, ami az e-ink kijelzőre rajzol.
# Ha a vnsee kilép (az app bezárása), a Chromium és az Xvnc is leáll,
# hogy a memória felszabaduljon.

CHROOT=${CHROMIUM_CHROOT:-/home/root/.local/share/chromium-root}
APPDIR=$(cd "$(dirname "$0")" && pwd)
DISPLAY_NUM=7
PORT=$((5900 + DISPLAY_NUM))
# URL nélkül az új lap nyílik, a Google-kereső alatti gyorslinkekkel.
URL=${1:-${CHROMIUM_START_URL:-}}
LOG=/tmp/chromium-rm.log

if [ ! -x "$CHROOT/usr/bin/chromium" ]; then
	echo "Nincs Chromium a chrootban: $CHROOT/usr/bin/chromium" >&2
	exit 1
fi

for m in proc sys dev dev/pts; do
	mountpoint -q "$CHROOT/$m" || mount --bind "/$m" "$CHROOT/$m"
done
mountpoint -q "$CHROOT/dev/shm" || mount -t tmpfs -o size=64m,mode=1777 tmpfs "$CHROOT/dev/shm"
cp /etc/resolv.conf "$CHROOT/etc/resolv.conf" 2>/dev/null

# A chrootban futó, ehhez az apphoz tartozó folyamatok PID-jei
# (a Chromium összes folyamata, a saját Xvnc kijelzőnk és a billentyűzet).
our_pids() {
	for p in /proc/[0-9]*; do
		[ "$(readlink "$p/root")" = "$CHROOT" ] || continue
		case "$(tr '\0' ' ' <"$p/cmdline" 2>/dev/null)" in
		/usr/lib/chromium/* | "Xtigervnc :$DISPLAY_NUM "* | "python3 /usr/local/bin/rm-osk"*) echo "${p#/proc/}" ;;
		esac
	done
}

cleanup() {
	pids=$(our_pids)
	[ -n "$pids" ] && kill $pids 2>/dev/null
	i=0
	while [ -n "$(our_pids)" ] && [ $i -lt 25 ]; do
		sleep 0.2
		i=$((i + 1))
	done
	pids=$(our_pids)
	[ -n "$pids" ] && kill -9 $pids 2>/dev/null
	rm -f "$CHROOT/tmp/.X$DISPLAY_NUM-lock" "$CHROOT/tmp/.X11-unix/X$DISPLAY_NUM"
}

# Kilépéskor a chrootba felcsatolt /dev, /proc, /sys lekerül, hogy egy későbbi
# "rm -rf chromium-root" ne a tablet élő eszközfájljait törölje.
unmount_chroot() {
	for m in dev/shm dev/pts dev sys proc; do
		mountpoint -q "$CHROOT/$m" && umount "$CHROOT/$m" 2>/dev/null
	done
}
trap 'cleanup; exit' INT TERM
trap 'cleanup; unmount_chroot' EXIT
cleanup

# A böngésző és az Xvnc a chroot "browser" felhasználójaként fut, a Chromium
# a setuid chrome-sandboxszal (chrootban user namespace nem használható).
as_browser() {
	chroot "$CHROOT" /usr/bin/env -i HOME=/home/browser PATH=/usr/bin:/bin \
		setpriv --reuid=browser --regid=browser --init-groups "$@"
}

# Ha elfogy a RAM, a kernel a böngészőt lője le, ne az xochitlt.
echo 1000 > /proc/self/oom_score_adj

as_browser Xtigervnc ":$DISPLAY_NUM" -geometry 1404x1872 -depth 16 \
	-SecurityTypes None -localhost -rfbport "$PORT" -AlwaysShared \
	-AcceptSetDesktopSize=0 >"$LOG" 2>&1 &

i=0
while [ ! -S "$CHROOT/tmp/.X11-unix/X$DISPLAY_NUM" ] && [ $i -lt 50 ]; do
	sleep 0.2
	i=$((i + 1))
done

# Ablakkezelő nincs, ezért az ablakméretet kézzel adjuk meg. DIP-ben van,
# vagyis a 1404x1872 képpontos kijelző osztva a 1.6-os nagyítással.
as_browser env DISPLAY=":$DISPLAY_NUM" \
	chromium --class=rm-chromium --lang=hu \
	--user-data-dir=/home/browser/.config/rm-chromium \
	--disable-gpu --disable-dev-shm-usage \
	--no-first-run --no-default-browser-check --password-store=basic \
	--window-position=0,0 --window-size=877,1170 \
	--force-device-scale-factor=1.6 --touch-events=enabled \
	--enable-low-end-device-mode --renderer-process-limit=2 \
	--disable-smooth-scrolling --force-prefers-reduced-motion \
	--hide-crash-restore-bubble --disable-session-crashed-bubble \
	--disable-component-update \
	--disable-features=Translate,MediaRouter,OptimizationHints,BackForwardCache,AutofillServerCommunication \
	--js-flags=--max-old-space-size=256 \
	${URL:+"$URL"} >>"$LOG" 2>&1 &

# Saját képernyő-billentyűzet az X-en belül. Az AppLoad billentyűzetét a
# vnsee rossz keysymekre fordítja (mindig nagybetű, nincsenek jelek).
as_browser env DISPLAY=":$DISPLAY_NUM" python3 /usr/local/bin/rm-osk >>"$LOG" 2>&1 &

# Megvárjuk, hogy a VNC port éljen, aztán a vnsee rajzol.
sleep 2
"$APPDIR/../vnsee/vnsee" 127.0.0.1 "$PORT"
