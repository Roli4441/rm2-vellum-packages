#!/usr/bin/env python3
"""
remarkable-calendar: ICS calendar suspend screen for reMarkable 2.
Pure Python 3 — zero external dependencies.

Generates a 1404x1872 grayscale PNG from a CalDAV server (e.g. Nextcloud,
every calendar of the account) and/or an ICS feed and saves it as the
device's suspended.png sleep screen.
"""

import base64
import configparser
import json
import ctypes
import ctypes.util
import datetime
import os
import re
import ssl
import struct
import sys
import urllib.parse
import urllib.request
import xml.etree.ElementTree as ET
import zlib

# ═══════════════════════════════════════════════════════════════════════
# Constants
# ═══════════════════════════════════════════════════════════════════════

SCREEN_W = 1404
SCREEN_H = 1872
WHITE = 255
BLACK = 0
LGRAY = 215
MGRAY = 170
DGRAY = 90
AGRAY = 70
MARGIN = 60
DAYS_TO_SHOW = 7

DEFAULT_CONFIG = "/home/root/.config/remarkable-calendar.conf"
DEFAULT_OUTPUT = "/usr/share/remarkable/suspended.png"

# Budaörs, Hungary coordinates
WEATHER_LAT = 47.4621
WEATHER_LON = 18.9541
WEATHER_CITY = "Budaors, Hungary"  # display handled with special char below

# ═══════════════════════════════════════════════════════════════════════
# Grayscale image buffer + PNG writer
# ═══════════════════════════════════════════════════════════════════════

class Image:
    def __init__(self, w, h, fill=WHITE):
        self.w, self.h = w, h
        self.px = bytearray([fill]) * (w * h)

    def pixel(self, x, y, v):
        x, y = int(x), int(y)
        if 0 <= x < self.w and 0 <= y < self.h:
            self.px[y * self.w + x] = v

    def rect(self, x, y, w, h, v):
        x0, y0 = max(0, int(x)), max(0, int(y))
        x1, y1 = min(self.w, int(x + w)), min(self.h, int(y + h))
        for row in range(y0, y1):
            off = row * self.w
            for col in range(x0, x1):
                self.px[off + col] = v

    def hline(self, x, y, length, v, thick=1):
        self.rect(x, y, length, thick, v)

    def circle(self, cx, cy, r, v):
        for dy in range(-r, r + 1):
            for dx in range(-r, r + 1):
                if dx * dx + dy * dy <= r * r:
                    self.pixel(cx + dx, cy + dy, v)

    def save_png(self, path):
        def chunk(ctype, data):
            c = ctype + data
            return struct.pack('>I', len(data)) + c + struct.pack('>I', zlib.crc32(c) & 0xFFFFFFFF)
        raw = bytearray()
        for y in range(self.h):
            raw.append(0)
            raw.extend(self.px[y * self.w:(y + 1) * self.w])
        sig = b'\x89PNG\r\n\x1a\n'
        ihdr = chunk(b'IHDR', struct.pack('>IIBBBBB', self.w, self.h, 8, 0, 0, 0, 0))
        idat = chunk(b'IDAT', zlib.compress(bytes(raw), 6))
        iend = chunk(b'IEND', b'')
        os.makedirs(os.path.dirname(path) or '.', exist_ok=True)
        with open(path, 'wb') as f:
            f.write(sig + ihdr + idat + iend)


# ═══════════════════════════════════════════════════════════════════════
# Bitmap font (6×9, ASCII 32-126) — fallback when FreeType unavailable
# ═══════════════════════════════════════════════════════════════════════

_FONT_W = 6
_FONT_H = 9
_FONT_HEX = (
    "000000000000000000"  # 32 space
    "303030303000300000"  # 33 !
    "505000000000000000"  # 34 "
    "4848fc48fc48000000"  # 35 #
    "30788078043c300000"  # 36 $
    "008404081020840000"  # 37 %
    "304848305484780000"  # 38 &
    "302000000000000000"  # 39 '
    "102040404020100000"  # 40 (
    "402010101020400000"  # 41 )
    "004830fc3048000000"  # 42 *
    "00003030fc30300000"  # 43 +
    "000000000030304000"  # 44 ,
    "000000780000000000"  # 45 -
    "000000000000300000"  # 46 .
    "040808102040800000"  # 47 /
    "788484848484780000"  # 48 0
    "307030303030780000"  # 49 1
    "788404183040fc0000"  # 50 2
    "788404380484780000"  # 51 3
    "081828 48fc08080000"  # 52 4
    "fc80f8040484780000"  # 53 5
    "78848 0f8848478 0000"  # 54 6
    "fc04081020 20200000"  # 55 7
    "788484788484780000"  # 56 8
    "7884847c040478 0000"  # 57 9
    "000030300030300000"  # 58 :
    "000030300030304000"  # 59 ;
    "081020402010080000"  # 60 <
    "0000fc00fc00000000"  # 61 =
    "402010081020400000"  # 62 >
    "788404183000300000"  # 63 ?
    "7884b4b4b080780000"  # 64 @
    "304884 84fc84840000"  # 65 A
    "f88484f88484f80000"  # 66 B
    "788480808084780000"  # 67 C
    "f08884848488f00000"  # 68 D
    "fc8080f88080fc0000"  # 69 E
    "fc8080f88080800000"  # 70 F
    "788480 9c8484780000"  # 71 G
    "84848 4fc848484 0000"  # 72 H
    "783030303030780000"  # 73 I
    "1c0808080888700000"  # 74 J
    "848890e09088840000"  # 75 K
    "8080808080 80fc0000"  # 76 L
    "84ccb4848484840000"  # 77 M
    "84c4a4948c84840000"  # 78 N
    "788484848484780000"  # 79 O
    "f88484f88080800000"  # 80 P
    "788484849488740000"  # 81 Q
    "f88484f89088840000"  # 82 R
    "788480780484780000"  # 83 S
    "fc30303030 30300000"  # 84 T
    "848484848484780000"  # 85 U
    "848484844848300000"  # 86 V
    "84848 4b4b4cc480000"  # 87 W
    "848448304884840000"  # 88 X
    "848448303030300000"  # 89 Y
    "fc04083040 80fc0000"  # 90 Z
    "704040404040700000"  # 91 [
    "804020100804000000"  # 92 backslash
    "380808080808380000"  # 93 ]
    "304800000000000000"  # 94 ^
    "0000000000 0000fc00"  # 95 _
    "402000000000000000"  # 96 `
    "0000780 47c847c0000"  # 97 a
    "8080f88484 84f80000"  # 98 b
    "000078848084780000"  # 99 c
    "04047c848484 7c0000"  # 100 d
    "00007884fc80780000"  # 101 e
    "384040f04040400000"  # 102 f
    "00007c84847c047800"  # 103 g
    "8080f88484 84840000"  # 104 h
    "300070303030780000"  # 105 i
    "080018080808887000"  # 106 j
    "808088 90e090880000"  # 107 k
    "703030303030780000"  # 108 l
    "0000d8b4b484840000"  # 109 m
    "0000f88484 84840000"  # 110 n
    "000078848484780000"  # 111 o
    "0000f88484f8808000"  # 112 p
    "00007c84847c040400"  # 113 q
    "0000b8c08080800000"  # 114 r
    "000078807804780000"  # 115 s
    "4040f04040 40380000"  # 116 t
    "0000848484847c0000"  # 117 u
    "000084848448300000"  # 118 v
    "00008484b4b4480000"  # 119 w
    "000084483048840000"  # 120 x
    "00008484847c047800"  # 121 y
    "0000fc083040fc0000"  # 122 z
    "182020402020180000"  # 123 {
    "303030303030300000"  # 124 |
    "602020102020600000"  # 125 }
    "000000649800000000"  # 126 ~
)
_FONT_DATA = bytes.fromhex(_FONT_HEX.replace(" ", ""))


