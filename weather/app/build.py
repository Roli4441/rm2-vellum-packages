"""Build the AppLoad app folder: python build.py Budapest [Győr ...]

The towns are spelled as on idokep.hu (the part after /idojaras/). With more than
one, the app shows a tab for each. Writes dist/idokep/{manifest.json, resources.rcc,
icon.png}. Needs PySide6 (for rcc).
"""

import json
import pathlib
import shutil
import subprocess
import sys
import tempfile

import PySide6

HERE = pathlib.Path(__file__).parent
FILES = ["ui/main.qml", "ui/idokep.js"]


def main():
    towns = [t.strip() for t in sys.argv[1:] if t.strip()]
    if not towns:
        raise SystemExit("usage: python build.py <település> [<település> ...]")
    out = HERE / "dist" / "idokep"
    out.mkdir(parents=True, exist_ok=True)

    rcc = next(pathlib.Path(PySide6.__file__).parent.glob("rcc*"))
    with tempfile.TemporaryDirectory() as tmp:
        tmp = pathlib.Path(tmp)
        (tmp / "ui").mkdir()
        for name in FILES:
            text = (HERE / name).read_text(encoding="utf-8")
            if name == "ui/main.qml":
                text = text.replace("@TOWNS@", json.dumps(towns, ensure_ascii=False))
            (tmp / name).write_text(text, encoding="utf-8")
        entries = "".join(f"<file>{name}</file>" for name in FILES)
        (tmp / "app.qrc").write_text(
            f'<!DOCTYPE RCC><RCC version="1.0"><qresource prefix="/">{entries}</qresource></RCC>'
        )
        subprocess.run([str(rcc), "--binary", "--no-compress", "-o", str(out / "resources.rcc"), str(tmp / "app.qrc")], check=True)

    (out / "manifest.json").write_text(json.dumps({
        "id": "idokep",
        "name": "Időjárás",
        "loadsBackend": False,
        "entry": "/ui/main.qml",
        "supportsScaling": True,
        "canHaveMultipleFrontends": False,
    }, indent=2, ensure_ascii=False), encoding="utf-8")
    shutil.copy(HERE / "icon.png", out / "icon.png")
    print(f"built {out} for {', '.join(towns)}")


if __name__ == "__main__":
    main()
