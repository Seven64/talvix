# Design: Quiet

Gilt für alles unter `client/`. Genre ist ausschließlich **Quiet**; kein Mix mit Character, Atmosphere, Data oder Loud.
Werte stehen nur in `client/src/renderer/styles/theme.css`, Regeln in `styles/sap.css`, Icons in `components/Icon.tsx`.

## Prinzipien

1. **Ein Job pro Ansicht.** Was nicht zum Job gehört, wird leiser oder fliegt raus.
2. **Ruhe durch Weglassen.** Erst Abstand, dann Linie, zuletzt Fläche. Keine Karten in Karten.
3. **Arbeitsfähig bleiben.** Masken und Tabellen sind kompakt. Der Weißraum liegt an Rändern und zwischen Gruppen.
4. **Farbe heißt etwas.** Akzent = hier bist du oder hier geht es weiter. Grün, Gelb, Rot = Meldung oder Saldo.
5. **Tastatur zuerst.** Jede Aktion ist ohne Maus erreichbar, der Fokus immer sichtbar.

## Farb-Tokens

| Token | Light | Dark | Zweck |
|---|---|---|---|
| `--bg` | `#f5f5f4` | `#161616` | Rahmen, Navigation, Tabellenkopf |
| `--surface` | `#ffffff` | `#1d1d1d` | Arbeitsfläche, Dialog, Feld |
| `--sunken` | `#ececeb` | `#292929` | Hover, schreibgeschützt, Badge |
| `--line` | `#dededc` | `#363636` | Trennlinie, Rand ruhiger Buttons |
| `--line-strong` | `#8a8a86` | `#7a7a7a` | Rand von Eingabefeldern (mind. 3:1) |
| `--scrim` | 32 % Schwarz | 60 % Schwarz | Hinter Dialogen |
| `--ink` | `#1b1b1a` | `#ececea` | Text |
| `--ink-muted` | `#5a5a57` | `#a8a8a4` | Labels, Nebeninfo |
| `--ok` / `--ok-soft` | `#1d6b3c` / `#e6f1ea` | `#7cc795` / `#1d3325` | Meldung S |
| `--warn` / `--warn-soft` | `#7a5200` / `#f7eed9` | `#dcb25c` / `#3a2e14` | Meldung W |
| `--error` / `--error-soft` | `#a8201a` / `#f9e7e5` | `#f0938a` / `#43211f` | Meldung E/A, negativer Saldo, Zerstörendes |
| `--accent` | siehe unten | siehe unten | Fokus, Primäraktion, aktueller Schritt |
| `--on-accent` | `#ffffff` | `#161616` | Text auf Akzentfläche |
| `--accent-hover`, `--accent-soft` | abgeleitet | abgeleitet | Hover der Primäraktion, aktuelle Zeile |

Meldung I ist neutral (`--sunken`, `--ink`): Information ist keine eigene Farbe.

### System-Akzent

Genau ein Akzent ist gleichzeitig sichtbar. Er unterscheidet zugleich die Systeme und wird mit `data-accent` an `<html>` gesetzt.
Die Auswahl steht in `ACCENTS` (`stores/uiStore.ts`), die Werte in `theme.css`.

| Wert | Light | Dark |
|---|---|---|
| `teal` (Standard) | `#0e7569` | `#2ab7a5` |
| `blue` | `#1f5fbf` | `#86b4f5` |
| `orange` | `#a0430f` | `#f09a6a` |
| `graphite` | `#454a49` | `#c4cac8` |

Neue Akzente brauchen mind. 4.5:1 als Text auf `--bg`, `--surface`, `--sunken`, `--accent-soft` und unter `--on-accent`.
Kein Violett, kein Rot, Grün oder Gelb (belegt durch die Semantik).

### Systemkennung

Vier ruhige Töne unterscheiden Systeme: `--system-stone`, `--system-slate`, `--system-lagoon`, `--system-clay`. `data-system-color`
setzt daraus `--system`. Sie färben nur den 3 px hohen Streifen am oberen Rand und die Marke neben dem Systemnamen, nie Text,
Buttons oder Zustände. Name und Umgebung stehen immer daneben, PROD heißt ausgeschrieben „Produktivsystem“.

