"""Rendert Talvix-Branding-PNGs (Konzepte, App-Icon, Favicons, Social Preview,
Installer-Banner, Client-ICO) rein mit Python/PIL — reproduzierbar ohne
externe Bilddienste. Aufruf: python client/branding/tools/render-brand.py"""
import os, struct, zlib
from PIL import Image, ImageDraw, ImageFont

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
TEAL = (14, 117, 105)        # #0E7569
TEAL_DARK = (10, 92, 84)     # #0A5C54
CORAL = (255, 107, 74)       # #FF6B4A
INK = (20, 32, 30)           # #14201E
WHITE = (255, 255, 255)
SS = 4  # Supersampling

def out(*parts):
    p = os.path.join(ROOT, *parts)
    os.makedirs(os.path.dirname(p), exist_ok=True)
    return p

def font(size, bold=True):
    names = ["segoeuib.ttf", "seguisb.ttf"] if bold else ["segoeui.ttf"]
    for n in names:
        p = os.path.join("C:\\Windows\\Fonts", n)
        if os.path.exists(p):
            return ImageFont.truetype(p, size)
    return ImageFont.load_default()

def draw_arch(d, cx, cy, s, color, width):
    """Portal-Bogen: zwei Vertikalen + oberer Halbbogen. s = halbe Breite.
    Vertikalen verbinden nahtlos mit dem Halbbogen (keine Stufe/Lücke)."""
    # Der Halbbogen (180->360°) hat seine Endpunkte bei (cx-s, cy) und (cx+s, cy).
    # Vertikalen laufen von unten (cy+s) bis zum Bogen-Ansatz bei cy.
    # Leichtes Überlappen (width/2) vermeidet Anti-Aliasing-Lücken.
    overlap = max(1, int(width * 0.5))
    d.line([(cx - s, cy + s), (cx - s, cy - overlap)], fill=color, width=width)
    d.line([(cx + s, cy + s), (cx + s, cy - overlap)], fill=color, width=width)
    # Echter Halbkreis: BBox um den Mittelpunkt (cx,cy), Radius s.
    d.arc([cx - s, cy - s, cx + s, cy + s], 180, 360, fill=color, width=width)

