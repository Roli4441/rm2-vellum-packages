#!/usr/bin/python3
"""Képernyő-billentyűzet a reMarkable-ös Chromiumhoz.

Az X-szerveren belül fut, a vnsee érintésből egérkattintást csinál, a
leütéseket pedig az xdotool küldi a Chromium ablakának (XTest). Így minden
karakter pontosan az lesz, amire koppintottál, ékezetekkel és jelekkel együtt.

Összecsukva csak egy kis fül látszik a jobb alsó sarokban. Kinyitva a
Chromium ablaka összemegy, hogy a billentyűzet ne takarjon ki semmit.
"""
import subprocess
import tkinter as tk
import tkinter.font as tkfont

SCREEN_W, SCREEN_H = 1404, 1872
KEY_H = 92
GAP = 6
ROWS = 5
KB_H = ROWS * KEY_H + (ROWS + 1) * GAP
TAB_W, TAB_H = 150, 64
WINDOW_CLASS = "rm-chromium"

# Egy gomb: (felirat, mit küld, szélesség egységben).
# A "mit küld" lehet karakter (szövegként gépeli), vagy ":Név" (X keysym),
# vagy "@akció" (a billentyűzet saját funkciója).
LETTERS = [
    [("1", "1", 1), ("2", "2", 1), ("3", "3", 1), ("4", "4", 1), ("5", "5", 1),
     ("6", "6", 1), ("7", "7", 1), ("8", "8", 1), ("9", "9", 1), ("0", "0", 1),
     ("ö", "ö", 1), ("ü", "ü", 1), ("ó", "ó", 1)],
    [("q", "q", 1), ("w", "w", 1), ("e", "e", 1), ("r", "r", 1), ("t", "t", 1),
     ("z", "z", 1), ("u", "u", 1), ("i", "i", 1), ("o", "o", 1), ("p", "p", 1),
     ("ő", "ő", 1), ("ú", "ú", 1), ("⌫", ":BackSpace", 1)],
    [("a", "a", 1), ("s", "s", 1), ("d", "d", 1), ("f", "f", 1), ("g", "g", 1),
     ("h", "h", 1), ("j", "j", 1), ("k", "k", 1), ("l", "l", 1), ("é", "é", 1),
     ("á", "á", 1), ("ű", "ű", 1), ("↵", ":Return", 1)],
    [("⇧", "@shift", 1.5), ("í", "í", 1), ("y", "y", 1), ("x", "x", 1),
     ("c", "c", 1), ("v", "v", 1), ("b", "b", 1), ("n", "n", 1), ("m", "m", 1),
     (",", ",", 1), (".", ".", 1), ("-", "-", 1.5)],
    [("?123", "@symbols", 2), ("@", "@", 1), ("szóköz", " ", 5), ("/", "/", 1),
     (".com", ".com", 1.5), ("⌄", "@hide", 1.5)],
]

SYMBOLS = [
    [("!", "!", 1), ('"', '"', 1), ("#", "#", 1), ("$", "$", 1), ("%", "%", 1),
     ("&", "&", 1), ("'", "'", 1), ("(", "(", 1), (")", ")", 1), ("=", "=", 1),
     ("?", "?", 1), ("+", "+", 1), ("*", "*", 1)],
    [("_", "_", 1), ("~", "~", 1), ("^", "^", 1), ("`", "`", 1), ("|", "|", 1),
     ("\\", "\\", 1), ("{", "{", 1), ("}", "}", 1), ("[", "[", 1), ("]", "]", 1),
     ("<", "<", 1), (">", ">", 1), ("⌫", ":BackSpace", 1)],
    [(";", ";", 1), (":", ":", 1), ("€", "€", 1), ("§", "§", 1), ("°", "°", 1),
     ("·", "·", 1), ("÷", "÷", 1), ("×", "×", 1), ("„", "„", 1), ("”", "”", 1),
     ("–", "–", 1), ("…", "…", 1), ("↵", ":Return", 1)],
    [("Esc", ":Escape", 1.5), ("Tab", ":Tab", 1.5), ("◀", ":Left", 1.5),
     ("▶", ":Right", 1.5), ("▲", ":Up", 1.5), ("▼", ":Down", 1.5),
     ("Home", ":Home", 1.5), ("End", ":End", 1.5)],
    [("abc", "@symbols", 2), ("@", "@", 1), ("szóköz", " ", 5), ("/", "/", 1),
     ("https://", "https://", 1.5), ("⌄", "@hide", 1.5)],
]


def xdotool(*args):
    return subprocess.run(["xdotool", *args], capture_output=True, text=True).stdout


def browser_window():
    """A Chromium fő ablaka: a legnagyobb látható rm-chromium ablak."""
    best, best_area = None, 0
    for wid in xdotool("search", "--onlyvisible", "--class", WINDOW_CLASS).split():
        geo = dict(
            line.split("=", 1)
            for line in xdotool("getwindowgeometry", "--shell", wid).split()
            if "=" in line
        )
        area = int(geo.get("WIDTH", 0)) * int(geo.get("HEIGHT", 0))
        if area > best_area:
            best, best_area = wid, area
    return best


