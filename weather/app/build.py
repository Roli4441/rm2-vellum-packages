"""Build the AppLoad app folder: python build.py Budapest [Győr ...]

The towns are spelled as on idokep.hu (the part after /idojaras/). With more than
one, the app shows a tab for each. Writes dist/idokep/{manifest.json, resources.rcc,
icon.png} with the shared design files (../../design). Needs PySide6 (for rcc).
"""

import json
import pathlib
import sys

HERE = pathlib.Path(__file__).parent
sys.path.insert(0, str(HERE.parent.parent / "design"))
import appbuild  # noqa: E402

MANIFEST = {
    "id": "idokep",
    "name": "Időjárás",
    "loadsBackend": False,
    "entry": "/ui/main.qml",
    "supportsScaling": False,
    "canHaveMultipleFrontends": False,
}


def main():
    towns = [t.strip() for t in sys.argv[1:] if t.strip()]
    if not towns:
        raise SystemExit("usage: python build.py <település> [<település> ...]")
    out = appbuild.build(HERE, "idokep", MANIFEST, ["ui/main.qml", "ui/idokep.js"],
                         {"@TOWNS@": json.dumps(towns, ensure_ascii=False)})
    print(f"built {out} for {', '.join(towns)}")


if __name__ == "__main__":
    main()
