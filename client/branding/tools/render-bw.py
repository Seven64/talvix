"""Erzeugt das Schwarz-Weiß-Set für GitHub (docs/assets): Zeichen, Logo, Avatar,
Social Preview und die Diagramme der README, je für hellen und dunklen Hintergrund.

Texte werden zu Pfaden, damit die SVGs überall gleich aussehen. Die PNGs rendert Chrome.
Voraussetzung: Windows (Segoe UI, Consolas), Chrome, pip install fonttools playwright
Aufruf: python client/branding/tools/render-bw.py"""
from pathlib import Path

from fontTools.pens.svgPathPen import SVGPathPen
from fontTools.pens.transformPen import TransformPen
from fontTools.ttLib import TTFont
from playwright.sync_api import sync_playwright

OUT = Path(__file__).resolve().parents[3] / "docs" / "assets"
FONTS = Path("C:/Windows/Fonts")
BLACK, WHITE = "#0A0A0A", "#FFFFFF"
THEMES = {  # Grautöne aus client/src/renderer/styles/theme.css
    "light": dict(ink=BLACK, paper=WHITE, line="#8A8A86", muted="#5A5A57"),
    "dark": dict(ink=WHITE, paper=BLACK, line="#7A7A7A", muted="#A8A8A4"),
}


class Face:
    def __init__(self, file):
        self.font = TTFont(FONTS / file)
        self.glyphs, self.cmap = self.font.getGlyphSet(), self.font.getBestCmap()
        self.upm = self.font["head"].unitsPerEm

    def width(self, text, size, track=0):
        return sum(self.glyphs[self.cmap[ord(c)]].width for c in text) * size / self.upm + track * (len(text) - 1)

    def text(self, x, y, text, size, fill, anchor="start", track=0):
        x -= {"start": 0, "middle": 0.5, "end": 1}[anchor] * self.width(text, size, track)
        k = size / self.upm
        pen = SVGPathPen(self.glyphs, ntos=lambda v: f"{v:.2f}".rstrip("0").rstrip("."))
        for c in text:
            glyph = self.glyphs[self.cmap[ord(c)]]
            glyph.draw(TransformPen(pen, (k, 0, 0, -k, x, y)))
            x += glyph.width * k + track
        return f'<path fill="{fill}" d="{pen.getCommands()}"/>'


BOLD, SEMI, REGULAR, CODE = Face("segoeuib.ttf"), Face("seguisb.ttf"), Face("segoeui.ttf"), Face("consolab.ttf")


def mark(color, x=0, y=0, k=1):
    """Portal mit Schlüsselloch, dieselbe Geometrie wie in der App (components/Logo.tsx)."""
    return (f'<g transform="translate({x} {y}) scale({k})" fill="none" stroke="{color}">'
            '<path d="M15 53V29a17 17 0 0 1 34 0V53" stroke-width="6"/>'
            '<path d="M32 36V45" stroke-width="5" stroke-linecap="round"/>'
            f'<circle cx="32" cy="30" r="6" fill="{color}" stroke="none"/></g>')


def svg(name, w, h, title, body, view=None):
    (OUT / f"{name}.svg").write_text(
        f'<svg xmlns="http://www.w3.org/2000/svg" width="{w}" height="{h}" viewBox="{view or f"0 0 {w} {h}"}" '
        f'role="img" aria-label="{title}">\n<title>{title}</title>\n' + "\n".join(body) + "\n</svg>\n",
        encoding="utf-8", newline="\n")


def rect(x, y, w, h, stroke, fill="none"):
    return f'<rect x="{x + .5}" y="{y + .5}" width="{w - 1}" height="{h - 1}" rx="6" fill="{fill}" stroke="{stroke}"/>'


def line(x1, y1, x2, y2, stroke):
    return f'<path d="M{x1} {y1}L{x2} {y2}" stroke="{stroke}" fill="none"/>'


def arrow(x1, x2, y, color, both=False):
    head = f"M{x2 - 6} {y - 4}L{x2} {y}L{x2 - 6} {y + 4}"
    if both:
        head += f"M{x1 + 6} {y - 4}L{x1} {y}L{x1 + 6} {y + 4}"
    return f'<path d="M{x1} {y}H{x2}{head}" stroke="{color}" fill="none"/>'


def logos():
    for name, color in (("black", BLACK), ("white", WHITE)):
        svg(f"mark-{name}", 512, 512, "Talvix", [mark(color)], "0 0 64 64")
        # Zuschnitt auf die Kontur: Das Logo steht in der README bündig und ohne Leerraum.
        end = round(56 + BOLD.width("Talvix", 50, -1))
        svg(f"logo-{name}", end * 4, 48 * 4, "Talvix",
            [mark(color, -12, -7), BOLD.text(56, 46, "Talvix", 50, color, track=-1)], f"0 0 {end} 48")
    # Zeichen im inneren Kreis, damit auch ein runder Zuschnitt nichts abschneidet
    svg("avatar", 512, 512, "Talvix", [f'<path fill="{BLACK}" d="M0 0H512V512H0z"/>', mark(WHITE, 32, 39, 7)])


