#!/usr/bin/python3
"""Az új lap Google-keresője alatti gyorslink-csempéket állítja be.

A Chromium a csempéket a profil Preferences fájljában tárolja
(custom_links). Csak akkor ír, ha a profilban még nincs saját csempe,
így a kézzel hozzáadottakat sosem írja felül. Leállított Chromiummal kell futtatni.
"""
import json
import os
import sys

LINKS = [
    ("Gmail", "https://mail.google.com/"),
    ("Kréta", "https://szbi-budaors.e-kreta.hu/"),
    ("Moodle", "https://moodle.szbi-budaors.hu/"),
    ("eTitán", "https://etitan.hu/"),
    ("Admin", "https://szbi-budaors.hu/login"),
    ("Discord", "https://discord.com/app"),
]

path = sys.argv[1]
force = "--force" in sys.argv
# Friss telepítésnél még nincs profil: a Chromium elfogad egy előre
# megírt, részleges Preferences fájlt, és kiegészíti.
prefs = {}
if os.path.exists(path):
    with open(path, encoding="utf-8") as f:
        prefs = json.load(f)
os.makedirs(os.path.dirname(path), exist_ok=True)

if prefs.get("custom_links", {}).get("initialized") and not force:
    print("custom links already set, leaving them alone")
    sys.exit(0)

prefs["custom_links"] = {
    "initialized": True,
    "list": [{"isMostVisited": False, "title": t, "url": u} for t, u in LINKS],
}
ntp = prefs.setdefault("ntp", {})
ntp["use_most_visited_tiles"] = False
ntp["shortcust_visible"] = True  # a Chromium prefnevében tényleg így van elírva

with open(path, "w", encoding="utf-8") as f:
    json.dump(prefs, f, ensure_ascii=False, separators=(",", ":"))
print("custom links written")
