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
import math
import os
import time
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

    def blend(self, x, y, v, a):
        """Mix colour v into pixel (x, y) with coverage a (0..1)."""
        if a <= 0 or not (0 <= x < self.w and 0 <= y < self.h):
            return
        i = y * self.w + x
        self.px[i] = v if a >= 1 else int(self.px[i] * (1 - a) + v * a)

    def disc(self, cx, cy, r, v):
        """Anti-aliased filled circle."""
        for y in range(int(cy - r - 1), int(cy + r + 2)):
            for x in range(int(cx - r - 1), int(cx + r + 2)):
                d = math.hypot(x + 0.5 - cx, y + 0.5 - cy)
                self.blend(x, y, v, min(1.0, r + 0.5 - d))

    def ellipse(self, cx, cy, rx, ry, v):
        """Anti-aliased filled ellipse (approximate edge coverage)."""
        rm = (rx + ry) / 2.0
        for y in range(int(cy - ry - 1), int(cy + ry + 2)):
            for x in range(int(cx - rx - 1), int(cx + rx + 2)):
                d = math.hypot((x + 0.5 - cx) / rx, (y + 0.5 - cy) / ry)
                self.blend(x, y, v, min(1.0, (1 - d) * rm + 0.5))

    def polygon(self, pts, v, ss=4):
        """Filled polygon, ss x ss supersampled for smooth edges."""
        xs, ys = [p[0] for p in pts], [p[1] for p in pts]
        n = len(pts)

        def inside(px, py):
            c = False
            for i in range(n):
                (x0, y0), (x1, y1) = pts[i], pts[i - 1]
                if (y0 > py) != (y1 > py) and px < (x1 - x0) * (py - y0) / (y1 - y0) + x0:
                    c = not c
            return c
        for y in range(int(min(ys)), int(max(ys)) + 1):
            for x in range(int(min(xs)), int(max(xs)) + 1):
                hits = sum(inside(x + (i + 0.5) / ss, y + (j + 0.5) / ss)
                           for i in range(ss) for j in range(ss))
                self.blend(x, y, v, hits / float(ss * ss))

    def arc(self, cx, cy, r, a0, a1, width, v, steps=12):
        """Thick arc from angle a0 to a1 (degrees, 0 = right, clockwise)."""
        pts = [(cx + r * math.cos(math.radians(a0 + (a1 - a0) * i / steps)),
                cy + r * math.sin(math.radians(a0 + (a1 - a0) * i / steps)))
               for i in range(steps + 1)]
        for (x0, y0), (x1, y1) in zip(pts, pts[1:]):
            self.line(x0, y0, x1, y1, width, v)

    def round_rect(self, x, y, w, h, r, v):
        self.rect(x + r, y, w - 2 * r, h, v)
        self.rect(x, y + r, w, h - 2 * r, v)
        for cx, cy in ((x + r, y + r), (x + w - r, y + r), (x + r, y + h - r), (x + w - r, y + h - r)):
            self.disc(cx, cy, r, v)

    def line(self, x0, y0, x1, y1, width, v):
        """Anti-aliased thick line with round caps."""
        r = width / 2.0
        dx, dy = x1 - x0, y1 - y0
        l2 = dx * dx + dy * dy or 1e-9
        for y in range(int(min(y0, y1) - r - 1), int(max(y0, y1) + r + 2)):
            for x in range(int(min(x0, x1) - r - 1), int(max(x0, x1) + r + 2)):
                px, py = x + 0.5, y + 0.5
                t = max(0.0, min(1.0, ((px - x0) * dx + (py - y0) * dy) / l2))
                d = math.hypot(px - x0 - t * dx, py - y0 - t * dy)
                self.blend(x, y, v, min(1.0, r + 0.5 - d))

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
        # Write next to the target and rename, so the sleep screen is
        # never a half-written file.
        tmp = path + ".tmp"
        with open(tmp, 'wb') as f:
            f.write(sig + ihdr + idat + iend)
            f.flush()
            os.fsync(f.fileno())
        os.replace(tmp, path)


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

class _FTVarAxis(ctypes.Structure):
    _fields_ = [('name', ctypes.c_char_p), ('minimum', ctypes.c_long),
                ('default', ctypes.c_long), ('maximum', ctypes.c_long),
                ('tag', ctypes.c_ulong), ('strid', ctypes.c_uint)]

class _FTMMVar(ctypes.Structure):
    _fields_ = [('num_axis', ctypes.c_uint), ('num_designs', ctypes.c_uint),
                ('num_namedstyles', ctypes.c_uint),
                ('axis', ctypes.POINTER(_FTVarAxis)), ('namedstyle', ctypes.c_void_p)]

FT_LOAD_RENDER = 4
_TAG_WGHT = 0x77676874  # 'wght'


def _set_weight(ft, face, weight):
    """Pick a weight on a variable font (the tablet ships only variable
    Noto fonts, no separate bold file). No-op for static fonts."""
    try:
        ft.FT_Get_MM_Var.argtypes = [ctypes.POINTER(_FTFaceRec),
                                     ctypes.POINTER(ctypes.POINTER(_FTMMVar))]
        ft.FT_Set_Var_Design_Coordinates.argtypes = [
            ctypes.POINTER(_FTFaceRec), ctypes.c_uint, ctypes.POINTER(ctypes.c_long)]
        mm = ctypes.POINTER(_FTMMVar)()
        if ft.FT_Get_MM_Var(face, ctypes.byref(mm)) != 0:
            return
        n = mm.contents.num_axis
        coords = (ctypes.c_long * n)()
        for i in range(n):
            a = mm.contents.axis[i]
            if a.tag == _TAG_WGHT:
                coords[i] = max(a.minimum, min(a.maximum, weight << 16))
            else:
                coords[i] = a.default
        ft.FT_Set_Var_Design_Coordinates(face, n, coords)
    except Exception:
        pass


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
    # prefer a regular, proportional (not monospace) font
    found.sort()
    for pref in preferred:
        for f in found:
            name = os.path.basename(f).lower()
            if (pref in name and 'bold' not in name and 'italic' not in name
                    and 'mono' not in name):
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
            name = os.path.basename(f).lower()
            if pref in name and 'italic' not in name and 'mono' not in name:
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


