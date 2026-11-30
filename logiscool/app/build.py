"""Build the AppLoad app folder: python build.py [ICS_URL]

ICS_URL is the trainer's own calendar feed from dashboard.logiscool.com (the
Órarend tab). Without it the app only has the Tananyag tab. The URL works
without a login, so dist/ must not be shared or committed.
Writes dist/logiscool/{manifest.json, resources.rcc, icon.png}. Needs PySide6 (for rcc).
"""

import json
import pathlib
import shutil
import subprocess
import sys
import tempfile

import PySide6

HERE = pathlib.Path(__file__).parent
FILES = ["ui/main.qml", "ui/logiscool.js", "ui/LoginPage.qml", "ui/LoginField.qml",
         "ui/Keyboard.qml", "ui/PillButton.qml", "ui/Label.qml"]


def main():
    args = sys.argv[1:]
    if len(args) > 1 or (args and not args[0].startswith("https://")):
        raise SystemExit("usage: python build.py [https://dashboard.logiscool.com/d/calendar/...]")
    ics = args[0] if args else ""
    out = HERE / "dist" / "logiscool"
    out.mkdir(parents=True, exist_ok=True)

    rcc = next(pathlib.Path(PySide6.__file__).parent.glob("rcc*"))
    with tempfile.TemporaryDirectory() as tmp:
        tmp = pathlib.Path(tmp)
        (tmp / "ui").mkdir()
        for name in FILES:
            text = (HERE / name).read_text(encoding="utf-8")
            if name == "ui/main.qml":
                text = text.replace("@ICS_URL@", ics)
            (tmp / name).write_text(text, encoding="utf-8")
        entries = "".join(f"<file>{name}</file>" for name in FILES)
        (tmp / "app.qrc").write_text(
            f'<!DOCTYPE RCC><RCC version="1.0"><qresource prefix="/">{entries}</qresource></RCC>'
        )
        subprocess.run([str(rcc), "--binary", "--no-compress", "-o", str(out / "resources.rcc"), str(tmp / "app.qrc")], check=True)

    (out / "manifest.json").write_text(json.dumps({
        "id": "logiscool",
        "name": "Logiscool",
        "loadsBackend": False,
        "entry": "/ui/main.qml",
        "supportsScaling": True,
        "canHaveMultipleFrontends": False,
    }, indent=2, ensure_ascii=False), encoding="utf-8")
    shutil.copy(HERE / "icon.png", out / "icon.png")
    print(f"built {out}" + (" with timetable" if ics else " without timetable"))


if __name__ == "__main__":
    main()
