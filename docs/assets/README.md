# Bilder für GitHub

Schwarz-Weiß-Set aus `#0A0A0A` und `#FFFFFF`. Das Zeichen hat dieselbe Geometrie wie in der App.

| Datei | Zweck |
|---|---|
| `mark-black`, `mark-white` (SVG, PNG) | Zeichen allein, transparent |
| `logo-black`, `logo-white` (SVG, PNG) | Zeichen mit Schriftzug, transparent; `black` für hellen, `white` für dunklen Grund |
| `avatar` (SVG, PNG) | Quadratisches Profilbild, 512 × 512, auch rund zugeschnitten lesbar |
| `banner-bw` (SVG, PNG) | Social Preview, 1280 × 640 |
| `architektur-*`, `belegfluss-*` (SVG) | Diagramme der README für hellen und dunklen Modus |

Alles neu erzeugen: `python client/branding/tools/render-bw.py`. Texte und Farben stehen im Skript, die Bilder nicht von Hand ändern.

## Auf GitHub hochladen

GitHub übernimmt diese beiden Bilder nicht aus dem Repository.

- **Social Preview:** im Repository *Settings → General → Social preview → Edit → Upload an image*, dann `banner-bw.png` wählen.
- **Profilbild:** im Konto *Settings → Public profile → Profile picture → Edit → Upload a photo*, dann `avatar.png` wählen. Ein Repository
  hat kein eigenes Bild, GitHub zeigt dort das des Kontos.
