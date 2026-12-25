#!/usr/bin/env bash
# Prüft Beispielrechnungen mit fremden Werkzeugen: PDF gegen PDF/A-3 (veraPDF), XML
# und das in PDF eingebettete XML gegen EN 16931/XRechnung (KoSIT-Validator).
# Aufruf: erechnung-pruefen.sh ORDNER   (Versionen kommen aus der Umgebung, siehe ci.yml)
set -euo pipefail
dir="$(cd "${1:?Ordner mit Beispieldateien angeben}" && pwd)"
work="$(mktemp -d)"
fail() { echo "::error::$*"; exit 1; }

# Unterordner sind erlaubt, Sonderzeichen in Namen auch.
mapfile -d '' -t pdfs < <(find "$dir" -type f -iname '*.pdf' -print0 | sort -z)
mapfile -d '' -t xmls < <(find "$dir" -type f -iname '*.xml' -print0 | sort -z)
echo "Beispiele: ${#pdfs[@]} PDF, ${#xmls[@]} XML"
[ "${#pdfs[@]}" -gt 0 ] || fail "keine PDF-Beispiele in $dir"
[ "${#xmls[@]}" -gt 0 ] || fail "keine XML-Beispiele in $dir"

download() { # url sha256 ziel
  curl -fsSL --retry 3 -o "$3" "$1"
  echo "$2  $3" | sha256sum -c - || fail "Prüfsumme von $1 stimmt nicht"
}

echo "== veraPDF ($VERAPDF_IMAGE), Profil $VERAPDF_FLAVOUR"
chmod -R a+rX "$dir" # der Container läuft mit eigenem Benutzer
status=0
docker run --rm --network none -v "$dir:/data:ro" "$VERAPDF_IMAGE" \
  --flavour "$VERAPDF_FLAVOUR" --format text --verbose "${pdfs[@]/#$dir//data}" | tee "$work/verapdf.txt" || status=$?
[ "$status" = 0 ] || fail "veraPDF: Exit-Code $status, mindestens eine Datei ist nicht PDF/A-3-konform"
passed="$(grep -c '^PASS ' "$work/verapdf.txt" || true)"
[ "$passed" = "${#pdfs[@]}" ] || fail "veraPDF bestätigt $passed von ${#pdfs[@]} Dateien"

echo "== Eingebettetes XML entnehmen"
i=0
for pdf in "${pdfs[@]}"; do
  i=$((i + 1))
  mkdir -p "$work/xml/$i"
  pdfdetach -saveall -o "$work/xml/$i" "$pdf"
  mapfile -d '' -t found < <(find "$work/xml/$i" -type f -iname '*.xml' -print0)
  [ "${#found[@]}" = 1 ] || fail "$(basename "$pdf"): ${#found[@]} XML-Anhänge, erwartet einen"
  mv "${found[0]}" "$work/xml/$i-$(basename "$pdf" .pdf).xml"
  xmls+=("$work/xml/$i-$(basename "$pdf" .pdf).xml")
done

echo "== KoSIT-Validator"
download "$KOSIT_VALIDATOR_URL" "$KOSIT_VALIDATOR_SHA256" "$work/validator.jar"
download "$KOSIT_CONFIG_URL" "$KOSIT_CONFIG_SHA256" "$work/config.zip"
unzip -q "$work/config.zip" -d "$work/config"
scenarios="$(find "$work/config" -name scenarios.xml -print -quit)"
[ -n "$scenarios" ] || fail "scenarios.xml fehlt in der Konfiguration"
reports="$dir/berichte"
mkdir -p "$reports"
# Exit-Code = Zahl der abgelehnten Dateien
java -jar "$work/validator.jar" -s "$scenarios" -r "$(dirname "$scenarios")" -h -o "$reports" "${xmls[@]}" ||
  fail "KoSIT-Validator lehnt Dateien ab, siehe Berichte im Artefakt"
echo "Geprüft: ${#pdfs[@]} PDF, ${#xmls[@]} XML"
