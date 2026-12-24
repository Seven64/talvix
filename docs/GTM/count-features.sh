#!/usr/bin/env bash
# Zählt die MoSCoW-Prioritäten im Funktionskatalog, getrennt nach Bereich.
# Verwendung: docs/GTM/count-features.sh [pfad/zur/FEATURE_MATRIX.md]
set -euo pipefail

FILE="${1:-docs/GTM/FEATURE_MATRIX.md}"

if [[ ! -f "$FILE" ]]; then
  echo "Datei nicht gefunden: $FILE" >&2
  exit 1
fi

echo "=== MoSCoW-Zählung: $FILE ==="

total=0
for sec in A B C; do
  m=$(grep -cE "^\| ${sec}[0-9]+\.[0-9]+ \|.*\| M \|"  "$FILE" || true)
  s=$(grep -cE "^\| ${sec}[0-9]+\.[0-9]+ \|.*\| S \|"  "$FILE" || true)
  c=$(grep -cE "^\| ${sec}[0-9]+\.[0-9]+ \|.*\| C \|"  "$FILE" || true)
  w=$(grep -cE "^\| ${sec}[0-9]+\.[0-9]+ \|.*\| \*\*W\*\* \|" "$FILE" || true)
  sub=$((m+s+c+w))
  total=$((total+sub))
  printf '  %s: M=%-3d S=%-3d C=%-3d W=%-3d  (Zwischensumme %d)\n' "$sec" "$m" "$s" "$c" "$w" "$sub"
done

tm=$(grep -cE "^\| [ABC][0-9]+\.[0-9]+ \|.*\| M \|"        "$FILE" || true)
ts=$(grep -cE "^\| [ABC][0-9]+\.[0-9]+ \|.*\| S \|"        "$FILE" || true)
tc=$(grep -cE "^\| [ABC][0-9]+\.[0-9]+ \|.*\| C \|"        "$FILE" || true)
tw=$(grep -cE "^\| [ABC][0-9]+\.[0-9]+ \|.*\| \*\*W\*\* \|" "$FILE" || true)

echo "  ---"
printf '  GESAMT: M=%d S=%d C=%d W=%d  (Summe %d)\n' "$tm" "$ts" "$tc" "$tw" "$total"

if [[ "$total" -ne $((tm+ts+tc+tw)) ]]; then
  echo "  WARNUNG: Abschnittssummen stimmen nicht mit der Gesamtsumme überein" >&2
  exit 1
fi
