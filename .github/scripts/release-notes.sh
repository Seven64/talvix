#!/usr/bin/env bash
# Baut den Text eines GitHub-Release aus dem Abschnitt der Version in CHANGELOG.md.
# Aufruf: release-notes.sh VERSION ja|nein(signiert) SHA256SUMS OWNER/REPO [CHANGELOG]
set -euo pipefail
version="$1" signed="$2" sums="$3" repo="$4" changelog="${5:-CHANGELOG.md}"
base="https://github.com/$repo/blob/v$version"

# Verweise im CHANGELOG sind relativ zum Repository, im Release brauchen sie die volle Adresse.
section="$(tr -d '\r' < "$changelog" | V="$version" awk '
  /^## / { on = index($0, "## [" ENVIRON["V"] "]") == 1; next }
  /^\[[^]]+\]: / { next }
  on { print }' | BASE="$base" perl -pe 's{\]\((?!https?://|mailto:|#)}{]($ENV{BASE}/}g')"
if [ -z "${section//[[:space:]]/}" ]; then
  echo "CHANGELOG.md hat keinen Abschnitt '## [$version]'" >&2
  exit 1
fi

echo "Windows-App **TALVIX-Setup-$version.exe** (empfohlen) oder MSI. Der Server wird separat installiert, siehe [Installationshandbuch]($base/docs/INSTALLATION.md)."
echo
if [ "$signed" = ja ]; then
  echo "Setup-EXE, MSI und alle Programmdateien darin sind signiert. So lässt sich das prüfen: [CODE-SIGNING.md]($base/docs/CODE-SIGNING.md#prüfen)."
else
  echo "**Die Pakete sind nicht signiert**, Windows zeigt beim Start eine Warnung. Vor dem Installieren die Prüfsumme vergleichen: [CODE-SIGNING.md]($base/docs/CODE-SIGNING.md#prüfen)."
fi
printf '%s\n\n' "$section"
echo "**Quelltext** zu diesen Paketen: Tag [\`v$version\`](https://github.com/$repo/tree/v$version)."
echo
echo "SHA-256 (auch in \`SHA256SUMS\`)"
echo '```'
cat "$sums"
echo '```'
