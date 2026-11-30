"""Build the AppLoad app folder: python build.py https://host/mail/<secret>

Writes dist/rm-mail/{manifest.json, resources.rcc}. Needs PySide6 (for rcc).
"""

import json
import pathlib
import shutil
import subprocess
import sys
import tempfile

import PySide6

HERE = pathlib.Path(__file__).parent


def main():
    if len(sys.argv) != 2 or not sys.argv[1].startswith("https://"):
        raise SystemExit("usage: python build.py https://host/mail/<secret>")
    feed_url = sys.argv[1].rstrip("/")
    out = HERE / "dist" / "rm-mail"
    out.mkdir(parents=True, exist_ok=True)

    rcc = next(pathlib.Path(PySide6.__file__).parent.glob("rcc*"))
    with tempfile.TemporaryDirectory() as tmp:
        tmp = pathlib.Path(tmp)
        (tmp / "ui").mkdir()
        qml = (HERE / "ui" / "main.qml").read_text(encoding="utf-8")
        (tmp / "ui" / "main.qml").write_text(qml.replace("@FEED_URL@", feed_url), encoding="utf-8")
        (tmp / "app.qrc").write_text(
            '<!DOCTYPE RCC><RCC version="1.0"><qresource prefix="/"><file>ui/main.qml</file></qresource></RCC>'
        )
        subprocess.run([str(rcc), "--binary", "--no-compress", "-o", str(out / "resources.rcc"), str(tmp / "app.qrc")], check=True)

    (out / "manifest.json").write_text(json.dumps({
        "id": "rm-mail",
        "name": "Levelek",
        "loadsBackend": False,
        "entry": "/ui/main.qml",
        "supportsScaling": True,
        "canHaveMultipleFrontends": False,
    }, indent=2))
    icon = HERE / "icon.png"
    if icon.exists():
        shutil.copy(icon, out / "icon.png")
    print(f"built {out}")


if __name__ == "__main__":
    main()
