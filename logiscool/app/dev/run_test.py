"""Run dev/test_app.qml (the real app against the mock): python dev/run_test.py

Starts dev/mock_logiscool.py itself, puts the app's ui/ next to the shared
design/ui (../../design, or RM2_DESIGN) the way the build does, uses a throwaway
settings folder, and exits 0 when every check passes. Needs PySide6.
"""

import os
import pathlib
import shutil
import subprocess
import sys
import tempfile
import time

from PySide6.QtCore import QStandardPaths, QUrl
from PySide6.QtGui import QGuiApplication
from PySide6.QtQml import QQmlApplicationEngine

HERE = pathlib.Path(__file__).parent
APP = HERE.parent
DESIGN = pathlib.Path(os.environ.get("RM2_DESIGN", APP.parent.parent / "design"))
os.environ.setdefault("QT_QPA_PLATFORM", "offscreen")
os.environ.setdefault("QT_FORCE_STDERR_LOGGING", "1")  # PASS/FAIL lines on Windows too
os.environ.setdefault("QT_LOGGING_RULES", "qml.debug=true;js.debug=true")

# The app's saved copies (design/ui/Cache.js) go to Qt's test folder, emptied first, so a
# run neither sees an earlier run's data nor touches the real cache of this machine.
QStandardPaths.setTestModeEnabled(True)
shutil.rmtree(pathlib.Path(QStandardPaths.writableLocation(QStandardPaths.StandardLocation.GenericDataLocation)) / "rm2-apps",
              ignore_errors=True)

code = 2
mock = subprocess.Popen([sys.executable, str(HERE / "mock_logiscool.py")], stderr=subprocess.DEVNULL)
time.sleep(1)
try:
    with tempfile.TemporaryDirectory(ignore_cleanup_errors=True) as tmp:
        tmp = pathlib.Path(tmp)
        shutil.copytree(DESIGN / "ui", tmp / "ui")
        for f in (APP / "ui").iterdir():
            shutil.copy(f, tmp / "ui" / f.name)
        shutil.copy(HERE / "test_app.qml", tmp / "test_app.qml")
        (tmp / "cfg").mkdir()
        app = QGuiApplication(sys.argv)
        engine = QQmlApplicationEngine()
        engine.setInitialProperties({"configDir": QUrl.fromLocalFile(str(tmp / "cfg")).toString()})
        engine.exit.connect(lambda code: app.exit(code))
        engine.load(QUrl.fromLocalFile(str(tmp / "test_app.qml")))
        if not engine.rootObjects():
            sys.exit(2)
        code = app.exec()
        del engine
finally:
    mock.terminate()
sys.exit(code)
