#!/bin/sh
# Puts the released search index into data/index.bin, unless it is there, and checks it.
set -eu
cd "$(dirname "$0")/.."
url=https://github.com/sagarneeli/hybrid-search-engine/releases/download/index-2026-12-16/index.bin
mkdir -p data
if [ ! -f data/index.bin ]; then
  echo "Downloading the search index (94 MB)"
  if command -v curl >/dev/null; then curl -fsSL --retry 3 -o data/index.bin "$url"; else wget -qO data/index.bin "$url"; fi
fi
if command -v sha256sum >/dev/null; then sha256sum -c scripts/index.sha256; else shasum -a 256 -c scripts/index.sha256; fi
