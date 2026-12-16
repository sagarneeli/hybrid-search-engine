#!/usr/bin/env bash
# Downloads the meaning model into data/model and checks every file.
set -euo pipefail
cd "$(dirname "$0")/.."
revision=6fc8051fab2a1e0ee76689cf08c853792ac285e7
base=https://huggingface.co/minishlab/potion-retrieval-32M/resolve/$revision
mkdir -p data/model
for file in model.safetensors tokenizer.json config.json; do
  [ -f "data/model/$file" ] || curl -fsSL --retry 3 -o "data/model/$file" "$base/$file"
done
if [ -f scripts/model.sha256 ]; then
  (cd data/model && shasum -a 256 -c ../../scripts/model.sha256)
fi