### Hell, Dunkel, System

`data-theme` an `<html>`: `light`, `dark` oder `system` (Standard, folgt `prefers-color-scheme`).
Farben immer als `light-dark(hell, dunkel)` in `theme.css`. Kein `[data-theme="dark"]` in anderen Dateien.

## Typografie

- `--font`: Systemschrift (Segoe UI). Nichts wird aus dem Netz geladen; die CSP verbietet es.
- `--mono`: nur T-Codes, IDs, Beträge, URLs, Tastenkürzel, JSON.
- Größen: `--text-sm` 12 (Labels, Tabellenkopf, Status), `--text-md` 13 (Standard), `--text-lg` 16 (Maskentitel),
  `--text-xl` 24 (Startseite, Anmeldung), `--text-hero` 40 (genau eine Zahl, z. B. der Belegwert im Belegfluss).
- Schriftstufen aus den Optionen (`data-text` an `<html>`: `small`, `large`, `xlarge`) ändern nur diese Tokens und `--control` in `theme.css`.
- Gewichte: 400 und 600. Labels klein und gedämpft, nie in Versalien. Beträge in Tabellen rechtsbündig.

## Raum, Form, Bewegung

- Abstand: `--space-1` bis `--space-5` = 4 / 8 / 16 / 24 / 32. Bedienhöhe `--control` 28, in Tabellen 24, Anmeldung 32.
- Ein Radius: `--radius` 6. `--shadow` nur für Schwebendes (Menü, Dialog, Toast, Palette).
- `--settle` mit `--time` (320 ms) für Erscheinendes, `--time-fast` (120 ms) für Hover. Nur `opacity` und `transform`.
- Nichts läuft dauerhaft. `prefers-reduced-motion` schaltet Bewegung zentral in `theme.css` ab.

## Komponenten

- **Button:** `.sap-btn` ruhig, `.sap-btn-primary` höchstens einmal je Ansicht oder Dialog, `.sap-btn-quiet` ohne Rand. Zerstörendes ist nie die Primäraktion.
- **Feld:** Label oben, Pflicht mit `*`, schreibgeschützt auf `--sunken` ohne Rand. Fehler: Rand und Satz darunter.
- **Gruppe:** `.sap-group` ohne Rahmen; Abstand 24 trennt.
- **Tabelle:** nur waagerechte Linien, keine Zebrastreifen, Kopf klebt oben, Summe unten. Aktuelle Zeile `--accent-soft`.
- **Tabs (Modi):** Nummer, Code, Titel; aktueller Tab mit 2 px Akzentlinie, sonst gedämpft. Nicht gesichert: Stift mit Text für Screenreader.
- **Liste mit Auswahl:** `.sap-list-row` in Dialogen (Modi, Meldungen), aktuelle Zeile `--accent-soft`.
- **Bezeichnung und Wert:** `.sap-facts` für Feldhilfe und Meldungsdetails.
- **Funktionsleiste:** empfohlene Funktion als Primäraktion, der technische Code nur im Tooltip.
- **Statuszeile:** eine Zeile, Symbol, Buchstabe und Textfarbe nach S/W/E; Klick öffnet die Einzelheiten, rechts Systemdaten.
- **Tasten:** Belegung nur in `shortcuts.ts`, Befehle nur in `commands.ts`. Hilfe und Tooltips lesen von dort (`keyText`, `withKey`).
- **Dialog:** eine Frage, höchstens zwei Antworten. Die sichere Antwort hat den Fokus.
- **Badge:** neutral. PROD ist gefüllt mit `--ink`, damit es ohne Signalfarbe auffällt.
- **Icon:** `<Icon name="save" size={16} />`, Strichstärke 1.75, Farbe erbt. Neue Zeichen als Pfad im 24er-Raster ergänzen. Nur-Icon-Buttons brauchen `aria-label`.
- **Logo:** in der Oberfläche einfarbig. Koralle bleibt App-Icon und Marketing vorbehalten.
- Klassen `sap-…`, IDs, `aria-label` und `aria-expanded` (Ordner im Baum) sind Schnittstelle für Tests und E2E.