class Keyboard:
    def __init__(self):
        self.root = tk.Tk(className="rm-osk")
        self.root.overrideredirect(True)
        self.root.configure(bg="white")
        self.font = tkfont.Font(family="Outfit", size=26)
        self.small = tkfont.Font(family="Outfit", size=20)
        self.shift = False
        self.caps = False
        self.symbols = False
        self.open = False
        self.canvas = tk.Canvas(self.root, bg="white", highlightthickness=0)
        self.canvas.pack(fill="both", expand=True)
        self.canvas.bind("<ButtonPress-1>", self.on_press)
        self.keys = []
        self.collapse()
        self.root.after(1000, self.raise_loop)

    # --- megjelenés ---------------------------------------------------
    def collapse(self):
        self.open = False
        self.root.geometry(f"{TAB_W}x{TAB_H}+{SCREEN_W - TAB_W}+{SCREEN_H - TAB_H}")
        self.canvas.delete("all")
        self.keys = [((0, 0, TAB_W, TAB_H), "@show")]
        self.canvas.create_rectangle(1, 1, TAB_W - 2, TAB_H - 1, outline="black",
                                     width=3, fill="white")
        self.canvas.create_text(TAB_W // 2, TAB_H // 2, text="⌨ írás",
                                font=self.small, fill="black")
        self.resize_browser(SCREEN_H)

    def expand(self):
        self.open = True
        self.root.geometry(f"{SCREEN_W}x{KB_H}+0+{SCREEN_H - KB_H}")
        self.resize_browser(SCREEN_H - KB_H)
        self.draw()

    def draw(self):
        self.canvas.delete("all")
        self.keys = []
        self.canvas.create_line(0, 1, SCREEN_W, 1, fill="black", width=3)
        rows = SYMBOLS if self.symbols else LETTERS
        upper = self.shift or self.caps
        for r, row in enumerate(rows):
            units = sum(w for _, _, w in row)
            unit = (SCREEN_W - GAP * (len(row) + 1)) / units
            x = GAP
            y = GAP + r * (KEY_H + GAP)
            for label, action, w in row:
                x2 = x + unit * w
                if upper and len(action) == 1:
                    label, action = label.upper(), action.upper()
                active = (action == "@shift" and upper) or (action == "@symbols" and self.symbols)
                self.canvas.create_rectangle(
                    x, y, x2, y + KEY_H, outline="black", width=2,
                    fill="black" if active else "white")
                if action == "@shift" and self.caps:
                    label = "⇪"
                font = self.font if len(label) <= 2 else self.small
                self.canvas.create_text((x + x2) / 2, y + KEY_H / 2, text=label,
                                        font=font, fill="white" if active else "black")
                self.keys.append(((x, y, x2, y + KEY_H), action))
                x = x2 + GAP

    def resize_browser(self, height):
        wid = browser_window()
        if wid:
            xdotool("windowsize", wid, str(SCREEN_W), str(height))

    def raise_loop(self):
        # Ablakkezelő nincs: ha a Chromium felülre kerül, visszahozzuk magunkat.
        self.root.lift()
        self.root.after(1500, self.raise_loop)

    # --- bevitel --------------------------------------------------------
    def on_press(self, event):
        for (x1, y1, x2, y2), action in self.keys:
            if x1 <= event.x <= x2 and y1 <= event.y <= y2:
                self.trigger(action)
                return

    def trigger(self, action):
        if action == "@show":
            self.expand()
        elif action == "@hide":
            self.collapse()
        elif action == "@symbols":
            self.symbols = not self.symbols
            self.draw()
        elif action == "@shift":
            # Egy koppintás: a következő betű nagy. Kettő: nagybetűs zár.
            if self.caps:
                self.caps = self.shift = False
            elif self.shift:
                self.caps, self.shift = True, False
            else:
                self.shift = True
            self.draw()
        else:
            self.send(action)
            if self.shift:
                self.shift = False
                self.draw()

    def send(self, action):
        wid = browser_window()
        focus = ["windowfocus", wid] if wid else []
        if action.startswith(":"):
            xdotool(*focus, "key", "--clearmodifiers", action[1:])
        else:
            xdotool(*focus, "type", "--clearmodifiers", "--delay", "8", "--", action)


if __name__ == "__main__":
    # Magyar kiosztás: így az ékezetes nagybetűk (Á, Ő, Ű) Shifttel jönnek.
    # Ami nincs a kiosztásban, azt az xdotool egy szabad billentyűre teszi,
    # de az egyetlen keysymes betűt X Shift nélkül kisbetűnek venné.
    subprocess.run(["setxkbmap", "hu"])
    Keyboard().root.mainloop()