def _bmp_glyph(ch):
    """Get bitmap rows for a character (6 wide, 9 tall)."""
    code = ord(ch)
    if code < 32 or code > 126:
        code = ord('?')
    idx = (code - 32) * _FONT_H
    return _FONT_DATA[idx:idx + _FONT_H]


# ═══════════════════════════════════════════════════════════════════════
# FreeType ctypes wrapper (optional, for nicer text)
# ═══════════════════════════════════════════════════════════════════════

class _FTVector(ctypes.Structure):
    _fields_ = [('x', ctypes.c_long), ('y', ctypes.c_long)]

class _FTBBox(ctypes.Structure):
    _fields_ = [('xMin', ctypes.c_long), ('yMin', ctypes.c_long),
                ('xMax', ctypes.c_long), ('yMax', ctypes.c_long)]

class _FTGeneric(ctypes.Structure):
    _fields_ = [('data', ctypes.c_void_p), ('finalizer', ctypes.c_void_p)]

class _FTMetrics(ctypes.Structure):
    _fields_ = [(n, ctypes.c_long) for n in
                ('width', 'height', 'horiBearingX', 'horiBearingY',
                 'horiAdvance', 'vertBearingX', 'vertBearingY', 'vertAdvance')]

class _FTBitmap(ctypes.Structure):
    _fields_ = [
        ('rows', ctypes.c_uint), ('width', ctypes.c_uint),
        ('pitch', ctypes.c_int), ('buffer', ctypes.POINTER(ctypes.c_ubyte)),
        ('num_grays', ctypes.c_ushort), ('pixel_mode', ctypes.c_ubyte),
        ('palette_mode', ctypes.c_ubyte), ('palette', ctypes.c_void_p),
    ]

class _FTGlyphSlot(ctypes.Structure):
    _fields_ = [
        ('library', ctypes.c_void_p), ('face', ctypes.c_void_p),
        ('next', ctypes.c_void_p), ('glyph_index', ctypes.c_uint),
        ('generic', _FTGeneric), ('metrics', _FTMetrics),
        ('linearHoriAdvance', ctypes.c_long), ('linearVertAdvance', ctypes.c_long),
        ('advance', _FTVector), ('format', ctypes.c_ulong),
        ('bitmap', _FTBitmap),
        ('bitmap_left', ctypes.c_int), ('bitmap_top', ctypes.c_int),
    ]

class _FTFaceRec(ctypes.Structure):
    _fields_ = [
        ('num_faces', ctypes.c_long), ('face_index', ctypes.c_long),
        ('face_flags', ctypes.c_long), ('style_flags', ctypes.c_long),
        ('num_glyphs', ctypes.c_long),
        ('family_name', ctypes.c_char_p), ('style_name', ctypes.c_char_p),
        ('num_fixed_sizes', ctypes.c_int), ('available_sizes', ctypes.c_void_p),
        ('num_charmaps', ctypes.c_int), ('charmaps', ctypes.c_void_p),
        ('generic', _FTGeneric), ('bbox', _FTBBox),
        ('units_per_EM', ctypes.c_ushort),
        ('ascender', ctypes.c_short), ('descender', ctypes.c_short),
        ('height', ctypes.c_short),
        ('max_advance_width', ctypes.c_short), ('max_advance_height', ctypes.c_short),
        ('underline_position', ctypes.c_short), ('underline_thickness', ctypes.c_short),
        ('glyph', ctypes.POINTER(_FTGlyphSlot)),
        ('size', ctypes.c_void_p), ('charmap', ctypes.c_void_p),
    ]

FT_LOAD_RENDER = 4


class FreetypeFont:
    """Render text using the system's libfreetype via ctypes."""

    def __init__(self, lib, face_ptr, pixel_size):
        self._lib = lib
        self._face = face_ptr
        self._size = pixel_size
        lib.FT_Set_Pixel_Sizes(face_ptr, 0, pixel_size)

    def text_width(self, text):
        w = 0
        for ch in text:
            err = self._lib.FT_Load_Char(self._face, ord(ch), FT_LOAD_RENDER)
            if err:
                continue
            g = self._face.contents.glyph.contents
            w += g.advance.x >> 6
        return w

    def draw(self, img, x, y, text, color=BLACK):
        """Draw text onto Image at (x, y) baseline position."""
        pen_x = int(x)
        for ch in text:
            err = self._lib.FT_Load_Char(self._face, ord(ch), FT_LOAD_RENDER)
            if err:
                continue
            g = self._face.contents.glyph.contents
            bmp = g.bitmap
            bx = pen_x + g.bitmap_left
            by = int(y) - g.bitmap_top
            for row in range(bmp.rows):
                for col in range(bmp.width):
                    alpha = bmp.buffer[row * bmp.pitch + col]
                    if alpha > 0:
                        px = bx + col
                        py = by + row
                        if 0 <= px < img.w and 0 <= py < img.h:
                            old = img.px[py * img.w + px]
                            blended = int(old * (1 - alpha / 255) + color * (alpha / 255))
                            img.px[py * img.w + px] = max(0, min(255, blended))
            pen_x += g.advance.x >> 6
        return pen_x - int(x)


