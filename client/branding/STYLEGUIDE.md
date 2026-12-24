# Talvix Brand Styleguide (Mini)

**Produkt:** Talvix — Open-Source-Portal zum Verbinden, Verwalten und Absichern
von Unternehmenssystemen (Zugang, SSO, Benutzer/Rollen, Audit, Connectoren).
**Ton:** sachlich, kompetent, modern. **Lizenz der Assets:** CC BY 4.0 (s. u.).

---

## 1. Logo-Konzepte (Auswahl)

| # | Richtung | Idee | Bewertung |
|---|---|---|---|
| A | **Portal + Knoten-Schlüsselloch** | Bogen-Tor (Zugang) mit Schlüsselloch in Knotenform (Verbindung, Identität) | **Gewählt.** Verbindet die beiden Kernbotschaften „Zugang“ + „verbundene Systeme“ in einem Zeichen; eigenständige Silhouette; als App-Icon stark; ohne jede SAP-Anmutung. |
| B | Vernetzte Knoten (V-Formation) | Zentralknoten mit drei Zielknoten, oberster in Koralle | Sauber, aber generisch („Netzwerk“ allein sagt nichts über Zugang/Identität); als Sekundärmotiv in Illustrationen nutzbar. |
| C | T/V-Monogramm mit Knotenpunkt | Buchstabe T, dessen Stamm ins V übergeht, Punkt am Arm | Buchstäblich, aber schwergewichtiger und weniger skalierbar (Fuß-Notch bei kleinen Größen); verworfen. |

**Gewähltes Zeichen (A):** Petrol-Teal-Portalbogen, darin ein korallenroter
Knoten (Kreis + Stiel) als Schlüsselloch. Der Knoten kann allein als
Sekundärzeichen (z. B. Ladeindikator, Connector-Markierung) verwendet werden.

## 2. Konstruktion & Schutzraum

- Zeichenraster: 64×64. Bogen: Strichstärke 6 Einheiten, Halbbogen Radius 17,
  Zentrum (32, 29); Schlüsselloch: Kreis r=6 bei (32, 30), Stiel bis y=45.
- **Schutzraum:** rundum `x` = 25 % der Zeichenbreite (bei 64er-Raster: 16 Einheiten).
  Keine Texte, Linien oder Bildelemente in diesem Bereich.
- **Mindestgrößen:** Symbol allein ≥ 16 px (digital); horizontales Logo ≥ 88 px
  Breite; gestapeltes Logo ≥ 28 mm (Print). Unter 16 px nur das App-Icon (Kachel) verwenden.

## 3. Farben

| Token | Hex | Rolle | Kontrast (gemessen) |
|---|---|---|---|
| `--brand-primary` | `#0E7569` Talvix-Teal | Primär (Portal, Links, aktive Zustände) | auf Weiß **5.57:1** (AA ✓), Weiß darauf 5.57:1 (AA ✓) |
| `--brand-primary-dark` | `#0A5C54` | Hover/Pressed, Verläufe | — |
| `--brand-primary-light` | `#2AB7A5` | Primär auf dunklem Grund | auf `#14201E` **6.70:1** (AA ✓) |
| `--brand-accent` | `#FF6B4A` Signal-Koralle | Knoten, Highlights | auf Weiß 2.82:1 (**nur groß/grafisch, kein Fließtext**), auf `#14201E` **5.94:1** (AA ✓) |
| `--brand-accent-on-dark` | `#FF8A70` | Akzent im Dark Mode | auf `#14201E` **7.27:1** (AAA ✓) |
| `--brand-ink` | `#14201E` | Text/Dunkelgrund | auf Weiß 16.73:1 (AAA ✓) |
| `--brand-slate` | `#5B6B66` | Sekundärtext | auf Weiß 5.62:1 (AA ✓) |
| `--brand-mist` | `#E8EFEC` | Flächen/Zeilen | Ink darauf 14.33:1 (AAA ✓) |
| `--brand-paper` | `#FFFFFF` | Hintergrund | — |

Regeln: Maximal **eine** Akzentfarbe pro Komposition einsetzen. Kein Blau/Gold
(keine SAP-Anmutung). Auf bunten/fotografischen Hintergründen die Kachel-
(App-Icon-) oder Weiß-Variante verwenden. Dark Mode: `--brand-primary-light`
und `--brand-accent-on-dark` statt der Light-Werte (Tokens: `tokens.css`).

## 4. Typografie

- **Inter** (frei, SIL OFL) — Wortmarke: Inter Bold, Laufweite −0.5 ‰;
  Interface/Fließtext: Inter Regular/Medium. Fallback: Segoe UI, Arial.
- Monospace für Codes/IDs: JetBrains Mono (Stack: `tokens.css`).
- Wortmarke immer „Talvix“ (Groß-T, Rest klein) schreiben — nie „TALVIX“ als
  Logo-Ersatz, keine anderen Schriftschnitte für die Wortmarke.

## 5. Dateien

| Datei | Zweck |
|---|---|
| `logo/icon.svg` | Symbol pur (transparent) |
| `logo/app-icon.svg` | Symbol auf Teal-Kachel (App/Favicon-Grundlage) |
| `logo/logo-horizontal.svg` | Horizontal-Logo (Standard) |
| `logo/logo-stacked.svg` | Gestapeltes Logo (Quadrate, Login groß) |
| `logo/logo-horizontal-mono-black.svg` / `-white.svg` | Einfarbig (Fax/Druck/Wasserzeichen; Weiß nur auf Dunkel) |
| `favicon/favicon.svg`, `favicon-32.png`, `favicon-16.png`, `favicon.ico` | Browser-Favicons |
| `app-icon/icon-512.png` | App-Icon 512×512 (Store/Installer) |
| `social-preview-1280x640.png`, `social-preview.svg` | GitHub-Social-Preview (1280×640) |
| `readme-header.png` / `readme-header.svg` | README-Kopfbild |
| `installer/nsis-banner-164x314.png` | NSIS-Installer-Sidebar (164×314) |
| `tokens.css` | Farb-/Schrift-Tokens fürs Design-System |
| `tools/render-brand.py` | Reproduzierbares Rendern der PNGs (PIL) |
| `concepts/` | Die drei Entwürfe A/B/C zur Nachvollziehbarkeit |

Client-Integration: `client/build/icon.ico` + `icon.png` werden von
`render-brand.py` erzeugt (Portal-Zeichen auf Teal-Kachel); die UI nutzt das
Zeichen über `components/Logo.tsx`.

## 6. Erlaubt / verboten

**Erlaubt:** Proportionen unverändert skalieren; auf Weiß, Mist oder Ink
platzieren; Mono-Varianten bei Einfarb-Druck; Knoten-Einzelelement als
grafisches Sekundärzeichen (Social Media, Deko) in Markenfarben.

**Verboten:** Farben außerhalb der Palette (insbesondere Blau/Gold-Kombinationen);
Schlagschatten, Verläufe/3D im Zeichen; Drehen, Spiegeln, Verzerren; Umkonturieren
oder Nachzeichnen mit anderen Proportionen; Wortmarke in anderer Schrift/Farbe
als Ink/Weiß setzen; das Zeichen als Teil fremder Wort-Bild-Marken verwenden;
SAP-Logos, -Screenshots oder -Icons in Talvix-Materialien einbetten.

## 7. Rechtliches

Alle Assets in diesem Ordner sind eigene, ohne fremde Marken-/Stockelemente
erstellte Arbeiten und stehen unter **CC BY 4.0** (Namensnennung: „Talvix“).
Die Software selbst ist Open Source (Apache-2.0 angestrebt, s. Projekt-README).