## Zustände

| Zustand | Gestaltung | Copy |
|---|---|---|
| Leer | Ein gedämpfter Satz am Ort des Inhalts, falls möglich der nächste Schritt | „Nichts gefunden. Vielleicht hilft ein kürzerer Begriff.“ |
| Laden | Text in `--ink-muted`, Inhalt bleibt stehen, kein Spinner | „Einen Moment …“ |
| Fehler | `--error` am Ort des Problems, Eingaben bleiben erhalten | „Die Menge fehlt noch in Zeile 2.“ |
| Geschafft | Meldung S mit Belegnummer, kein Konfetti; der nächste Schritt wird Primäraktion | „Bestellung 4711 ist angelegt.“ |
| Gesperrt | Deckende Fläche, ein Feld | „Mit Ihrem Passwort geht es hier weiter.“ |

## Copy

- Deutsch, Sie-Form, kurze ganze Sätze. Erst was ist, dann was hilft.
- Buttons sind Verben: „Sichern“, „Verwerfen“. Nie „OK“ oder „Ja“.
- Keine Ausrufezeichen, keine Schuld („Ihre Eingabe ist ungültig“), keine internen Codes im Satz.
- Gedankenstriche sparsam: lieber Punkt oder Komma.

## Verbote

Verläufe, Violett, Emojis und Schriftzeichen als Icons, Glas/Blur, zweite Schriftfamilie, Hex-Werte außerhalb von `theme.css`,
Inline-Styles außer berechneten Maßen, farbige Seitenstreifen, Pillenformen, Deko-Illustrationen, Kennzahlkacheln ohne Aufgabe,
externe Schriften, Skripte oder Bilder.

## Signature Moment: der Belegfluss

Bestellung, Wareneingang, Rechnung und Buchung als eine ruhige Linie.

- Oben der Belegwert in `--text-hero`, darunter klein Partner und Belegnummer. Sonst nichts in dieser Größe.
- Schritte als Zeile mit Name, Nummer (`--mono`), Datum und Betrag, verbunden durch eine 1-px-Linie in `--line`.
- Erledigt: `--ink`. Offen: `--ink-muted`. Nur der aktuelle Schritt trägt den Akzent und die eine Primäraktion.
- Folgebelege stehen eingerückt unter ihrem Vorgänger, Buchungsbelege zuerst. Ein stornierter Betrag ist durchgestrichen, der
  Stornobeleg nennt im Text, was er aufhebt.
- Die Zeilen schwingen beim Öffnen nacheinander mit `--settle` ein. Enter öffnet den Beleg, Pfeiltasten wandern.
- „Als Tabelle“ zeigt dieselben Belege als gewöhnliche Tabelle.
- Die Command Bar (`Strg+K`) unterstützt: Belegnummer oder T-Code eintippen und dort landen.

## Cheap-Test (jede Antwort muss „ja“ sein)

1. Ist auf einem Graustufen-Bild noch klar, was als Nächstes zu tun ist?
2. Gibt es höchstens eine gefüllte Akzentfläche je Ansicht?
3. Kommt Grün, Gelb oder Rot nur bei Meldungen, Salden und zerstörenden Aktionen vor?
4. Findet `rg "#[0-9a-f]{3,8}\b|gradient" client/src/renderer --glob "*.{css,tsx}"` Farben nur in `theme.css`?
5. Sind alle Icons aus `Icon.tsx` und gleich stark?
6. Liegen Kanten auf gemeinsamen Fluchten, und stammen alle Abstände aus 4/8/16/24/32?
7. Fehlen Rahmen, die nur Abstand ersetzen?
8. Sagt jede leere Fläche in einem Satz, warum sie leer ist?
9. Ist der Fokus beim Durchtabben überall sichtbar, in Light und Dark?
10. Bleibt bei 1024x768 alles erreichbar, ohne waagerechtes Scrollen der Seite?
11. Könnte ein Wort, eine Linie oder ein Icon weg, ohne dass etwas fehlt? Dann ist es noch nicht fertig.