def _find_font_file():
    """Search for a TTF font on the device."""
    search = [
        "/usr/share/fonts/ttf",
        "/usr/share/fonts",
        "/usr/share/remarkable/fonts",
        "/usr/share/fonts/truetype",
        "/usr/share/fonts/TTF",
    ]
    preferred = ["notosans", "noto", "dejavu", "liberation", "droid", "roboto"]
    found = []
    for d in search:
        if not os.path.isdir(d):
            continue
        for root, _, files in os.walk(d):
            for f in files:
                if f.lower().endswith(('.ttf', '.otf')):
                    found.append(os.path.join(root, f))
    # prefer regular weight
    for pref in preferred:
        for f in found:
            name = os.path.basename(f).lower()
            if pref in name and 'bold' not in name and 'italic' not in name:
                return f
    # any font
    for f in found:
        name = os.path.basename(f).lower()
        if 'bold' not in name and 'italic' not in name:
            return f
    return found[0] if found else None


def _find_bold_font():
    """Search for a bold TTF font."""
    search = ["/usr/share/fonts/ttf", "/usr/share/fonts", "/usr/share/fonts/truetype"]
    preferred = ["notosans", "noto", "dejavu", "liberation", "droid", "roboto"]
    found = []
    for d in search:
        if not os.path.isdir(d):
            continue
        for root, _, files in os.walk(d):
            for f in files:
                if f.lower().endswith(('.ttf', '.otf')) and 'bold' in f.lower():
                    found.append(os.path.join(root, f))
    for pref in preferred:
        for f in found:
            if pref in os.path.basename(f).lower() and 'italic' not in f.lower():
                return f
    return found[0] if found else None


def try_load_freetype():
    """Try to load FreeType and return (lib, ft_lib_ptr) or None."""
    for name in ["libfreetype.so.6", "libfreetype.so", "freetype"]:
        try:
            ft = ctypes.CDLL(name)
            ft.FT_Init_FreeType.restype = ctypes.c_int
            ft.FT_Init_FreeType.argtypes = [ctypes.POINTER(ctypes.c_void_p)]
            ft.FT_New_Face.restype = ctypes.c_int
            ft.FT_New_Face.argtypes = [ctypes.c_void_p, ctypes.c_char_p,
                                       ctypes.c_long, ctypes.POINTER(ctypes.POINTER(_FTFaceRec))]
            ft.FT_Set_Pixel_Sizes.restype = ctypes.c_int
            ft.FT_Set_Pixel_Sizes.argtypes = [ctypes.POINTER(_FTFaceRec), ctypes.c_uint, ctypes.c_uint]
            ft.FT_Load_Char.restype = ctypes.c_int
            ft.FT_Load_Char.argtypes = [ctypes.POINTER(_FTFaceRec), ctypes.c_ulong, ctypes.c_int]
            lib_ptr = ctypes.c_void_p()
            if ft.FT_Init_FreeType(ctypes.byref(lib_ptr)) != 0:
                continue
            return ft, lib_ptr
        except OSError:
            continue
    return None


def make_ft_font(ft, lib_ptr, font_path, size):
    """Create a FreetypeFont from a font path and size."""
    face = ctypes.POINTER(_FTFaceRec)()
    err = ft.FT_New_Face(lib_ptr, font_path.encode(), 0, ctypes.byref(face))
    if err != 0:
        return None
    return FreetypeFont(ft, face, size)


# ═══════════════════════════════════════════════════════════════════════
# Bitmap font renderer (fallback)
# ═══════════════════════════════════════════════════════════════════════

class BitmapFont:
    def __init__(self, scale=3):
        self.scale = scale

    def text_width(self, text):
        return len(text) * (_FONT_W + 1) * self.scale

    def draw(self, img, x, y, text, color=BLACK):
        """Draw text at (x, y) top-left position."""
        cx = int(x)
        s = self.scale
        for ch in text:
            rows = _bmp_glyph(ch)
            for row_idx, byte in enumerate(rows):
                for col in range(6):
                    if byte & (0x80 >> col):
                        sx, sy = cx + col * s, int(y) + row_idx * s
                        img.rect(sx, sy, s, s, color)
            cx += (_FONT_W + 1) * s
        return cx - int(x)


# ═══════════════════════════════════════════════════════════════════════
# Font manager — picks FreeType or bitmap
# ═══════════════════════════════════════════════════════════════════════

class FontSet:
    """Provides title, heading, body, small, italic fonts."""

    def __init__(self):
        self.use_ft = False
        result = try_load_freetype()
        if result:
            ft, lib_ptr = result
            font_path = _find_font_file()
            bold_path = _find_bold_font() or font_path
            if font_path:
                self.title = make_ft_font(ft, lib_ptr, bold_path, 64)
                self.heading = make_ft_font(ft, lib_ptr, bold_path, 36)
                self.body = make_ft_font(ft, lib_ptr, font_path, 28)
                self.time = make_ft_font(ft, lib_ptr, bold_path, 26)
                self.small = make_ft_font(ft, lib_ptr, font_path, 22)
                if all([self.title, self.heading, self.body, self.time, self.small]):
                    self.use_ft = True
                    print("  Using FreeType: " + font_path)
                    return

        print("  Using bitmap font (FreeType not available)")
        self.title = BitmapFont(scale=5)
        self.heading = BitmapFont(scale=3)
        self.body = BitmapFont(scale=3)
        self.time = BitmapFont(scale=3)
        self.small = BitmapFont(scale=2)

    def draw(self, font, img, x, y, text, color=BLACK):
        if self.use_ft:
            # FreeType: y is baseline; adjust from top-left
            baseline_y = y + int(font._size * 0.8)
            return font.draw(img, x, baseline_y, text, color)
        else:
            return font.draw(img, x, y, text, color)


# ═══════════════════════════════════════════════════════════════════════
# Weather (Open-Meteo, no API key needed)
# ═══════════════════════════════════════════════════════════════════════

import json

def fetch_weather(lat=WEATHER_LAT, lon=WEATHER_LON):
    """Fetch current weather from Open-Meteo. Returns dict or None."""
    url = (
        "https://api.open-meteo.com/v1/forecast?"
        "latitude={}&longitude={}"
        "&current=temperature_2m,apparent_temperature,relative_humidity_2m,"
        "weather_code,wind_speed_10m,wind_direction_10m,pressure_msl,"
        "cloud_cover,precipitation"
        "&daily=temperature_2m_max,temperature_2m_min,weather_code,"
        "sunrise,sunset,uv_index_max,precipitation_sum"
        "&timezone=Europe%2FBudapest&forecast_days=1"
    ).format(lat, lon)
    try:
        ctx = ssl._create_unverified_context()
        req = urllib.request.Request(url, headers={"User-Agent": "remarkable-calendar/1.0"})
        with urllib.request.urlopen(req, timeout=15, context=ctx) as resp:
            return json.loads(resp.read().decode())
    except Exception as e:
        print("Weather fetch failed: " + str(e), file=sys.stderr)
        return None


