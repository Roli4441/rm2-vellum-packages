#!/bin/bash
# Packages dist/claude/ as a Vellum (apk v3) package on the tablet, signs it
# with Vellum's own local key and installs it with `vellum add`. After that
# `vellum del claude-remarkable` removes it like any other package.
#   ./build.sh && ./vellum/install.sh
set -euo pipefail
cd "$(dirname "$0")/.."
HOST="${RM_HOST:-remarkable}"
NAME=claude-remarkable
VERSION="$(cat vellum/VERSION)"
APP=/home/root/xovi/exthome/appload/claude
STAGE=/tmp/$NAME-pkg
PKG=/tmp/$NAME-$VERSION.apk

test -f dist/claude/backend/entry || { echo "előbb: ./build.sh" >&2; exit 1; }

ssh "$HOST" "rm -rf $STAGE && mkdir -p $STAGE/root$APP $STAGE/root/home/root/.vellum/licenses/$NAME"
scp -q -r dist/claude/. "$HOST:$STAGE/root$APP/"
scp -q LICENSE.md "$HOST:$STAGE/root/home/root/.vellum/licenses/$NAME/LICENSE"
ssh "$HOST" "sh -s" <<REMOTE
set -e
APK=/home/root/.vellum/bin/apk.vellum
chmod 755 $STAGE/root$APP/backend/entry
cd $STAGE
\$APK mkpkg \
    -I name:$NAME -I version:$VERSION -I arch:armv7 \
    -I "description:Claude a reMarkable 2-n: claude.ai beszélgetések kézírással, PDF a könyvtárba" \
    -I license:AGPL-3.0-or-later -I depends:appload \
    -F $STAGE/root -o $PKG
\$APK adbsign --sign-key /home/root/.vellum/etc/apk/keys/local.rsa $PKG
# Stop here, before touching the installed app, unless Vellum trusts it.
\$APK --keys-dir /home/root/.vellum/etc/apk/keys verify $PKG
# A hand-copied install of the same files would clash with the package's.
if ! /home/root/.vellum/bin/vellum info -L $NAME >/dev/null 2>&1; then rm -rf $APP; fi
/home/root/.vellum/bin/vellum add $PKG
rm -rf $STAGE
/home/root/.vellum/bin/vellum info $NAME
REMOTE
