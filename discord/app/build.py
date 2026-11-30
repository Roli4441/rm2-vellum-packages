"""Build the AppLoad app folder: python build.py https://host/discord/<secret>

Writes dist/rm-discord/{manifest.json, resources.rcc, icon.png} with the shared design
files (../../design). Needs PySide6 (for rcc).
"""

import pathlib
import sys

HERE = pathlib.Path(__file__).parent
sys.path.insert(0, str(HERE.parent.parent / "design"))
import appbuild  # noqa: E402

MANIFEST = {
    "id": "rm-discord",
    "name": "Discord",
    "loadsBackend": False,
    "entry": "/ui/main.qml",
    "supportsScaling": False,
    "canHaveMultipleFrontends": False,
}


def main():
    if len(sys.argv) != 2 or not sys.argv[1].startswith("https://"):
        raise SystemExit("usage: python build.py https://host/discord/<secret>")
    out = appbuild.build(HERE, "rm-discord", MANIFEST, ["ui/main.qml"], {"@API_URL@": sys.argv[1].rstrip("/")})
    print(f"built {out}")


if __name__ == "__main__":
    main()