def _weather_description(code):
    """WMO weather code to description."""
    table = {
        0: "Clear sky", 1: "Mainly clear", 2: "Partly cloudy", 3: "Overcast",
        45: "Foggy", 48: "Icy fog",
        51: "Light drizzle", 53: "Drizzle", 55: "Heavy drizzle",
        61: "Light rain", 63: "Rain", 65: "Heavy rain",
        66: "Freezing rain", 67: "Heavy freezing rain",
        71: "Light snow", 73: "Snow", 75: "Heavy snow", 77: "Snow grains",
        80: "Light showers", 81: "Showers", 82: "Heavy showers",
        85: "Light snow showers", 86: "Heavy snow showers",
        95: "Thunderstorm", 96: "Thunderstorm w/ hail", 99: "Heavy thunderstorm",
    }
    return table.get(code, "Unknown")


def _weather_icon_type(code):
    """WMO code to icon type: sun, partly, cloud, rain, snow, storm."""
    if code <= 1:
        return "sun"
    elif code <= 2:
        return "partly"
    elif code <= 3:
        return "cloud"
    elif code <= 48:
        return "cloud"  # fog
    elif code <= 67:
        return "rain"
    elif code <= 77:
        return "snow"
    elif code <= 82:
        return "rain"
    elif code <= 86:
        return "snow"
    else:
        return "storm"


# ─── Pixel art weather icons ──────────────────────────────────────
# '#' = dark, '+' = medium gray, '.' = light gray, ' ' = transparent

def _draw_weather_icon(img, x, y, icon_type, scale=10):
    """Draw a weather icon at (x,y) with given scale."""
    icons = {
        "sun": [
            "        ##        ",
            "    +   ##   +    ",
            "     +  ##  +     ",
            "  +   #++++#   +  ",
            "   + ########+    ",
            "    +#########+   ",
            "   ############   ",
            "  +############+  ",
            "###+##############",
            "###+##############",
            "  +############+  ",
            "   ############   ",
            "    +#########+   ",
            "   + ########+    ",
            "  +   #++++#   +  ",
            "     +  ##  +     ",
            "    +   ##   +    ",
            "        ##        ",
        ],
        "partly": [
            "          ##        ",
            "      +   ##   +    ",
            "       + ++++#      ",
            "        ######+     ",
            "       ########     ",
            "   ##  #########    ",
            "  ####  ########    ",
            " ######+########    ",
            " ####+++.+####      ",
            "####......+####     ",
            "###........####     ",
            "###........####     ",
            "####......#####     ",
            " ####+++.######     ",
            "  #############     ",
            "   ###########      ",
            "    #########       ",
            "                    ",
        ],
        "cloud": [
            "                    ",
            "       ####         ",
            "     ########       ",
            "    ##########      ",
            "   ###++++#####     ",
            "   ##......####     ",
            "  ##........#### #  ",
            " ###........#######",
            "####........########",
            "####........########",
            "####........########",
            " ###........####### ",
            "  ##........####    ",
            "   ##......####     ",
            "    ##+++#####      ",
            "     ########       ",
            "       ####         ",
            "                    ",
        ],
        "rain": [
            "       ####         ",
            "     ########       ",
            "    ##########      ",
            "   ############     ",
            "  ####++++++##### # ",
            " ####..........#####",
            "#####..........#####",
            " ####..........#### ",
            "  ####++++++#####   ",
            "   ############     ",
            "    ##########      ",
            "     ########       ",
            "      #  #  #       ",
            "     #  #  #        ",
            "      #  #  #       ",
            "     #  #  #        ",
            "      #  #          ",
            "                    ",
        ],
        "snow": [
            "       ####         ",
            "     ########       ",
            "    ##########      ",
            "   ############     ",
            "  ####++++++##### # ",
            " ####..........#####",
            "#####..........#####",
            " ####..........#### ",
            "  ####++++++#####   ",
            "   ############     ",
            "    ##########      ",
            "     ########       ",
            "      +  +  +       ",
            "    +   +   +       ",
            "      +  +  +       ",
            "    +   +   +       ",
            "      +  +          ",
            "                    ",
        ],
        "storm": [
            "       ####         ",
            "     ########       ",
            "    ##########      ",
            "   ############     ",
            "  ####++++++##### # ",
            " ####..........#####",
            "#####..........#####",
            " ####..........#### ",
            "  ####++++++#####   ",
            "   ############     ",
            "    ##########      ",
            "     #####          ",
            "        ###         ",
            "       ##           ",
            "      #####         ",
            "        ##          ",
            "       ##           ",
            "      ##            ",
        ],
    }
    art = icons.get(icon_type, icons["cloud"])
    for ri, row in enumerate(art):
        for ci, ch in enumerate(row):
            if ch == '#':
                img.rect(x + ci * scale, y + ri * scale, scale, scale, DGRAY)
            elif ch == '+':
                img.rect(x + ci * scale, y + ri * scale, scale, scale, AGRAY)
            elif ch == '.':
                img.rect(x + ci * scale, y + ri * scale, scale, scale, MGRAY)



# ═══════════════════════════════════════════════════════════════════════
# ICS parser
# ═══════════════════════════════════════════════════════════════════════

def fetch_ics(url, timeout=30):
    ctx = ssl.create_default_context()
    try:
        ctx.check_hostname = True
        ctx.verify_mode = ssl.CERT_REQUIRED
    except Exception:
        ctx = ssl._create_unverified_context()
    req = urllib.request.Request(url, headers={"User-Agent": "remarkable-calendar/1.0"})
    with urllib.request.urlopen(req, timeout=timeout, context=ctx) as resp:
        return resp.read().decode("utf-8", errors="replace")


# ═══════════════════════════════════════════════════════════════════════
# CalDAV (Nextcloud): every calendar of the account
# ═══════════════════════════════════════════════════════════════════════

_NS = {"d": "DAV:", "c": "urn:ietf:params:xml:ns:caldav",
       "cs": "http://calendarserver.org/ns/"}

_PROPFIND = b"""<?xml version="1.0" encoding="utf-8"?>
<d:propfind xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav"
            xmlns:cs="http://calendarserver.org/ns/">
  <d:prop><d:displayname/><d:resourcetype/>
    <c:supported-calendar-component-set/><cs:source/></d:prop>
</d:propfind>"""

# The server expands recurring events itself (RRULE, EXDATE, moved
# occurrences); the occurrences come back in UTC.
_REPORT = """<?xml version="1.0" encoding="utf-8"?>
<c:calendar-query xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav">
  <d:prop><c:calendar-data><c:expand start="{s}" end="{e}"/></c:calendar-data></d:prop>
  <c:filter><c:comp-filter name="VCALENDAR"><c:comp-filter name="VEVENT">
    <c:time-range start="{s}" end="{e}"/>
  </c:comp-filter></c:comp-filter></c:filter>
</c:calendar-query>"""


