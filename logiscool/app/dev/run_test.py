"""Run dev/test_app.qml (the real app against the mock): python dev/run_test.py

Starts dev/mock_logiscool.py itself, uses a throwaway settings folder, exits 0
when every check passes. Needs PySide6.
"""

import os
import pathlib
import subprocess
import sys
import tempfile
import time

from PySide6.QtCore import QUrl
from PySide6.QtGui import QGuiApplication
from PySide6.QtQml import QQmlApplicationEngine

HERE = pathlib.Path(__file__).parent
os.environ.setdefault("QT_QPA_PLATFORM", "offscreen")
os.environ.setdefault("QT_LOGGING_RULES", "qml.debug=true;js.debug=true")

mock = subprocess.Popen([sys.executable, str(HERE / "mock_logiscool.py")], stderr=subprocess.DEVNULL)
time.sleep(1)
try:
    with tempfile.TemporaryDirectory() as tmp:
        app = QGuiApplication(sys.argv)
        engine = QQmlApplicationEngine()
        engine.setInitialProperties({"configDir": QUrl.fromLocalFile(tmp).toString()})
        engine.exit.connect(lambda code: app.exit(code))
        engine.load(QUrl.fromLocalFile(str(HERE / "test_app.qml")))
        if not engine.rootObjects():
            sys.exit(2)
        code = app.exec()
        del engine
finally:
    mock.terminate()
sys.exit(code)
