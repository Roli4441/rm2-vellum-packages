"""Packs an AppLoad app folder with the shared design files.

Used by the build.py of apps without a backend (rss, weather, mail):

    sys.path.insert(0, str(HERE.parent.parent / "design"))
    import appbuild
    appbuild.build(HERE, "rss", manifest, ["ui/main.qml", "ui/feeds.js"], {"@X@": "..."})

Every file of design/ui (components, Theme.js, fonts) lands next to the app's own
ui/ files, so main.qml uses them without an import. Needs PySide6 (for rcc).
"""

import json
import pathlib
import shutil
import subprocess
import tempfile

import PySide6

DESIGN_UI = pathlib.Path(__file__).parent / "ui"


def shared_files():
    """Paths of design/ui, relative to it, e.g. "Label.qml", "fonts/Outfit-Bold.ttf"."""
    return sorted(p.relative_to(DESIGN_UI).as_posix() for p in DESIGN_UI.rglob("*")
                  if p.is_file() and p.suffix in (".qml", ".js", ".ttf"))


def build(app_dir, folder, manifest, files, substitutions=None):
    """Writes app_dir/dist/<folder>/{manifest.json, resources.rcc, icon.png}."""
    app_dir = pathlib.Path(app_dir)
    out = app_dir / "dist" / folder
    out.mkdir(parents=True, exist_ok=True)
    rcc = next(pathlib.Path(PySide6.__file__).parent.glob("rcc*"))

    with tempfile.TemporaryDirectory() as tmp:
        tmp = pathlib.Path(tmp)
        names = []
        for name in shared_files():
            dest = tmp / "ui" / name
            dest.parent.mkdir(parents=True, exist_ok=True)
            shutil.copy(DESIGN_UI / name, dest)
            names.append("ui/" + name)
        for name in files:
            if name in names:
                raise SystemExit(f"{name} would hide the shared design file of the same name")
            dest = tmp / name
            dest.parent.mkdir(parents=True, exist_ok=True)
            text = (app_dir / name).read_text(encoding="utf-8")
            for key, value in (substitutions or {}).items():
                text = text.replace(key, value)
            dest.write_text(text, encoding="utf-8")
            names.append(name)
        entries = "".join(f"<file>{n}</file>" for n in names)
        (tmp / "app.qrc").write_text(
            f'<!DOCTYPE RCC><RCC version="1.0"><qresource prefix="/">{entries}</qresource></RCC>')
        subprocess.run([str(rcc), "--binary", "--format-version", "2", "--compress-algo", "zlib",
                        "-o", str(out / "resources.rcc"), str(tmp / "app.qrc")], check=True)

    (out / "manifest.json").write_text(json.dumps(manifest, indent=2, ensure_ascii=False), encoding="utf-8")
    icon = app_dir / "icon.png"
    if icon.exists():
        shutil.copy(icon, out / "icon.png")
    return out