def _dav(url, method, auth, body, depth, timeout=30):
    req = urllib.request.Request(url, data=body, method=method, headers={
        "Authorization": "Basic " + auth,
        "Depth": depth,
        "Content-Type": "application/xml; charset=utf-8",
        "User-Agent": "remarkable-calendar/1.0",
    })
    with urllib.request.urlopen(req, timeout=timeout,
                                context=ssl.create_default_context()) as resp:
        return ET.fromstring(resp.read())


def fetch_caldav(home_url, user, password, start_date, end_date):
    """Return the ICS text of every event calendar under home_url
    (e.g. https://cloud/remote.php/dav/calendars/<user>/) between the dates.
    Subscribed (webcal) calendars are fetched from their source URL."""
    auth = base64.b64encode((user + ":" + password).encode()).decode()
    home_url = home_url.rstrip("/") + "/"
    s = start_date.strftime("%Y%m%dT000000Z")
    # One extra day so that late-evening local events still fall in range.
    e = (end_date + datetime.timedelta(days=2)).strftime("%Y%m%dT000000Z")
    report = _REPORT.format(s=s, e=e).encode()

    texts = []
    for resp in _dav(home_url, "PROPFIND", auth, _PROPFIND, "1").findall("d:response", _NS):
        href = resp.findtext("d:href", "", _NS)
        prop = resp.find("d:propstat/d:prop", _NS)
        if prop is None:
            continue
        name = prop.findtext("d:displayname", "", _NS) or href
        rtype = prop.find("d:resourcetype", _NS)
        url = urllib.parse.urljoin(home_url, href)
        try:
            if rtype is not None and rtype.find("cs:subscribed", _NS) is not None:
                src = prop.findtext("cs:source/d:href", "", _NS)
                if src:
                    texts.append(fetch_ics(src.replace("webcal://", "https://", 1)))
                    print("  calendar: " + name + " (subscription)")
                continue
            if rtype is None or rtype.find("c:calendar", _NS) is None:
                continue
            comps = prop.find("c:supported-calendar-component-set", _NS)
            if comps is not None and len(comps) and not any(
                    c.get("name") == "VEVENT" for c in comps):
                continue  # task lists etc.
            n = 0
            for cd in _dav(url, "REPORT", auth, report, "1").iter(
                    "{urn:ietf:params:xml:ns:caldav}calendar-data"):
                if cd.text:
                    texts.append(cd.text)
                    n += 1
            print("  calendar: {} ({} events)".format(name, n))
        except Exception as ex:
            # One broken calendar must not blank the whole screen.
            print("  calendar: {} failed: {}".format(name, ex), file=sys.stderr)
    return "\n".join(texts)


def _unfold(text):
    return re.sub(r"\r?\n[ \t]", "", text)


def _parse_dt(value):
    if ":" in value:
        value = value.rsplit(":", 1)[-1]
    value = value.strip()
    utc = value.endswith("Z")
    value = value.rstrip("Z")
    if "T" in value:
        dt = datetime.datetime.strptime(value, "%Y%m%dT%H%M%S")
        if utc:  # convert to the device's local time (naive)
            dt = dt.replace(tzinfo=datetime.timezone.utc).astimezone().replace(tzinfo=None)
        return dt
    if len(value) >= 8:
        return datetime.date(int(value[:4]), int(value[4:6]), int(value[6:8]))
    return None


def _decode(value):
    return value.replace("\\n", " ").replace("\\N", " ").replace("\\,", ",").replace("\\;", ";").replace("\\\\", "\\").strip()


def _parse_rrule(s):
    parts = {}
    for tok in s.split(";"):
        if "=" in tok:
            k, v = tok.split("=", 1)
            parts[k.upper()] = v
    return parts


def _expand_recurring(event, start, end):
    rrule = event.get("rrule")
    if not rrule:
        return [event]
    parts = _parse_rrule(rrule)
    freq = parts.get("FREQ", "")
    interval = int(parts.get("INTERVAL", "1"))
    count = int(parts["COUNT"]) if "COUNT" in parts else None
    until = None
    if "UNTIL" in parts:
        until = _parse_dt(parts["UNTIL"])
        if isinstance(until, datetime.datetime):
            until = until.date()

    dt_start = event["dtstart"]
    is_dt = isinstance(dt_start, datetime.datetime)
    base = dt_start.date() if is_dt else dt_start

    dt_end = event.get("dtend")
    if dt_end:
        if isinstance(dt_end, datetime.datetime) and is_dt:
            dur = dt_end - dt_start
        else:
            dur = ((dt_end if isinstance(dt_end, datetime.date) else dt_end.date()) - base)
    else:
        dur = datetime.timedelta(days=1) if not is_dt else datetime.timedelta(hours=1)

    results = []
    cur = base
    n = 0
    for _ in range(1000):
        if cur > end:
            break
        if until and cur > until:
            break
        if count is not None and n >= count:
            break
        if cur >= start:
            occ = dict(event)
            if is_dt:
                occ["dtstart"] = datetime.datetime.combine(cur, dt_start.time())
                occ["dtend"] = occ["dtstart"] + dur
            else:
                occ["dtstart"] = cur
                occ["dtend"] = cur + dur
            occ.pop("rrule", None)
            results.append(occ)
        n += 1
        if freq == "DAILY":
            cur += datetime.timedelta(days=interval)
        elif freq == "WEEKLY":
            cur += datetime.timedelta(weeks=interval)
        elif freq == "MONTHLY":
            m = cur.month + interval
            y = cur.year + (m - 1) // 12
            m = (m - 1) % 12 + 1
            cur = cur.replace(year=y, month=m, day=min(cur.day, 28))
        elif freq == "YEARLY":
            try:
                cur = cur.replace(year=cur.year + interval)
            except ValueError:
                cur = cur.replace(year=cur.year + interval, day=28)
        else:
            break
    return results


