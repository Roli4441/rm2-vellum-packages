"""Build the AppLoad app folder: python build.py [ICS_URL]

ICS_URL is the trainer's own calendar feed from dashboard.logiscool.com (the
Órarend tab). Without it the app only has the Tananyag tab. The URL works
without a login, so dist/ must not be shared or committed.
Writes dist/logiscool/{manifest.json, resources.rcc, icon.png} with the shared
design files (../../design, or the folder in RM2_DESIGN). Needs PySide6 (for rcc).
"""

import os
import pathlib
import sys

HERE = pathlib.Path(__file__).parent
sys.path.insert(0, os.environ.get("RM2_DESIGN", str(HERE.parent.parent / "design")))
import appbuild  # noqa: E402

FILES = ["ui/main.qml", "ui/logiscool.js", "ui/LoginPage.qml", "ui/LoginField.qml"]
MANIFEST = {
    "id": "logiscool",
    "name": "Logiscool",
    "loadsBackend": False,
    "entry": "/ui/main.qml",
    "supportsScaling": False,
    "canHaveMultipleFrontends": False,
}

if __name__ == "__main__":
    args = sys.argv[1:]
    if len(args) > 1 or (args and not args[0].startswith("https://")):
        raise SystemExit("usage: python build.py [https://dashboard.logiscool.com/d/calendar/...]")
    ics = args[0] if args else ""
    out = appbuild.build(HERE, "logiscool", MANIFEST, FILES, {"@ICS_URL@": ics})
    print(f"built {out}" + (" with timetable" if ics else " without timetable"))
