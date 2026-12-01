"""Közös ikonkészlet: minden saját appnak fekete, lekerekített csempe, rajta fehér jel.

A forrás SVG (svg/<app>.svg), a render.js 256x256-os szürkeárnyalatos PNG-t csinál belőle.
Szabály: 14 px-es vonal, kerek vég és sarok, a jel a csempe közepén, kb. 150 px-es dobozban.
"""
import pathlib

TILE = '<rect x="8" y="8" width="240" height="240" rx="56" fill="#000"/>'
S = 'fill="none" stroke="#fff" stroke-width="14" stroke-linecap="round" stroke-linejoin="round"'
W = 'fill="#fff"'


def sparkle(cx, cy, r):
    return (f'M{cx},{cy-r} Q{cx},{cy} {cx+r},{cy} Q{cx},{cy} {cx},{cy+r} '
            f'Q{cx},{cy} {cx-r},{cy} Q{cx},{cy} {cx},{cy-r} Z')


def knock(shapes):
    """Fekete körvonal (rés) a fehér alak körül, hogy elváljon a mögötte lévőtől."""
    return (f'<g fill="#000" stroke="#000" stroke-width="26" stroke-linejoin="round">{shapes}</g>'
            f'<g fill="#fff">{shapes}</g>')


GLYPHS = {
    # Claude: nagy és kis szikra
    "claude": f'<path d="{sparkle(116, 142, 68)}" {W}/><path d="{sparkle(184, 76, 26)}" {W}/>',

    # Tinta: töltőtoll-hegy
    "tinta": (f'<path d="M128,214 L76,140 Q76,104 102,86 L102,56 Q102,48 110,48 H146 Q154,48 154,56 V86 Q180,104 180,140 Z" {W}/>'
              '<line x1="96" y1="88" x2="160" y2="88" stroke="#000" stroke-width="9"/>'
              '<line x1="128" y1="204" x2="128" y2="146" stroke="#000" stroke-width="9" stroke-linecap="round"/>'
              '<circle cx="128" cy="136" r="12" fill="#000"/>'),

    # Levelek: boríték
    "levelek": (f'<rect x="50" y="74" width="156" height="110" rx="18" {S}/>'
                f'<polyline points="62,90 128,140 194,90" {S}/>'),

    # Hírek: újság, kiemelt főcímmel és két hasábbal
    "hirek": (f'<rect x="54" y="52" width="148" height="152" rx="20" {S}/>'
              '<rect x="80" y="80" width="96" height="28" rx="7" fill="#fff"/>'
              + ''.join(f'<line x1="82" y1="{y}" x2="116" y2="{y}" {S} stroke-width="11"/>'
                        f'<line x1="140" y1="{y}" x2="174" y2="{y}" {S} stroke-width="11"/>'
                        for y in (132, 154, 176))),

    # Időjárás: nap egy felhő mögött
    "idojaras": (f'<circle cx="104" cy="100" r="30" {S}/>'
                 + ''.join(
                     f'<line x1="{104 + 46*dx:.1f}" y1="{100 + 46*dy:.1f}" x2="{104 + 60*dx:.1f}" y2="{100 + 60*dy:.1f}" {S} stroke-width="12"/>'
                     for dx, dy in [(0, -1), (-0.707, -0.707), (-1, 0), (0.707, -0.707), (-0.707, 0.707)])
                 + knock('<circle cx="122" cy="168" r="30"/><circle cx="160" cy="146" r="38"/>'
                         '<circle cx="194" cy="172" r="24"/><rect x="100" y="166" width="118" height="32" rx="16"/>')),

    # Logiscool: </> kódjel
    "logiscool": (f'<polyline points="94,84 52,128 94,172" {S} stroke-width="16"/>'
                  f'<polyline points="162,84 204,128 162,172" {S} stroke-width="16"/>'
                  f'<line x1="142" y1="70" x2="114" y2="186" {S} stroke-width="16"/>'),

    # Messenger: két beszédbuborék
    "messenger": (f'<path d="M78,56 H150 A26,26 0 0 1 176,82 V112 A26,26 0 0 1 150,138 H90 L62,160 L66,134 '
                  f'A26,26 0 0 1 52,112 V82 A26,26 0 0 1 78,56 Z" {S}/>'
                  + knock('<path d="M120,106 H182 A24,24 0 0 1 206,130 V166 A24,24 0 0 1 192,188 L196,210 '
                          'L170,190 H120 A24,24 0 0 1 96,166 V130 A24,24 0 0 1 120,106 Z"/>')
                  + ''.join(f'<circle cx="{x}" cy="148" r="8" fill="#000"/>' for x in (126, 151, 176))),

    # Discord: beszédbuborék, benne a csatornák # jele
    "discord": (f'<path d="M80,52 H176 A30,30 0 0 1 206,82 V146 A30,30 0 0 1 176,176 H118 L78,206 L84,176 H80 '
                f'A30,30 0 0 1 50,146 V82 A30,30 0 0 1 80,52 Z" {S}/>'
                f'<line x1="112" y1="80" x2="102" y2="150" {S} stroke-width="12"/>'
                f'<line x1="152" y1="80" x2="142" y2="150" {S} stroke-width="12"/>'
                f'<line x1="88" y1="100" x2="170" y2="100" {S} stroke-width="12"/>'
                f'<line x1="84" y1="130" x2="166" y2="130" {S} stroke-width="12"/>'),

    # Chromium: földgömb
    "chromium": (f'<circle cx="128" cy="128" r="72" {S}/>'
                 f'<ellipse cx="128" cy="128" rx="30" ry="72" {S} stroke-width="11"/>'
                 f'<line x1="56" y1="128" x2="200" y2="128" {S} stroke-width="11"/>'
                 f'<path d="M70,92 Q128,108 186,92" {S} stroke-width="11"/>'
                 f'<path d="M70,164 Q128,148 186,164" {S} stroke-width="11"/>'),

    # Naptár: lap gyűrűkkel, kiemelt nap
    "naptar": (f'<rect x="52" y="66" width="152" height="138" rx="20" {S}/>'
               f'<line x1="52" y1="104" x2="204" y2="104" {S}/>'
               f'<line x1="94" y1="48" x2="94" y2="80" {S}/><line x1="162" y1="48" x2="162" y2="80" {S}/>'
               + ''.join(f'<rect x="{x-10}" y="{y-10}" width="20" height="20" rx="5" fill="#fff"/>'
                         for x in (88, 128, 168) for y in (136, 172) if (x, y) != (168, 172))
               + f'<rect x="152" y="156" width="32" height="32" rx="7" {S} stroke-width="8"/>'),
}


def svg(name):
    return ('<svg xmlns="http://www.w3.org/2000/svg" width="256" height="256" viewBox="0 0 256 256">'
            f'{TILE}{GLYPHS[name]}</svg>\n')


if __name__ == "__main__":
    out = pathlib.Path(__file__).with_name("svg")
    out.mkdir(exist_ok=True)
    for name in GLYPHS:
        (out / f"{name}.svg").write_text(svg(name))
    print("svg:", ", ".join(GLYPHS))
