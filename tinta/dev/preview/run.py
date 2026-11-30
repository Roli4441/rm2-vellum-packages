# Renders every screen to dev/preview/shots/ with made-up data, without
# AppLoad and without a tablet. Needs PySide6 (pip install PySide6-Essentials).
import os
import subprocess
import sys
import tempfile
from pathlib import Path

here = Path(__file__).resolve().parent
os.environ.setdefault("QT_QPA_PLATFORM", "offscreen")
os.environ.setdefault("QT_QUICK_BACKEND", "software")
os.environ["QML_XHR_ALLOW_FILE_READ"] = "1"

import PySide6
from PySide6.QtCore import QResource, QUrl
from PySide6.QtGui import QGuiApplication
from PySide6.QtQml import QQmlApplicationEngine

shots = here / "shots"
shots.mkdir(exist_ok=True)
app = QGuiApplication(sys.argv + ["--", str(shots)])
# The app's own resources, so the shared design/ui files are found as on the tablet.
rcc = next(Path(PySide6.__file__).parent.glob("rcc*"))
resources = Path(tempfile.mkdtemp()) / "resources.rcc"
subprocess.run([str(rcc), "--binary", "-o", str(resources), str(here.parent.parent / "application.qrc")], check=True)
QResource.registerResource(str(resources))
engine = QQmlApplicationEngine()
engine.addImportPath(str(here))
engine.warnings.connect(lambda ws: [print("QML:", w.toString(), file=sys.stderr) for w in ws])
engine.load(QUrl.fromLocalFile(str(here / "shot.qml")))
if not engine.rootObjects():
    sys.exit(1)
sys.exit(app.exec())