def make_ft_font(ft, lib_ptr, font_path, size, weight=400):
    """Create a FreetypeFont from a font path, pixel size and weight."""
    face = ctypes.POINTER(_FTFaceRec)()
    err = ft.FT_New_Face(lib_ptr, font_path.encode(), 0, ctypes.byref(face))
    if err != 0:
        return None
    _set_weight(ft, face, weight)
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
    """All fonts of the screen: (pixel size, weight, bitmap-fallback scale)."""

    SPEC = {
        "title":   (92, 700, 6),
        "date":    (34, 400, 3),
        "temp":    (80, 600, 5),
        "heading": (34, 700, 3),
        "hdate":   (28, 400, 2),
        "time":    (27, 600, 2),
        "body":    (30, 500, 3),
        "small":   (24, 400, 2),
    }

    def __init__(self):
        self.use_ft = False
        result = try_load_freetype()
        font_path = _find_font_file() if result else None
        if font_path:
            ft, lib_ptr = result
            bold_path = _find_bold_font()
            fonts = {}
            for name, (size, weight, _) in self.SPEC.items():
                path = bold_path if (weight >= 600 and bold_path) else font_path
                fonts[name] = make_ft_font(ft, lib_ptr, path, size, weight)
            if all(fonts.values()):
                self.__dict__.update(fonts)
                self.use_ft = True
                print("  Using FreeType: " + font_path)
                return

        print("  Using bitmap font (FreeType not available)")
        for name, (_, _, scale) in self.SPEC.items():
            setattr(self, name, BitmapFont(scale=scale))

    def draw(self, font, img, x, y, text, color=BLACK):
        """Draw text with its top-left at (x, y); returns the width."""
        if self.use_ft:
            # FreeType: y is baseline; adjust from top-left
            baseline_y = y + int(font._size * 0.8)
            return font.draw(img, x, baseline_y, text, color)
        else:
            return font.draw(img, x, y, text, color)

    def put(self, font, img, x, y, text, color=BLACK):
        return self.draw(font, img, x, y, _sanitize(text, self), color)

    def width(self, font, text):
        return font.text_width(_sanitize(text, self))

    def put_right(self, font, img, right_x, y, text, color=BLACK):
        w = self.width(font, text)
        self.put(font, img, right_x - w, y, text, color)
        return w


# ═══════════════════════════════════════════════════════════════════════
# Weather (Open-Meteo, no API key needed)
# ═══════════════════════════════════════════════════════════════════════

import json

def fetch_weather(lat=WEATHER_LAT, lon=WEATHER_LON, days=1):
    """Fetch current weather and a daily forecast from Open-Meteo. Returns dict or None."""
    url = (
        "https://api.open-meteo.com/v1/forecast?"
        "latitude={}&longitude={}"
        "&current=temperature_2m,apparent_temperature,relative_humidity_2m,"
        "weather_code,wind_speed_10m,wind_direction_10m,pressure_msl,"
        "cloud_cover,precipitation"
        "&daily=temperature_2m_max,temperature_2m_min,weather_code,"
        "sunrise,sunset,uv_index_max,precipitation_sum"
        "&timezone=auto&forecast_days={}"
    ).format(lat, lon, max(1, min(16, days)))
    try:
        ctx = ssl.create_default_context()
        req = urllib.request.Request(url, headers={"User-Agent": "remarkable-calendar/1.0"})
        with urllib.request.urlopen(req, timeout=15, context=ctx) as resp:
            return json.loads(resp.read().decode())
    except Exception as e:
        print("Weather fetch failed: " + _why(e), file=sys.stderr)
        return None


def _weather_description(code):
    """WMO weather code to a Hungarian description."""
    table = {
        0: "Derült", 1: "Többnyire derült", 2: "Részben felhős", 3: "Borult",
        45: "Köd", 48: "Zúzmarás köd",
        51: "Gyenge szitálás", 53: "Szitálás", 55: "Erős szitálás",
        56: "Ónos szitálás", 57: "Ónos szitálás",
        61: "Gyenge eső", 63: "Eső", 65: "Erős eső",
        66: "Ónos eső", 67: "Erős ónos eső",
        71: "Gyenge havazás", 73: "Havazás", 75: "Erős havazás", 77: "Hószemcsék",
        80: "Gyenge zápor", 81: "Zápor", 82: "Heves zápor",
        85: "Hózápor", 86: "Erős hózápor",
        95: "Zivatar", 96: "Zivatar jégesővel", 99: "Heves zivatar",
    }
    return table.get(code, "")


def _weather_icon_type(code):
    """WMO code to icon type: sun, partly, cloud, fog, rain, snow, storm."""
    if code <= 1:
        return "sun"
    if code == 2:
        return "partly"
    if code == 3:
        return "cloud"
    if code <= 48:
        return "fog"
    if code <= 67 or 80 <= code <= 82:
        return "rain"
    if code <= 86:
        return "snow"
    return "storm"


# ─── Vector weather icons (anti-aliased) ─────────────────────────

def _draw_sun(img, cx, cy, r, color):
    img.disc(cx, cy, r, color)
    for i in range(8):
        a = i * math.pi / 4
        c, s = math.cos(a), math.sin(a)
        img.line(cx + c * r * 1.45, cy + s * r * 1.45,
                 cx + c * r * 2.05, cy + s * r * 2.05, max(3, r * 0.28), color)