def parse_ics(text, start_date, end_date):
    text = _unfold(text)
    events = []
    in_ev = False
    cur = {}
    for line in text.splitlines():
        line = line.strip()
        if line == "BEGIN:VEVENT":
            in_ev = True
            cur = {}
        elif line == "END:VEVENT" and in_ev:
            in_ev = False
            if "dtstart" in cur and "summary" in cur:
                for evt in _expand_recurring(cur, start_date, end_date):
                    dt = evt["dtstart"]
                    evt["all_day"] = not isinstance(dt, datetime.datetime)
                    d = dt.date() if isinstance(dt, datetime.datetime) else dt
                    if start_date <= d <= end_date:
                        events.append(evt)
        elif in_ev:
            if ":" in line:
                key_part = line[:line.index(":")]
                val = line[line.index(":") + 1:]
            else:
                continue
            key = key_part.split(";")[0].upper()
            if key == "SUMMARY":
                cur["summary"] = _decode(val)
            elif key == "DTSTART":
                cur["dtstart"] = _parse_dt(val)
            elif key == "DTEND":
                cur["dtend"] = _parse_dt(val)
            elif key == "LOCATION":
                cur["location"] = _decode(val)
            elif key == "DESCRIPTION":
                cur["description"] = _decode(val)
            elif key == "RRULE":
                cur["rrule"] = val

    def sortk(e):
        dt = e["dtstart"]
        if isinstance(dt, datetime.date) and not isinstance(dt, datetime.datetime):
            return datetime.datetime.combine(dt, datetime.time.min)
        return dt
    events.sort(key=sortk)
    return events


# ═══════════════════════════════════════════════════════════════════════
# Calendar renderer
# ═══════════════════════════════════════════════════════════════════════

def _truncate(fonts, font, text, max_w):
    """Truncate text to fit within max_w pixels."""
    if font.text_width(text) <= max_w:
        return text
    while len(text) > 1 and font.text_width(text + "...") > max_w:
        text = text[:-1]
    return text.rstrip() + "..."


def _sanitize(text, fonts=None):
    """Replace non-ASCII characters with ASCII equivalents (bitmap font only)."""
    if fonts is not None and fonts.use_ft:
        return text
    replacements = {
        '\u2013': '-', '\u2014': '-', '\u2018': "'", '\u2019': "'",
        '\u201c': '"', '\u201d': '"', '\u2026': '...', '\u00e9': 'e',
        '\u00e8': 'e', '\u00e0': 'a', '\u00f6': 'o', '\u00fc': 'u',
        '\u00e1': 'a', '\u00ed': 'i', '\u00f3': 'o', '\u00fa': 'u',
        '\u00f1': 'n', '\u00e4': 'a', '\u00df': 'ss',
        '\u0151': 'o', '\u0171': 'u', '\u00c1': 'A', '\u00c9': 'E',
        '\u00cd': 'I', '\u00d3': 'O', '\u00d6': 'O', '\u0150': 'O',
        '\u00da': 'U', '\u00dc': 'U', '\u0170': 'U',
    }
    for k, v in replacements.items():
        text = text.replace(k, v)
    # Remove any remaining non-ASCII
    return ''.join(c if ord(c) < 128 else '?' for c in text)


def _draw_temp(fonts, img, x, y, temp, font, color):
    """Draw temperature with degree symbol (little circle) + C. Returns total width."""
    num = "{:.0f}".format(temp)
    w = fonts.draw(font, img, x, y, num, color)
    # Draw degree symbol as a small circle
    if fonts.use_ft:
        r = max(2, int(font._size * 0.08))
        cx = x + w + r + 2
        cy = y + int(font._size * 0.25)
    else:
        r = max(2, font.scale)
        cx = x + w + r + 2
        cy = y + r + 2
    # Draw ring (filled circle minus smaller filled circle)
    for dy in range(-r - 1, r + 2):
        for dx in range(-r - 1, r + 2):
            dist = (dx * dx + dy * dy) ** 0.5
            if r - 1.5 <= dist <= r + 1:
                img.pixel(cx + dx, cy + dy, color)
    w2 = r * 2 + 5
    w3 = fonts.draw(font, img, x + w + w2, y, "C", color)
    return w + w2 + w3


def _draw_sleepy_ghost(img, x, y):
    """Draw a cute sleeping ghost with zzz. (x, y) = top-left of ghost."""
    ghost = [
        "      ########      ",
        "    ############    ",
        "   ##############   ",
        "  ################  ",
        "  ################  ",
        "  ###---####---###  ",
        "  ###---####---###  ",
        "  ################  ",
        "  ################  ",
        "  #####......#####  ",
        "  ################  ",
        "  ################  ",
        "  ################  ",
        "  ################  ",
        "  ################  ",
        "  ################  ",
        "  ################  ",
        "  ## ### ## ### ##  ",
        "   #  ##  ##  ##   ",
        "    #  #  ##  #    ",
    ]
    s = 6  # scale
    tone_body = DGRAY + 20
    tone_eye = MGRAY - 10
    tone_mouth = MGRAY
    for row_i, row in enumerate(ghost):
        for col_i, ch in enumerate(row):
            if ch == '#':
                img.rect(x + col_i * s, y + row_i * s, s, s, tone_body)
            elif ch == '-':
                img.rect(x + col_i * s, y + row_i * s, s, s, tone_eye)
            elif ch == '.':
                img.rect(x + col_i * s, y + row_i * s, s, s, tone_mouth)

    # "zzz" floating above the ghost
    zx = x + 20 * s + 8
    zy = y - 16
    _draw_zzz(img, zx, zy, tone_body)


def _draw_zzz(img, x, y, color):
    """Draw three z's getting bigger as they float up."""
    z = ["###", "..#", ".#.", "#..", "###"]

    # Small z
    s = 3
    for ri, row in enumerate(z):
        for ci, ch in enumerate(row):
            if ch == '#':
                img.rect(x + 36 + ci * s, y - 50 + ri * s, s, s, min(255, color + 50))

    # Medium z
    s = 4
    for ri, row in enumerate(z):
        for ci, ch in enumerate(row):
            if ch == '#':
                img.rect(x + 16 + ci * s, y - 24 + ri * s, s, s, min(255, color + 30))

    # Large z
    s = 5
    for ri, row in enumerate(z):
        for ci, ch in enumerate(row):
            if ch == '#':
                img.rect(x + ci * s, y + 6 + ri * s, s, s, color)