def banner():
    c, floor, left = THEMES["dark"], 492, 80
    b = [f'<path fill="{BLACK}" d="M0 0H1280V640H0z"/>']
    b.append(mark(WHITE, 1200 - 52 * 8.5, floor - 53 * 8.5, 8.5))
    b.append(BOLD.text(left - 2, 262, "Talvix", 156, WHITE, track=-4))
    b.append(REGULAR.text(left, 336, "ERP für Einkauf, Lager, Verkauf", 36, WHITE))
    b.append(REGULAR.text(left, 384, "und Buchhaltung im eigenen Haus", 36, WHITE))
    b.append(line(left, floor + .5, 1200, floor + .5, c["line"]))
    steps = [("ME21N", "Bestellung"), ("MIGO", "Wareneingang"), ("MIRO", "Eingangsrechnung"), ("F-53", "Zahlungsausgang")]
    for i, (code, label) in enumerate(steps):
        x = left + i * 260  # der letzte Schritt steht bündig unter dem Portal
        b.append(f'<path fill="{WHITE}" d="M{x} {floor - 4}h9v9h-9z"/>')
        b.append(CODE.text(x, floor + 46, code, 28, WHITE))
        b.append(REGULAR.text(x, floor + 78, label, 22, c["muted"]))
    svg("banner-bw", 1280, 640, "Talvix: ERP für Einkauf, Lager, Verkauf und Buchhaltung im eigenen Haus", b)


def architecture(theme):
    c = THEMES[theme]
    ink, muted, stroke = c["ink"], c["muted"], c["line"]

    def box(x, y, w, h, title, sub):
        return [rect(x, y, w, h, stroke), SEMI.text(x + 18, y + 29, title, 17, ink), REGULAR.text(x + 18, y + 50, sub, 14, muted)]

    b = []
    for y, title, sub in ((0, "Windows-App", "Electron"), (108, "Browser", "auch am Smartphone"), (216, "Kasse, Programme", "mit API-Key")):
        b += box(0, y, 210, 68, title, sub)
    for y, label in ((34, "WebSocket"), (142, "WebSocket"), (250, "REST")):
        b += [arrow(218, 332, y, ink, both=y < 200), REGULAR.text(275, y - 9, label, 14, muted, "middle")]
    b += [rect(340, 0, 280, 284, ink, ink), SEMI.text(360, 34, "Server", 20, c["paper"]),
          REGULAR.text(600, 34, "Go", 15, c["paper"], "end")]
    for i, row in enumerate(("Transaktionen und Masken", "Rechte und Sperren", "Buchungen und Belegfluss", "E-Rechnung und Exporte")):
        y = 58 + i * 56
        b += [line(360, y + .5, 600, y + .5, stroke), REGULAR.text(360, y + 34, row, 16, c["paper"])]
    b += [arrow(628, 732, 88, ink, both=True), REGULAR.text(680, 79, "SQL", 14, muted, "middle")]
    b += [rect(740, 0, 220, 176, stroke), SEMI.text(758, 34, "PostgreSQL", 20, ink)]
    for i, (row, sub) in enumerate((("Row-Level Security", "trennt die Mandanten"), ("Audit-Log", "mit Hashkette"))):
        y = 58 + i * 59
        b += [line(758, y + .5, 942, y + .5, stroke), REGULAR.text(758, y + 25, row, 16, ink), REGULAR.text(758, y + 45, sub, 14, muted)]
    b += [arrow(628, 732, 250, ink), REGULAR.text(680, 241, "Webhooks", 14, muted, "middle")]
    b += box(740, 216, 220, 68, "Fremde Systeme", "auch über Connectoren")
    svg(f"architektur-{theme}", 960, 284, "Architektur von Talvix", b)


def docflow(theme):
    c = THEMES[theme]
    b = []
    rows = (("Einkauf", (("ME21N", "Bestellung"), ("MIGO", "Wareneingang"), ("MIRO", "Eingangsrechnung"), ("F-53", "Zahlungsausgang"))),
            ("Verkauf", (("VA01", "Kundenauftrag"), ("VL01N", "Warenausgang"), ("VF01", "Faktura"), ("F-28", "Zahlungseingang"))),
            ("Kasse", ((None, "Kassensystem"), ("ZKASSE", "Kassenumsatz"))))
    for r, (name, steps) in enumerate(rows):
        y = r * 100
        b.append(SEMI.text(0, y + 42, name, 17, c["ink"]))
        for i, (code, label) in enumerate(steps):
            x = 120 + i * 220
            books = i > 0
            b.append(rect(x, y, 180, 72, c["ink"] if books else c["line"], c["ink"] if books else "none"))
            b.append(CODE.text(x + 16, y + 31, code, 18, c["paper"] if books else c["ink"]) if code else SEMI.text(x + 16, y + 31, "Bon", 17, c["ink"]))
            b.append(REGULAR.text(x + 16, y + 54, label, 15, c["paper"] if books else c["muted"]))
            if i:
                b.append(arrow(x - 34, x - 6, y + 36, c["ink"]))
    b += [rect(120, 296, 16, 16, c["ink"], c["ink"]).replace('rx="6"', 'rx="3"'),
          REGULAR.text(146, 309, "bucht automatisch in die Buchhaltung (FBL3N)", 14, c["muted"])]
    svg(f"belegfluss-{theme}", 960, 314, "Belegfluss in Einkauf, Verkauf und Kasse", b)


def pngs():
    with sync_playwright() as p:
        browser = p.chromium.launch(channel="chrome")
        for name in ("mark-black", "mark-white", "logo-black", "logo-white", "avatar", "banner-bw"):
            page = browser.new_page(viewport={"width": 1280, "height": 640})
            page.set_content("<style>body{margin:0}svg{display:block}</style>" + (OUT / f"{name}.svg").read_text(encoding="utf-8"))
            page.locator("svg").screenshot(path=OUT / f"{name}.png", omit_background=True)
            page.close()
        browser.close()


if __name__ == "__main__":
    OUT.mkdir(parents=True, exist_ok=True)
    logos()
    banner()
    for t in THEMES:
        architecture(t)
        docflow(t)
    pngs()
    for f in sorted(OUT.glob("*.[ps][nv]g")):
        print(f.name, f.stat().st_size)