def _draw_cloud(img, x, y, size, color, grow=0.0):
    """Cloud in the unit box scaled by size; grow > 0 draws a halo."""
    g = grow * size
    for cx, cy, r in ((0.30, 0.60, 0.16), (0.49, 0.48, 0.21), (0.69, 0.61, 0.15)):
        img.disc(x + cx * size, y + cy * size, r * size + g, color)
    img.rect(x + 0.30 * size, y + 0.60 * size - g,
             0.39 * size, 0.16 * size + 2 * g, color)


def _draw_weather_icon(img, x, y, icon_type, size=130):
    """Draw a weather icon in the size x size box at (x, y)."""
    s = size
    if icon_type == "sun":
        _draw_sun(img, x + s / 2, y + s / 2, s * 0.2, DGRAY)
        return
    if icon_type == "partly":
        _draw_sun(img, x + s * 0.64, y + s * 0.36, s * 0.14, 140)
        _draw_cloud(img, x - s * 0.04, y + s * 0.08, s, WHITE, grow=0.035)
        _draw_cloud(img, x - s * 0.04, y + s * 0.08, s, DGRAY)
        return
    if icon_type in ("cloud", "fog"):
        dy = -0.04 if icon_type == "fog" else 0.0
        _draw_cloud(img, x, y + dy * s, s, DGRAY)
        if icon_type == "fog":
            for fy, x0, x1 in ((0.84, 0.18, 0.74), (0.95, 0.30, 0.86)):
                img.line(x + x0 * s, y + fy * s, x + x1 * s, y + fy * s, s * 0.045, MGRAY - 40)
        return
    # Precipitation: cloud raised, something falling below it
    _draw_cloud(img, x, y - 0.12 * s, s, DGRAY)
    if icon_type == "rain":
        for dx in (0.34, 0.50, 0.66):
            img.line(x + dx * s, y + 0.74 * s, x + (dx - 0.06) * s, y + 0.92 * s, s * 0.05, AGRAY)
    elif icon_type == "snow":
        for dx, dy in ((0.32, 0.76), (0.50, 0.76), (0.68, 0.76), (0.41, 0.92), (0.59, 0.92)):
            img.disc(x + dx * s, y + dy * s, s * 0.04, AGRAY)
    else:  # storm
        pts = ((0.55, 0.66), (0.43, 0.82), (0.56, 0.82), (0.45, 0.98))
        for (ax, ay), (bx, by) in zip(pts, pts[1:]):
            img.line(x + ax * s, y + ay * s, x + bx * s, y + by * s, s * 0.055, BLACK)


# ═══════════════════════════════════════════════════════════════════════
# ICS parser
# ═══════════════════════════════════════════════════════════════════════

# Hosts whose ICS feeds write local wall-clock times with a "Z" (config).
FAKE_UTC_HOSTS = set()
# CalDAV calendars (name contains one of these, lower case) that were
# imported from such a feed and so still carry the fake "Z" times.
FAKE_UTC_CALENDARS = set()


def fetch_ics(url, timeout=30):
    ctx = ssl.create_default_context()
    req = urllib.request.Request(url, headers={"User-Agent": "remarkable-calendar/1.0"})
    with urllib.request.urlopen(req, timeout=timeout, context=ctx) as resp:
        text = resp.read().decode("utf-8", errors="replace")
    if urllib.parse.urlsplit(url).hostname in FAKE_UTC_HOSTS:
        text = utc_as_local(text)
    return text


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
    """Return (ICS text, failed) for every event calendar under home_url
    (e.g. https://cloud/remote.php/dav/calendars/<user>/) between the dates;
    failed counts the calendars that could not be read.
    Subscribed (webcal) calendars are fetched from their source URL."""
    auth = base64.b64encode((user + ":" + password).encode()).decode()
    home_url = home_url.rstrip("/") + "/"
    s = start_date.strftime("%Y%m%dT000000Z")
    # One extra day so that late-evening local events still fall in range.
    e = (end_date + datetime.timedelta(days=2)).strftime("%Y%m%dT000000Z")
    report = _REPORT.format(s=s, e=e).encode()

    texts = []
    failed = 0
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
                    texts.append(fetch_ics(re.sub(r"^webcals?://", "https://", src)))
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
                    fake = any(k in name.lower() for k in FAKE_UTC_CALENDARS)
                    texts.append(utc_as_local(cd.text) if fake else cd.text)
                    n += 1
            print("  calendar: {} ({} events)".format(name, n))
        except Exception as ex:
            # One broken calendar must not blank the whole screen.
            failed += 1
            print("  calendar: {} failed: {}".format(name, _why(ex)), file=sys.stderr)
    return "\n".join(texts), failed


def _why(ex):
    """An error for the journal without its message, which can quote a private URL."""
    code = getattr(ex, "code", None)
    return type(ex).__name__ + (" {}".format(code) if isinstance(code, int) else "")


def utc_as_local(ics):
    """Drop the 'Z' from event times, making them floating (local) times.
    For feeds such as Logiscool's that write local wall-clock times with a
    UTC marker: converting those would show every event an hour or two late."""
    return re.sub(r"(?m)^((?:DTSTART|DTEND|RECURRENCE-ID|EXDATE)[^:\r\n]*:\d{8}T\d{6})Z",
                  r"\1", ics)


def _unfold(text):
    return re.sub(r"\r?\n[ \t]", "", text)


def _zone(tzid):
    """tzinfo for a TZID, or None when the device has no zone data for it."""
    try:
        import zoneinfo
        return zoneinfo.ZoneInfo(tzid)
    except Exception:
        return None