def render_calendar(events, today, output_path, days_to_show=DAYS_TO_SHOW,
                    w_lat=WEATHER_LAT, w_lon=WEATHER_LON, w_city=WEATHER_CITY):
    img = Image(SCREEN_W, SCREEN_H)
    fonts = FontSet()
    y = MARGIN

    # ── Header ──────────────────────────────────────────────────────
    img.hline(MARGIN, y, SCREEN_W - 2 * MARGIN, BLACK, 3)
    y += 16

    day_name = today.strftime("%A")
    fonts.draw(fonts.title, img, MARGIN, y, day_name, BLACK)

    date_str = today.strftime("%B %d, %Y")
    dw = fonts.small.text_width(date_str)
    fonts.draw(fonts.small, img, SCREEN_W - MARGIN - dw, y + 10, date_str, DGRAY)
    y += 75

    img.hline(MARGIN, y, SCREEN_W - 2 * MARGIN, MGRAY, 2)
    y += 18

    # ── Group events by day ─────────────────────────────────────────
    days = {}
    for i in range(days_to_show):
        d = today + datetime.timedelta(days=i)
        days[d] = []
    for evt in events:
        dt = evt["dtstart"]
        d = dt.date() if isinstance(dt, datetime.datetime) else dt
        if d in days:
            days[d].append(evt)

    content_bottom = SCREEN_H - MARGIN - 40
    day_header_h = 44
    event_h = 38
    loc_h = 28
    gap = 14

    # ── Render each day ─────────────────────────────────────────────
    for day_date in sorted(days.keys()):
        day_events = days[day_date]
        if y > content_bottom - 70:
            break

        # Day header
        if day_date == today:
            img.rect(MARGIN, y, SCREEN_W - 2 * MARGIN, day_header_h, BLACK)
            label_color = WHITE
        else:
            img.rect(MARGIN, y, SCREEN_W - 2 * MARGIN, day_header_h, LGRAY)
            label_color = BLACK

        if day_date == today:
            label = "Today"
        elif day_date == today + datetime.timedelta(days=1):
            label = "Tomorrow"
        else:
            label = day_date.strftime("%A")
        date_suffix = day_date.strftime(" - %b %d")
        fonts.draw(fonts.heading, img, MARGIN + 14, y + 4, label + date_suffix, label_color)
        y += day_header_h

        # Events
        if not day_events:
            fonts.draw(fonts.body, img, MARGIN + 30, y + 5, "No events", AGRAY)
            y += event_h
        else:
            for evt in day_events:
                if y > content_bottom - event_h:
                    fonts.draw(fonts.body, img, MARGIN + 30, y + 2, "...", AGRAY)
                    y += event_h
                    break

                x = MARGIN + 30
                # Bullet
                img.circle(x + 4, y + 16, 4, DGRAY)
                x += 16

                # Time
                if evt["all_day"]:
                    time_str = "All day"
                else:
                    dt = evt["dtstart"]
                    time_str = dt.strftime("%H:%M")
                    dtend = evt.get("dtend")
                    if isinstance(dtend, datetime.datetime):
                        time_str += " - " + dtend.strftime("%H:%M")
                tw = fonts.draw(fonts.time, img, x, y + 4, _sanitize(time_str, fonts), AGRAY)
                x += tw + 12

                # Summary
                summary = _sanitize(evt.get("summary", "(no title)"), fonts)
                max_w = SCREEN_W - MARGIN - x - 10
                summary = _truncate(fonts, fonts.body, summary, max_w)
                fonts.draw(fonts.body, img, x, y + 4, summary, BLACK)
                y += event_h

                # Location
                loc = evt.get("location", "")
                if loc and y < content_bottom - loc_h:
                    loc = _sanitize("@ " + loc, fonts)
                    max_w = SCREEN_W - MARGIN - (MARGIN + 60) - 10
                    loc = _truncate(fonts, fonts.small, loc, max_w)
                    fonts.draw(fonts.small, img, MARGIN + 60, y, loc, AGRAY)
                    y += loc_h

                # Description
                desc = evt.get("description", "")
                if desc and y < content_bottom - loc_h:
                    # Take first meaningful line, strip HTML tags
                    desc = re.sub(r'<[^>]+>', '', desc)
                    desc = desc.split('\n')[0].strip()
                    if desc:
                        desc = _sanitize(desc, fonts)
                        max_w = SCREEN_W - MARGIN - (MARGIN + 60) - 10
                        desc = _truncate(fonts, fonts.small, desc, max_w)
                        fonts.draw(fonts.small, img, MARGIN + 60, y, desc, AGRAY)
                        y += loc_h

        y += gap
        # Day separator
        if y < content_bottom:
            img.hline(MARGIN + 20, y - gap // 2, SCREEN_W - 2 * MARGIN - 40, LGRAY, 1)

    # ── Weather section ────────────────────────────────────────────
    y += 6
    img.hline(MARGIN, y, SCREEN_W - 2 * MARGIN, MGRAY, 2)
    y += 16

    weather = fetch_weather(w_lat, w_lon)
    if weather and "current" in weather:
        cur = weather["current"]
        code = cur.get("weather_code", 3)
        temp = cur.get("temperature_2m", 0)
        feels = cur.get("apparent_temperature", temp)
        humidity = cur.get("relative_humidity_2m", 0)
        wind = cur.get("wind_speed_10m", 0)
        wind_dir = cur.get("wind_direction_10m", 0)
        pressure = cur.get("pressure_msl", 0)
        cloud = cur.get("cloud_cover", 0)
        precip = cur.get("precipitation", 0)
        desc = _weather_description(code)
        icon_type = _weather_icon_type(code)

        daily = weather.get("daily", {})
        t_max = daily.get("temperature_2m_max", [None])[0]
        t_min = daily.get("temperature_2m_min", [None])[0]
        sunrise = daily.get("sunrise", [None])[0]
        sunset = daily.get("sunset", [None])[0]
        uv_max = daily.get("uv_index_max", [None])[0]
        precip_sum = daily.get("precipitation_sum", [None])[0]

        # Format sunrise/sunset to just HH:MM
        if sunrise:
            sunrise = sunrise.split("T")[-1][:5]
        if sunset:
            sunset = sunset.split("T")[-1][:5]

        # Wind direction as compass
        dirs = ["N", "NE", "E", "SE", "S", "SW", "W", "NW"]
        wind_compass = dirs[int((wind_dir + 22.5) / 45) % 8]

        # Draw weather icon on the left — big and recognizable
        icon_scale = 10
        icon_size = 16 * icon_scale
        _draw_weather_icon(img, MARGIN + 10, y + 4, icon_type, icon_scale)

        # Weather text to the right of the icon
        tx = MARGIN + icon_size + 50
        line_h = 34

        # Line 1: Description + city
        fonts.draw(fonts.heading, img, tx, y, desc, BLACK)
        # Display city with ö (FreeType handles it; bitmap falls back)
        city_display = w_city.replace("Budaors", "Buda\u00f6rs")
        if not fonts.use_ft:
            city_display = _sanitize(city_display)
        city_w = fonts.small.text_width(city_display)
        fonts.draw(fonts.small, img, SCREEN_W - MARGIN - city_w, y + 4, city_display, AGRAY)
        cy = y + 42

        # Line 2: Current temp — feels like temp
        tw = _draw_temp(fonts, img, tx, cy, temp, fonts.heading, BLACK)
        dash_x = tx + tw + 14
        fonts.draw(fonts.heading, img, dash_x, cy, " - ", DGRAY)
        dash_w = fonts.heading.text_width(" - ")
        fl_x = dash_x + dash_w
        fl_str = "Feels like "
        fw = fonts.draw(fonts.body, img, fl_x, cy + 4, fl_str, DGRAY)
        _draw_temp(fonts, img, fl_x + fw, cy + 4, feels, fonts.body, DGRAY)
        cy += 42

        # Line 3: High / Low
        if t_max is not None and t_min is not None:
            hw = fonts.draw(fonts.body, img, tx, cy, "High: ", DGRAY)
            hw2 = _draw_temp(fonts, img, tx + hw, cy, t_max, fonts.body, BLACK)
            lx = tx + hw + hw2 + 24
            lw = fonts.draw(fonts.body, img, lx, cy, "Low: ", DGRAY)
            _draw_temp(fonts, img, lx + lw, cy, t_min, fonts.body, BLACK)
        cy += line_h

        # Line 4: Humidity + Cloud cover
        fonts.draw(fonts.body, img, tx, cy,
                   "Humidity: {}%   Cloud cover: {}%".format(humidity, cloud), DGRAY)
        cy += line_h

        # Line 5: Wind
        fonts.draw(fonts.body, img, tx, cy,
                   "Wind: {:.0f} km/h {}   Pressure: {:.0f} hPa".format(wind, wind_compass, pressure), DGRAY)
        cy += line_h

        # Line 6: Sunrise / Sunset / UV
        parts = []
        if sunrise:
            parts.append("Sunrise: " + sunrise)
        if sunset:
            parts.append("Sunset: " + sunset)
        if uv_max is not None:
            parts.append("UV: {:.0f}".format(uv_max))
        if parts:
            fonts.draw(fonts.body, img, tx, cy, "   ".join(parts), DGRAY)
        cy += line_h

        # Line 7: Precipitation
        if precip_sum is not None and precip_sum > 0:
            fonts.draw(fonts.body, img, tx, cy,
                       "Precipitation today: {:.1f} mm".format(precip_sum), DGRAY)
            cy += line_h

        y = max(y + icon_size + 10, cy + 6)
    else:
        fonts.draw(fonts.body, img, MARGIN + 20, y, "Weather unavailable", AGRAY)
        y += 40

    # ── Ghost buddy ────────────────────────────────────────────────
    ghost_h = 20 * 6
    ghost_w = 20 * 6
    footer_y = SCREEN_H - MARGIN - 18
    available = footer_y - 20 - y
    if available > ghost_h + 10:
        ghost_x = SCREEN_W // 2 - ghost_w // 2
        ghost_y = y + (available - ghost_h) // 2
        _draw_sleepy_ghost(img, ghost_x, ghost_y)

    # ── Footer ──────────────────────────────────────────────────────
    img.hline(MARGIN, footer_y - 6, SCREEN_W - 2 * MARGIN, MGRAY, 1)
    fonts.draw(fonts.small, img, MARGIN, footer_y, "remarkable-calendar", AGRAY)
    now = datetime.datetime.now()
    footer = "Updated " + now.strftime("%Y-%m-%d %H:%M")
    fw = fonts.small.text_width(footer)
    fonts.draw(fonts.small, img, SCREEN_W - MARGIN - fw, footer_y, footer, AGRAY)

    # ── Save ────────────────────────────────────────────────────────
    img.save_png(output_path)
    print("Saved: " + output_path)


# ═══════════════════════════════════════════════════════════════════════
# Configuration
# ═══════════════════════════════════════════════════════════════════════

def load_config(path):
    cp = configparser.ConfigParser()
    cp.read_dict({"calendar": {
        "ics_url": "",
        "caldav_url": "",
        "caldav_user": "",
        "caldav_password": "",
        "output": DEFAULT_OUTPUT,
        "days": str(DAYS_TO_SHOW),
        "restart_xochitl": "false",
        "weather_city": WEATHER_CITY,
        "weather_lat": str(WEATHER_LAT),
        "weather_lon": str(WEATHER_LON),
    }})
    if os.path.exists(path):
        cp.read(path)
    else:
        print("Warning: config not found: " + path, file=sys.stderr)
    return cp["calendar"]


# ═══════════════════════════════════════════════════════════════════════
# Main
# ═══════════════════════════════════════════════════════════════════════

def main():
    import argparse
    p = argparse.ArgumentParser(description="ICS calendar suspend screen for reMarkable 2")
    p.add_argument("-c", "--config", default=DEFAULT_CONFIG)
    p.add_argument("-o", "--output", help="Output PNG path")
    p.add_argument("-u", "--url", help="ICS URL (overrides config)")
    p.add_argument("--no-restart", action="store_true")
    args = p.parse_args()

    cfg = load_config(args.config)
    ics_url = args.url or cfg.get("ics_url", "")
    output = args.output or cfg.get("output", DEFAULT_OUTPUT)
    days = int(cfg.get("days", str(DAYS_TO_SHOW)))
    restart = cfg.getboolean("restart_xochitl", False) and not args.no_restart
    w_city = cfg.get("weather_city", WEATHER_CITY)
    w_lat = float(cfg.get("weather_lat", str(WEATHER_LAT)))
    w_lon = float(cfg.get("weather_lon", str(WEATHER_LON)))

    caldav_url = cfg.get("caldav_url", "")
    caldav_user = cfg.get("caldav_user", "")
    caldav_password = cfg.get("caldav_password", "")

    if not ics_url and not caldav_url:
        print("Error: no calendar source. Set caldav_url (+ caldav_user, caldav_password) "
              "or ics_url in " + args.config + ", or use --url", file=sys.stderr)
        sys.exit(1)
    if caldav_url and not (caldav_user and caldav_password):
        print("Error: caldav_url needs caldav_user and caldav_password", file=sys.stderr)
        sys.exit(1)

    today = datetime.date.today()
    end = today + datetime.timedelta(days=days - 1)

    # A failed fetch exits without rendering, so the last good screen stays.
    texts = []
    try:
        if caldav_url:
            print("Fetching CalDAV: " + caldav_url)
            texts.append(fetch_caldav(caldav_url, caldav_user, caldav_password, today, end))
        if ics_url:
            print("Fetching: " + ics_url)
            texts.append(fetch_ics(ics_url))
    except Exception as e:
        print("Fetch error: " + str(e), file=sys.stderr)
        sys.exit(1)
    ics = "\n".join(texts)

    print("Parsing events {} to {}...".format(today, end))
    events = parse_ics(ics, today, end)
    print("Found {} events".format(len(events)))

    print("Rendering...")
    render_calendar(events, today, output, days, w_lat, w_lon, w_city)

    if restart:
        print("Restarting xochitl...")
        os.system("systemctl restart xochitl")

    print("Done!")


if __name__ == "__main__":
    main()
