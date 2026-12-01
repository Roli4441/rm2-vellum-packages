"""Screenshot of a built app at the rM2's size, without the tablet:

    python design/preview.py rss/app/dist/hirek shots/ list=8 "article=open(items[2])"

Every step is name=JS: the JS runs on the app's root object (empty = nothing),
then after a few seconds (a number instead of JS = that many seconds) the screen
is saved as <name>.png. Network requests are real. Needs PySide6.
"""

import os
import pathlib
import sys

os.environ.setdefault("QT_QPA_PLATFORM", "offscreen")
os.environ.setdefault("QT_QUICK_BACKEND", "software")

from PySide6.QtCore import QResource, QTimer, QUrl  # noqa: E402
from PySide6.QtGui import QGuiApplication  # noqa: E402
from PySide6.QtQml import QQmlComponent, QQmlEngine  # noqa: E402
from PySide6.QtQuick import QQuickWindow  # noqa: E402
from PySide6.QtQml import QQmlApplicationEngine  # noqa: E402,F811

app_dir, out = pathlib.Path(sys.argv[1]), pathlib.Path(sys.argv[2])
steps = [a.split("=", 1) for a in sys.argv[3:]] or [["main", "3"]]
out.mkdir(parents=True, exist_ok=True)

app = QGuiApplication([])
QResource.registerResource(str(app_dir / "resources.rcc"))
engine = QQmlApplicationEngine()
engine.warnings.connect(lambda ws: [print("QML:", w.toString(), file=sys.stderr) for w in ws])
engine.loadData(b"""
import QtQuick
import QtQuick.Window
Window {
    width: 1404; height: 1872; visible: true; color: "white"
    property alias app: loader.item
    Loader { id: loader; anchors.fill: parent; source: "qrc:/ui/main.qml" }
    function run(js) { return Function("with (this) { " + js + " }").call(loader.item) }
}
""")
win = engine.rootObjects()[0]


def step(i):
    if i >= len(steps):
        app.quit()
        return
    name, action = steps[i]
    wait = 3
    if action.replace(".", "").isdigit():
        wait = float(action)
    elif action:
        win.run(action)
    QTimer.singleShot(int(wait * 1000), lambda: shoot(i, name))


def shoot(i, name):
    win.grabWindow().save(str(out / f"{name}.png"))
    print("saved", out / f"{name}.png")
    step(i + 1)


QTimer.singleShot(500, lambda: step(0))
sys.exit(app.exec())