def _parse_dt(value, tzid=""):
    """A date, or a naive datetime in the device's local time.
    Raises ValueError on a value that is neither."""
    if ":" in value:
        value = value.rsplit(":", 1)[-1]
    value = value.strip()
    utc = value.endswith("Z")
    value = value.rstrip("Z")
    if "T" in value:
        dt = datetime.datetime.strptime(value, "%Y%m%dT%H%M%S")
        zone = datetime.timezone.utc if utc else (_zone(tzid) if tzid else None)
        if zone is not None:  # convert to the device's local time (naive)
            dt = dt.replace(tzinfo=zone).astimezone().replace(tzinfo=None)
        return dt
    if len(value) == 8 and value.isdigit():
        return datetime.date(int(value[:4]), int(value[4:6]), int(value[6:8]))
    raise ValueError("bad date")


def _decode(value):
    """Unescape an ICS text value; an escaped newline stays a newline."""
    return re.sub(r"\\([nN,;\\])", lambda m: "\n" if m.group(1) in "nN" else m.group(1), value).strip()


def _one_line(value):
    return " ".join(_decode(value).split())


def _parse_rrule(s):
    parts = {}
    for tok in s.split(";"):
        if "=" in tok:
            k, v = tok.split("=", 1)
            parts[k.upper()] = v
    return parts


_WEEKDAYS = ["MO", "TU", "WE", "TH", "FR", "SA", "SU"]