def draw_keyhole(d, cx, cy, s, node_color):
    r = int(s * 0.34)
    d.ellipse([cx - r, cy - r, cx + r, cy + r], fill=node_color)
    w = max(4, int(s * 0.30))
    y2 = cy + int(s * 0.95)
    d.line([(cx, cy + int(r * 0.7)), (cx, y2)], fill=node_color, width=w)
    # Runder Abschluss des Stiels
    d.ellipse([cx - w // 2, y2 - w // 2, cx + w // 2, y2 + w // 2], fill=node_color)

def finish(img, path, size=None):
    if size:
        img = img.resize(size, Image.LANCZOS)
    img.save(path)
    print("->", path, img.size)

# ---------- Konzept A: Portal + Knoten-Schlüsselloch ----------
def concept_a():
    S = 1024 * SS
    img = Image.new("RGBA", (S, S), (255, 255, 255, 255))
    d = ImageDraw.Draw(img)
    c = S // 2
    s = int(S * 0.26)
    draw_arch(d, c, c, s, TEAL + (255,), int(S * 0.055))
    draw_keyhole(d, c, c - int(S * 0.02), s, CORAL + (255,))
    finish(img, out("concepts", "concept-a-portal.png"), (1024, 1024))

# ---------- Konzept B: Vernetzte Knoten (V-Formation) ----------
def concept_b():
    S = 1024 * SS
    img = Image.new("RGBA", (S, S), (255, 255, 255, 255))
    d = ImageDraw.Draw(img)
    center = (S * 0.5, S * 0.66)
    nodes = [(0.31, 0.36, TEAL), (0.5, 0.27, CORAL), (0.69, 0.36, TEAL)]
    for fx, fy, col in nodes:
        p = (S * fx, S * fy)
        d.line([center, p], fill=TEAL + (255,), width=int(S * 0.024))
    r_big = int(S * 0.068)
    d.ellipse([center[0] - r_big, center[1] - r_big, center[0] + r_big, center[1] + r_big], fill=TEAL + (255,))
    for fx, fy, col in nodes:
        p = (S * fx, S * fy)
        r = int(S * 0.046)
        d.ellipse([p[0] - r, p[1] - r, p[0] + r, p[1] + r], fill=col + (255,))
    finish(img, out("concepts", "concept-b-network.png"), (1024, 1024))

# ---------- Konzept C: T/V-Monogramm mit Knotenpunkt ----------
def concept_c():
    S = 1024 * SS
    img = Image.new("RGBA", (S, S), (255, 255, 255, 255))
    d = ImageDraw.Draw(img)
    w = int(S * 0.085)
    # T-Balken
    d.rectangle([S * 0.25, S * 0.26, S * 0.75, S * 0.26 + w], fill=TEAL + (255,))
    # V aus dem Stamm
    d.line([(S * 0.35, S * 0.26 + w), (S * 0.5, S * 0.64)], fill=TEAL + (255,), width=w, joint="curve")
    d.line([(S * 0.5, S * 0.64), (S * 0.65, S * 0.26 + w)], fill=TEAL + (255,), width=w, joint="curve")
    # Knoten am rechten V-Ende
    r = int(S * 0.045)
    cx, cy = S * 0.65, S * 0.26 + w
    d.ellipse([cx - r, cy - r, cx + r, cy + r], fill=CORAL + (255,))
    finish(img, out("concepts", "concept-c-monogram.png"), (1024, 1024))

# ---------- App-Icon (gewähltes Konzept auf farbigem Grund) ----------
def app_icon(size):
    S = size * SS
    img = Image.new("RGBA", (S, S), (0, 0, 0, 0))
    d = ImageDraw.Draw(img)
    rad = int(S * 0.22)
    d.rounded_rectangle([0, 0, S - 1, S - 1], radius=rad, fill=TEAL + (255,))
    c = S // 2
    s = int(S * 0.27)
    draw_arch(d, c, c + int(S * 0.02), s, WHITE + (255,), max(4, int(S * 0.06)))
    draw_keyhole(d, c, c, s, CORAL + (255,))
    return img.resize((size, size), Image.LANCZOS)

def favicon(size):
    return app_icon(size)

# ---------- Social Preview / README-Header (1280x640) ----------
def social_preview():
    W, H = 1280, 640
    img = Image.new("RGB", (W, H), INK)
    d = ImageDraw.Draw(img)
    # dezenter Verlauf: dunkler Teal-Schimmer links
    for x in range(W):
        t = x / W
        shade = int(26 * (1 - t))
        if shade:
            d.line([(x, 0), (x, H)], fill=(INK[0] + shade // 3, INK[1] + shade, INK[2] + shade - 4))
    # Icon links (512er auf transparent ist vorbereitet: neu zeichnen)
    S = 640
    tile = Image.new("RGBA", (S, S), (0, 0, 0, 0))
    td = ImageDraw.Draw(tile)
    td.rounded_rectangle([0, 0, S - 1, S - 1], radius=int(S * 0.22), fill=TEAL + (255,))
    c = S // 2
    s = int(S * 0.27)
    draw_arch(td, c, c + int(S * 0.02), s, WHITE + (255,), int(S * 0.06))
    draw_keyhole(td, c, c, s, CORAL + (255,))
    tile = tile.resize((300, 300), Image.LANCZOS)
    img.paste(tile, (90, 170), tile)
    # Textblock
    d = ImageDraw.Draw(img)
    d.text((440, 215), "Talvix", font=font(104, True), fill=(255, 255, 255))
    d.text((444, 345), "Verbinden. Verwalten. Absichern.", font=font(38, False), fill=(168, 220, 205))
    d.text((444, 405), "ERP für Einkauf, Lager, Verkauf und Buchhaltung", font=font(25, False), fill=(160, 175, 170))
    # Konnektor-Punkte rechts oben als Motiv
    for (x, y, r, col) in [(1120, 90, 10, CORAL), (1180, 130, 7, TEAL), (1085, 150, 6, (140, 160, 150)), (1160, 185, 5, CORAL)]:
        d.ellipse([x - r, y - r, x + r, y + r], fill=col)
    finish(img, out("social-preview-1280x640.png"))
    finish(img.crop((0, 60, W, 580)), out("readme-header.png"))

# ---------- Installer-Banner (NSIS-Sidebar 164x314) ----------
def installer_banner():
    W, H = 164, 314
    img = Image.new("RGB", (W, H), TEAL)
    d = ImageDraw.Draw(img)
    icon = app_icon(120)
    # Icon ohne eigenen Hintergrund auf Banner (quadratisch transparent wäre nötig) —
    # hier Icon-Kachel direkt verwenden:
    img.paste(icon.resize((104, 104), Image.LANCZOS), (30, 34), icon.resize((104, 104), Image.LANCZOS))
    d = ImageDraw.Draw(img)
    f = font(27, True)
    word = "TALVIX"
    tw = d.textlength(word, font=f)
    d.text(((W - tw) / 2, 165), word, font=f, fill=(255, 255, 255))
    d.text(((W - d.textlength("ERP", font=font(17, True))) / 2, 200), "ERP", font=font(17, True), fill=(255, 210, 195))
    d.line([(52, 238), (112, 238)], fill=CORAL + (255,) if len(CORAL) == 3 else CORAL, width=4)
    f2 = font(13, False)
    d.text(((W - d.textlength("Verbinden · Verwalten", font=f2)) / 2, 252), "Verbinden · Verwalten", font=f2, fill=(220, 240, 235))
    d.text(((W - d.textlength("· Absichern ·", font=f2)) / 2, 272), "· Absichern ·", font=f2, fill=(220, 240, 235))
    finish(img, out("installer", "nsis-banner-164x314.png"))

# ---------- ICO für den Client (mehrere Größen) ----------
def write_ico(path, sizes):
    import io as _io
    images = []
    for s in sizes:
        im = app_icon(s)
        buf = _io.BytesIO()
        im.save(buf, format="PNG")
        images.append((s, buf.getvalue()))
    header = struct.pack("<HHH", 0, 1, len(images))
    offset = len(header) + 16 * len(images)
    entries = b""
    data = b""
    for s, png in images:
        wh = 0 if s >= 256 else s
        entries += struct.pack("<BBBBHHII", wh, wh, 0, 0, 1, 32, len(png), offset)
        data += png
        offset += len(png)
    with open(path, "wb") as f:
        f.write(header + entries + data)
    print("->", path, os.path.getsize(path), "bytes")

def main():
    concept_a(); concept_b(); concept_c()
    client_build = os.path.join(ROOT, "..", "client", "build")
    os.makedirs(client_build, exist_ok=True)
    app512 = app_icon(512)
    finish(app512, out("app-icon", "icon-512.png"))
    write_ico(os.path.join(client_build, "icon.ico"), [256, 128, 64, 48, 32, 16])
    app512.save(os.path.join(client_build, "icon.png"))
    print("-> client/build/icon.png")
    for sz in (32, 16):
        favicon(sz).save(out("favicon", f"favicon-{sz}.png"))
        print(f"-> favicon-{sz}.png")
    social_preview()
    installer_banner()

if __name__ == "__main__":
    main()
