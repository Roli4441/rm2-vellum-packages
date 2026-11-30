"""Build the AppLoad app folder: python build.py

Writes dist/hirek/{manifest.json, resources.rcc, icon.png} with the shared design
files (../../design). Needs PySide6 (for rcc).
"""

import pathlib
import sys

HERE = pathlib.Path(__file__).parent
sys.path.insert(0, str(HERE.parent.parent / "design"))
import appbuild  # noqa: E402

MANIFEST = {
    "id": "hirek",
    "name": "Hírek",
    "loadsBackend": False,
    "entry": "/ui/main.qml",
    "supportsScaling": False,
    "canHaveMultipleFrontends": False,
}

if __name__ == "__main__":
    out = appbuild.build(HERE, "hirek", MANIFEST, ["ui/main.qml", "ui/feeds.js", "ui/store.js"])
    print(f"built {out}")