def _month_days(year, month):
    nxt = datetime.date(year + month // 12, month % 12 + 1, 1)
    return (nxt - datetime.timedelta(days=1)).day


def _period_dates(freq, interval, base, byday, bymonthday, k):
    """(first day of the k-th period, the rule's dates in it), sorted."""
    if freq == "DAILY":
        d = base + datetime.timedelta(days=k * interval)
        return d, [d] if not byday or any(wd == d.weekday() for _, wd in byday) else []
    if freq == "WEEKLY":
        ws = base - datetime.timedelta(days=base.weekday()) + datetime.timedelta(weeks=k * interval)
        wds = sorted(set(wd for _, wd in byday)) or [base.weekday()]
        return ws, [ws + datetime.timedelta(days=wd) for wd in wds]
    if freq == "MONTHLY":
        m = base.year * 12 + base.month - 1 + k * interval
        y, mo = m // 12, m % 12 + 1
        n_days = _month_days(y, mo)
        days = set()
        if byday:
            for n, wd in byday:
                hits = [d for d in range(1, n_days + 1) if datetime.date(y, mo, d).weekday() == wd]
                if n == 0:
                    days.update(hits)
                elif -len(hits) <= n <= len(hits):
                    days.add(hits[n - 1 if n > 0 else n])
        else:
            for d in bymonthday or [base.day]:
                d = d if d > 0 else n_days + 1 + d
                if 1 <= d <= n_days:  # a month without that day is skipped, not moved
                    days.add(d)
        return datetime.date(y, mo, 1), [datetime.date(y, mo, d) for d in sorted(days)]
    if freq == "YEARLY":
        y = base.year + k * interval
        try:
            return datetime.date(y, 1, 1), [base.replace(year=y)]
        except ValueError:  # Feb 29
            return datetime.date(y, 1, 1), []
    return None, []


def _expand_recurring(event, start, end, overrides=frozenset()):
    """overrides: (uid, start) of occurrences that have an event of their own."""
    rrule = event.get("rrule")
    if not rrule:
        return [event]
    parts = _parse_rrule(rrule)
    freq = parts.get("FREQ", "")

    def number(key):
        try:
            return int(parts[key])
        except (KeyError, ValueError):
            return None
    interval = max(1, number("INTERVAL") or 1)
    count = number("COUNT")
    until = None
    if "UNTIL" in parts:
        try:
            until = _parse_dt(parts["UNTIL"])
        except ValueError:
            until = None
        if isinstance(until, datetime.datetime):
            until = until.date()
    byday = []
    for tok in parts.get("BYDAY", "").upper().split(","):
        m = re.match(r"^([+-]?\d+)?(MO|TU|WE|TH|FR|SA|SU)$", tok.strip())
        if m:
            byday.append((int(m.group(1) or 0), _WEEKDAYS.index(m.group(2))))
    bymonthday = [int(t) for t in parts.get("BYMONTHDAY", "").split(",")
                  if re.match(r"^[+-]?\d+$", t.strip())]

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

    exdates = event.get("exdates", ())
    uid = event.get("uid", "")
    # An occurrence that began before the window can still reach into it.
    lo = start - datetime.timedelta(days=max(0, dur.days) + 1)
    last = min(end, until) if until else end

    # Without COUNT nothing depends on the old occurrences: start near the window.
    k = 0
    if count is None and lo > base:
        gap = (lo - base).days
        months = (lo.year - base.year) * 12 + lo.month - base.month
        k = {"DAILY": gap // interval, "WEEKLY": gap // (7 * interval) - 1,
             "MONTHLY": months // interval - 1,
             "YEARLY": (lo.year - base.year) // interval - 1}.get(freq, 0)
        k = max(0, k)

    results = []
    n = 0
    for k in range(k, k + 200000):
        period, dates = _period_dates(freq, interval, base, byday, bymonthday, k)
        if period is None or period > last or (count is not None and n >= count):
            break
        for cur in dates:
            if cur < base or cur > last:
                continue
            if count is not None and n >= count:
                break
            n += 1
            if cur < lo:
                continue
            occ_start = datetime.datetime.combine(cur, dt_start.time()) if is_dt else cur
            if occ_start in exdates or cur in exdates:
                continue
            if (uid, occ_start) in overrides or (uid, cur) in overrides:
                continue
            occ = dict(event)
            occ["dtstart"] = occ_start
            occ["dtend"] = occ_start + dur
            occ.pop("rrule", None)
            results.append(occ)
    return results


def parse_ics(text, start_date, end_date):
    text = _unfold(text)
    raw = []
    overrides = set()  # (uid, original start) of moved or cancelled occurrences
    in_ev = False
    nested = 0         # inside a VALARM or other sub-component of the event
    cur = {}
    skipped = 0
    for line in text.splitlines():
        line = line.strip()
        if line == "BEGIN:VEVENT":
            in_ev = True
            nested = 0
            cur = {}
        elif line == "END:VEVENT" and in_ev:
            in_ev = False
            if cur.get("bad"):
                skipped += 1
                continue
            if "recurrence_id" in cur:
                overrides.add((cur.get("uid", ""), cur["recurrence_id"]))
            if "dtstart" in cur and "summary" in cur and not cur.get("cancelled"):
                raw.append(cur)
        elif in_ev and line.startswith("BEGIN:"):
            nested += 1
        elif in_ev and line.startswith("END:"):
            nested = max(0, nested - 1)
        elif in_ev and not nested:
            if ":" in line:
                key_part = line[:line.index(":")]
                val = line[line.index(":") + 1:]
            else:
                continue
            key = key_part.split(";")[0].upper()
            tz = re.search(r";TZID=\"?([^;:\"]+)", key_part, re.I)
            tzid = tz.group(1) if tz else ""
            try:
                if key == "SUMMARY":
                    cur["summary"] = _one_line(val)
                elif key == "DTSTART":
                    cur["dtstart"] = _parse_dt(val, tzid)
                elif key == "DTEND":
                    cur["dtend"] = _parse_dt(val, tzid)
                elif key == "LOCATION":
                    cur["location"] = _one_line(val)
                elif key == "DESCRIPTION":
                    cur["description"] = _decode(val)
                elif key == "RRULE":
                    cur["rrule"] = val
                elif key == "UID":
                    cur["uid"] = val.strip()
                elif key == "RECURRENCE-ID":
                    cur["recurrence_id"] = _parse_dt(val, tzid)
                elif key == "EXDATE":
                    cur.setdefault("exdates", set()).update(
                        _parse_dt(v, tzid) for v in val.split(",") if v.strip())
                elif key == "STATUS":
                    cur["cancelled"] = val.strip().upper() == "CANCELLED"
            except (ValueError, TypeError, OverflowError):
                cur["bad"] = True  # one malformed event must not stop the update

    events = []
    for cur in raw:
        try:
            for evt in _expand_recurring(cur, start_date, end_date, overrides):
                evt["all_day"] = not isinstance(evt["dtstart"], datetime.datetime)
                first, last = _event_days(evt)
                if first <= end_date and last >= start_date:
                    events.append(evt)
        except (ValueError, TypeError, OverflowError):
            skipped += 1
    if skipped:
        print("Skipped {} malformed event(s)".format(skipped), file=sys.stderr)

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
    text = text[:200]  # a long description must not be measured letter by letter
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
        '\u00b0': 'o', '\u00b7': '-', '\u2212': '-',
    }
    for k, v in replacements.items():
        text = text.replace(k, v)
    # Remove any remaining non-ASCII
    return ''.join(c if ord(c) < 128 else '?' for c in text)


HU_DAYS = ["Hétfő", "Kedd", "Szerda", "Csütörtök", "Péntek", "Szombat", "Vasárnap"]
HU_MONTHS = ["január", "február", "március", "április", "május", "június", "július",
             "augusztus", "szeptember", "október", "november", "december"]
HU_MONTHS_SHORT = ["jan.", "febr.", "márc.", "ápr.", "máj.", "jún.", "júl.",
                   "aug.", "szept.", "okt.", "nov.", "dec."]
HU_COMPASS = ["É", "ÉK", "K", "DK", "D", "DNy", "Ny", "ÉNy"]


def _num(d, key, default=0):
    """d[key], or default when it is missing or null."""
    v = d.get(key)
    return v if isinstance(v, (int, float)) else default


def _battery():
    """Battery charge in percent, or None when the device doesn't tell."""
    try:
        import glob
        for path in sorted(glob.glob("/sys/class/power_supply/*/capacity")):
            with open(path) as fh:
                return max(0, min(100, int(fh.read().strip())))
    except Exception:
        pass
    return None


def _hu_date(d, short=False):
    """'november 30.' or 'nov. 30.'"""
    return "{} {}.".format((HU_MONTHS_SHORT if short else HU_MONTHS)[d.month - 1], d.day)


def _deg(t):
    return "{}°".format(int(round(t)))


def _event_days(evt):
    """First and last calendar day an event covers (DTEND is exclusive)."""
    s, e = evt["dtstart"], evt.get("dtend")
    if isinstance(s, datetime.datetime):
        first = s.date()
        last = (e - datetime.timedelta(seconds=1)).date() \
            if isinstance(e, datetime.datetime) and e > s else first
    else:
        first = s
        last = e - datetime.timedelta(days=1) \
            if isinstance(e, datetime.date) and not isinstance(e, datetime.datetime) and e > s \
            else first
    return first, max(first, last)


def _time_label(evt, day):
    if evt["all_day"]:
        return "egész nap"
    s, e = evt["dtstart"], evt.get("dtend")
    first, last = _event_days(evt)
    if first < day and last > day:
        return "egész nap"
    start = s.strftime("%H:%M") if first == day else "…"
    if isinstance(e, datetime.datetime) and last == day:
        return start + " – " + e.strftime("%H:%M")
    return start + " –" if first == day and last > day else start


def _event_detail(evt):
    """One gray line under the title: location and first line of description."""
    parts = []
    if evt.get("location"):
        parts.append(evt["location"])
    desc = re.sub(r"<[^>]+>", "", evt.get("description", "")).strip()
    if desc:
        parts.append(next(l.strip() for l in desc.split("\n") if l.strip()))
    return "  ·  ".join(p for p in parts if p)


# ─── Mascot: a little sleeping cat with a speech bubble ─────────────

MASCOT_H = 150  # height of the mascot band above the weather strip


def _draw_cat(img, x, y, s):
    """Sleeping cat loaf in the s x s box at (x, y)."""
    fur, inner, face = DGRAY, 165, WHITE
    P = lambda px, py: (x + px * s, y + py * s)
    img.ellipse(*P(0.56, 0.74), 0.40 * s, 0.23 * s, fur)             # body
    img.arc(*P(0.70, 0.70), 0.22 * s, -30, 110, 0.07 * s, 60)        # tail, curled on top
    img.disc(*P(0.625, 0.907), 0.04 * s, 60)                          # tail tip
    for ear, ins in ((((0.12, 0.42), (0.13, 0.13), (0.33, 0.30)),
                      ((0.17, 0.36), (0.17, 0.22), (0.27, 0.31))),
                     (((0.33, 0.29), (0.52, 0.13), (0.53, 0.41)),
                      ((0.38, 0.30), (0.49, 0.22), (0.49, 0.35)))):
        img.polygon([P(*p) for p in ear], fur)
        img.polygon([P(*p) for p in ins], inner)
    img.disc(*P(0.32, 0.50), 0.22 * s, fur)                           # head
    for ex in (0.24, 0.41):                                           # closed eyes
        img.arc(*P(ex, 0.47), 0.05 * s, 15, 165, 0.026 * s, face, steps=8)
    img.disc(*P(0.325, 0.565), 0.018 * s, inner)                      # nose
    for bx in (0.19, 0.46):                                           # blush
        img.disc(*P(bx, 0.59), 0.03 * s, 130)
    for sx, sy, dx, dy in ((0.13, 0.56, -0.12, -0.02), (0.13, 0.61, -0.12, 0.03),
                           (0.52, 0.56, 0.12, -0.02), (0.52, 0.61, 0.12, 0.03)):
        x0, y0 = P(sx, sy)                                            # whiskers
        img.line(x0, y0, x0 + dx * s, y0 + dy * s, max(2, 0.012 * s), 120)


def _mascot_lines(events, today, now, icon_type, temp):
    """Two short, friendly lines for the speech bubble."""
    def todo_on(day, after=None):
        n = 0
        for e in events:
            a, b = _event_days(e)
            if a <= day <= b:
                end = e.get("dtend") or e["dtstart"]
                if after and isinstance(end, datetime.datetime) and end <= after:
                    continue
                n += 1
        return n

    night = now.hour >= 21 or now.hour < 5
    if night:
        first = "Jó éjszakát!"
        n = todo_on(today + datetime.timedelta(days=1) if now.hour >= 21 else today)
        second = "Holnap szabad vagy." if n == 0 and now.hour >= 21 else \
            "Ma szabad vagy." if n == 0 else \
            ("Holnap" if now.hour >= 21 else "Ma") + " {} programod lesz.".format(n)
        return first, second

    total, left = todo_on(today), todo_on(today, after=now)
    if total == 0:
        first = "Ma szabad vagy! Szundi?"
    elif left == 0:
        first = "Mára kész vagy, pihi!"
    else:
        first = "Ma még {} programod van!".format(left)

    if icon_type in ("rain", "storm"):
        second = "Esernyőt ne felejtsd!"
    elif icon_type == "snow":
        second = "Havazik, öltözz fel!"
    elif temp is not None and temp <= 2:
        second = "Hideg van, sapka, sál!"
    elif icon_type == "sun":
        second = "Süt a nap, szép napot!"
    else:
        second = "Szép napot!"
    return first, second


def _draw_mascot(f, img, right, base_y, lines):
    """Cat sitting on base_y at the right edge, bubble on its left."""
    s = 150
    cx = right - s
    _draw_cat(img, cx, base_y - s * 0.97 - 4, s)
    f.put(f.small, img, cx + s * 0.50, base_y - s * 1.10, "z", MGRAY)
    f.put(f.hdate, img, cx + s * 0.62, base_y - s * 1.28, "Z", DGRAY)

    pad, lh = 22, 34
    w = max(f.width(f.small, t) for t in lines) + 2 * pad
    h = lh * len(lines) + 2 * pad - 10
    bx, by = cx - w - 34, base_y - s * 0.95
    img.round_rect(bx, by, w, h, 20, 232)
    img.polygon([(bx + w - 2, by + h * 0.45), (bx + w + 30, by + h * 0.62),
                 (bx + w - 2, by + h * 0.75)], 232)
    for i, t in enumerate(lines):
        f.put(f.small, img, bx + pad, by + pad - 4 + i * lh, t, BLACK if i == 0 else DGRAY)


def render_calendar(events, today, output_path, days_to_show=DAYS_TO_SHOW,
                    w_lat=WEATHER_LAT, w_lon=WEATHER_LON, w_city=WEATHER_CITY,
                    status="", now=None, battery=None):
    now = now or datetime.datetime.now()
    img = Image(SCREEN_W, SCREEN_H)
    f = FontSet()
    L, R = MARGIN, SCREEN_W - MARGIN

    weather = fetch_weather(w_lat, w_lon, days_to_show) or {}
    cur = weather.get("current")
    daily = weather.get("daily") or {}

    def forecast(key, i=0):
        v = daily.get(key) or []
        return v[i] if i < len(v) else None

    def first(key):
        return forecast(key)

    # ── Header: day name, date, current weather ─────────────────────
    y = MARGIN
    f.put(f.title, img, L - 4, y, HU_DAYS[today.weekday()], BLACK)
    f.put(f.date, img, L, y + 112, "{}. {}".format(today.year, _hu_date(today)), DGRAY)
    if cur:
        code = _num(cur, "weather_code", 3)
        temp = _deg(_num(cur, "temperature_2m"))
        tw = f.put_right(f.temp, img, R, y + 4, temp, BLACK)
        icon = 120
        _draw_weather_icon(img, R - tw - icon - 20, y, _weather_icon_type(code), icon)
        line = _weather_description(code)
        t_max, t_min = first("temperature_2m_max"), first("temperature_2m_min")
        if t_max is not None and t_min is not None:
            line += ("  ·  " if line else "") + "{} / {}".format(_deg(t_max), _deg(t_min))
        f.put_right(f.small, img, R, y + 118, line, DGRAY)
    y += 168
    img.hline(L, y, R - L, BLACK, 3)
    y += 22

    # ── Events grouped by day (multi-day events on every day) ───────
    days = [today + datetime.timedelta(days=i) for i in range(days_to_show)]
    by_day = {d: [] for d in days}
    for evt in events:
        a, b = _event_days(evt)
        for d in days:
            if a <= d <= b:
                by_day[d].append(evt)

    footer_y = SCREEN_H - MARGIN - 24
    # The mascot (with its "Z" above the head) and the weather strip live below.
    bottom = footer_y - 92 - MASCOT_H - 30
    time_w = f.width(f.time, "00:00 – 00:00") + 26
    row_h = 54

    def day_name(d):
        if d == today:
            return "Ma"
        if d == today + datetime.timedelta(days=1):
            return "Holnap"
        return HU_DAYS[d.weekday()]

    # Runs of two or more empty days become one row, so more days fit.
    rows, i = [], 0
    while i < len(days):
        j = i
        if days[i] != today and not by_day[days[i]]:
            while j + 1 < len(days) and not by_day[days[j + 1]]:
                j += 1
        rows.append((days[i], days[j]))
        i = j + 1

    for d, d_last in rows:
        evs = by_day[d]
        if y + row_h > bottom:
            break
        if d_last != d:
            lw = f.put(f.heading, img, L, y + 8, day_name(d) + " – " + day_name(d_last), BLACK)
            dates = _hu_date(d, short=True) + " – " + (
                "{}.".format(d_last.day) if d_last.month == d.month else _hu_date(d_last, short=True))
            f.put(f.hdate, img, L + lw + 16, y + 14, dates, DGRAY)
            f.put_right(f.small, img, R, y + 16, "nincs esemény", MGRAY)
            y += row_h
            img.hline(L, y - 6, R - L, MGRAY, 2)
            y += 16
            continue
        is_today = d == today
        if is_today:
            img.rect(L, y, R - L, row_h, BLACK)
            col, sub, pad = WHITE, LGRAY, 18
        else:
            col, sub, pad = BLACK, DGRAY, 0
        lw = f.put(f.heading, img, L + pad, y + 8, day_name(d), col)
        dw = f.put(f.hdate, img, L + pad + lw + 16, y + 14, _hu_date(d, short=True), sub)
        # The day's forecast after the date; today's is in the header already.
        di = (d - today).days
        t_hi, t_lo = forecast("temperature_2m_max", di), forecast("temperature_2m_min", di)
        d_code = forecast("weather_code", di)
        if not is_today and None not in (t_hi, t_lo, d_code):
            fx = L + pad + lw + 16 + dw + 26
            _draw_weather_icon(img, fx, y + 6, _weather_icon_type(d_code), 40)
            f.put(f.small, img, fx + 50, y + 16, "{} / {}".format(_deg(t_hi), _deg(t_lo)), DGRAY)
        if not evs:
            f.put_right(f.small, img, R - pad, y + 16, "nincs esemény",
                        LGRAY if is_today else MGRAY)
        y += row_h
        if not is_today:
            img.hline(L, y - 6, R - L, MGRAY, 2)
        if evs:
            y += 10

        for i, evt in enumerate(evs):
            detail = _event_detail(evt)
            need = 44 + (32 if detail else 0)
            if y + need > bottom:
                f.put(f.small, img, L + 20, y, "+ még {} esemény".format(len(evs) - i), DGRAY)
                y += 36
                break
            end = evt.get("dtend") or evt["dtstart"]
            ended = (is_today and not evt["all_day"]
                     and isinstance(end, datetime.datetime) and end <= now)
            c_time, c_title, c_sub = (MGRAY, MGRAY, MGRAY) if ended else (DGRAY, BLACK, AGRAY)

            f.put(f.time, img, L + 20, y + 3, _time_label(evt, d), c_time)
            x = L + 20 + time_w
            title = _truncate(f, f.body, _sanitize(evt.get("summary", "(nincs cím)"), f), R - x)
            f.put(f.body, img, x, y, title, c_title)
            y += 42
            if detail:
                f.put(f.small, img, x, y, _truncate(f, f.small, _sanitize(detail, f), R - x), c_sub)
                y += 32
            y += 8
        y += 16

    # ── Mascot + weather details strip ──────────────────────────────
    sy = footer_y - 78
    temp = _num(cur, "temperature_2m", None) if cur else None
    icon_type = _weather_icon_type(_num(cur, "weather_code", 3)) if cur else None
    _draw_mascot(f, img, R, sy, _mascot_lines(events, today, now, icon_type, temp))
    img.hline(L, sy, R - L, MGRAY, 2)
    if cur:
        parts = ["Hőérzet " + _deg(_num(cur, "apparent_temperature")),
                 "Pára {}%".format(_num(cur, "relative_humidity_2m")),
                 "Szél {:.0f} km/h {}".format(
                     _num(cur, "wind_speed_10m"),
                     HU_COMPASS[int((_num(cur, "wind_direction_10m") + 22.5) / 45) % 8])]
        sunrise, sunset = first("sunrise"), first("sunset")
        if isinstance(sunrise, str) and isinstance(sunset, str):
            parts.append("Nap {} – {}".format(sunrise.split("T")[-1][:5], sunset.split("T")[-1][:5]))
        precip = first("precipitation_sum")
        if isinstance(precip, (int, float)) and precip:
            parts.append("Csapadék {:.1f} mm".format(precip))
        text = "   ·   ".join(parts)
    else:
        text = "Időjárás nem elérhető"
    f.put(f.small, img, L, sy + 20, _truncate(f, f.small, _sanitize(text, f), R - L), DGRAY)

    # ── Footer ──────────────────────────────────────────────────────
    img.hline(L, footer_y - 10, R - L, LGRAY, 1)
    left = "Frissítve: {} {}".format(_hu_date(now.date(), short=True), now.strftime("%H:%M"))
    battery = _battery() if battery is None else battery
    low = battery is not None and 0 <= battery < 15
    if battery is not None and battery >= 0:
        left += "  ·  Akku {}%".format(battery) + (" – tölteni kell" if low else "")
    if status:
        left += "  ·  " + status
    city = _truncate(f, f.small, _sanitize(w_city.replace("Budaors", "Budaörs"), f), 420)
    cw = f.put_right(f.small, img, R, footer_y, city, AGRAY)
    left = _truncate(f, f.small, _sanitize(left, f), R - L - cw - 30)
    f.put(f.small, img, L, footer_y, left, BLACK if status or low else AGRAY)

    img.save_png(output_path)
    print("Saved: " + output_path)


# ═══════════════════════════════════════════════════════════════════════
# Configuration
# ═══════════════════════════════════════════════════════════════════════

def load_config(path):
    # No interpolation: an ICS URL contains "%" (e.g. %40).
    cp = configparser.ConfigParser(interpolation=None)
    cp.read_dict({"calendar": {
        "ics_url": "",
        "caldav_url": "",
        "caldav_user": "",
        "caldav_password": "",
        "fake_utc_hosts": "",
        "fake_utc_calendars": "",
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

CACHE_FILE = "/home/root/.cache/remarkable-calendar/events.ics"
FETCH_ATTEMPTS = 3
FETCH_RETRY_DELAY = 15  # seconds


def _write_private(path, text):
    """Write a file only root can read (calendar data is personal)."""
    os.makedirs(os.path.dirname(path), exist_ok=True)
    tmp = path + ".tmp"
    fd = os.open(tmp, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
    with os.fdopen(fd, "w", encoding="utf-8") as fh:
        fh.write(text)
    os.replace(tmp, path)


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
    FAKE_UTC_HOSTS.update(h.strip().lower() for h in cfg.get("fake_utc_hosts", "").split(",") if h.strip())
    FAKE_UTC_CALENDARS.update(c.strip().lower() for c in cfg.get("fake_utc_calendars", "").split(",") if c.strip())

    if not ics_url and not caldav_url:
        print("Error: no calendar source. Set caldav_url (+ caldav_user, caldav_password) "
              "or ics_url in " + args.config + ", or use --url", file=sys.stderr)
        sys.exit(1)
    if caldav_url and not (caldav_user and caldav_password):
        print("Error: caldav_url needs caldav_user and caldav_password", file=sys.stderr)
        sys.exit(1)

    today = datetime.date.today()
    end = today + datetime.timedelta(days=days - 1)

    def host(url):
        # Never the whole address: a private ICS URL is a password.
        return urllib.parse.urlsplit(url).hostname or "?"

    def fetch_all():
        texts, failed = [], 0
        if caldav_url:
            print("Fetching CalDAV: " + host(caldav_url))
            text, failed = fetch_caldav(caldav_url, caldav_user, caldav_password, today, end)
            texts.append(text)
        if ics_url:
            print("Fetching ICS: " + host(ics_url))
            texts.append(fetch_ics(ics_url))
        return "\n".join(texts), failed

    # Wi-Fi often needs a moment after boot or wake-up: retry a few times.
    ics, status, events = None, "", None
    for attempt in range(FETCH_ATTEMPTS):
        try:
            ics, failed = fetch_all()
            break
        except Exception as e:
            print("Fetch error: " + _why(e), file=sys.stderr)
            if attempt + 1 < FETCH_ATTEMPTS:
                time.sleep(FETCH_RETRY_DELAY)

    if ics is not None:
        try:
            events = parse_ics(ics, today, end)
        except Exception as e:
            print("Parse error: " + type(e).__name__, file=sys.stderr)
            ics = None
    if ics is not None:
        if failed:
            # Shown, but not saved: the cache keeps the last complete set.
            status = "{} naptár nem érhető el".format(failed)
        else:
            _write_private(CACHE_FILE, ics)
    elif os.path.exists(CACHE_FILE):
        # Offline: keep showing the last known events (and today's date and
        # weather), with a note on the screen how old the events are.
        with open(CACHE_FILE, encoding="utf-8") as fh:
            ics = fh.read()
        synced = datetime.datetime.fromtimestamp(os.path.getmtime(CACHE_FILE))
        status = "offline, utolsó szinkron: {} {}".format(
            _hu_date(synced.date(), short=True), synced.strftime("%H:%M"))
        print("Using cached events (" + status + ")")
    else:
        print("No calendar data and no cache; keeping the old screen.", file=sys.stderr)
        sys.exit(1)

    if events is None:
        events = parse_ics(ics, today, end)
    print("Found {} events from {} to {}".format(len(events), today, end))

    print("Rendering...")
    render_calendar(events, today, output, days, w_lat, w_lon, w_city, status)

    if restart:
        print("Restarting xochitl...")
        os.system("systemctl restart xochitl")

    print("Done!")


if __name__ == "__main__":
    main()
