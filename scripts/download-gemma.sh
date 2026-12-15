#!/bin/sh
# Download Myira's model and its vision file into /data/models/llms, where the
# box's model service (zoomriya-model) finds them. For development and for a
# box set up by hand; Box Desktop offers the download itself (BD-17), with
# the same files (zoomriya-agent's model.go).
#
#   e2b (default): gemma-4-E2B-it-QAT-Q4_0.gguf, Google's QAT Q4_0 (about 3.3 GB)
#   e2b-backup:    gemma-4-E2B-it-Q4_K_M.gguf, lmstudio-community's (about 3.4 GB)
#
# each with mmproj-gemma-4-E2B-it-BF16.gguf (about 1 GB), which lets it look
# at pictures. Apache-2.0 (docs/licences.md). The QAT model's drafter comes
# with the OS (zoomriya-model). A file already there is kept.
#
# Usage: scripts/download-gemma.sh [e2b|e2b-backup]
set -eu

lmstudio=https://huggingface.co/lmstudio-community/gemma-4-E2B-it-GGUF/resolve/main
google=https://huggingface.co/google/gemma-4-E2B-it-qat-q4_0-gguf/resolve/main
case "${1:-e2b}" in
    e2b) files="gemma-4-E2B-it-QAT-Q4_0.gguf=$google/gemma-4-E2B_q4_0-it.gguf" ;;
    e2b-backup) files="gemma-4-E2B-it-Q4_K_M.gguf=$lmstudio/gemma-4-E2B-it-Q4_K_M.gguf" ;;
    *) echo "Unknown model '$1' (e2b or e2b-backup)" >&2; exit 1 ;;
esac
files="$files mmproj-gemma-4-E2B-it-BF16.gguf=$lmstudio/mmproj-gemma-4-E2B-it-BF16.gguf"
dir=/data/models/llms

sudo=""
if ! mkdir -p "$dir" 2>/dev/null || [ ! -w "$dir" ]; then
    sudo=sudo
    sudo mkdir -p "$dir"
fi

for pair in $files; do
    name=${pair%%=*}
    url=${pair#*=}
    if [ -s "$dir/$name" ]; then
        echo "already there: $dir/$name"
        continue
    fi
    echo "downloading $name"
    $sudo wget -q --show-progress -O "$dir/$name.part" "$url"
    $sudo mv "$dir/$name.part" "$dir/$name"
    $sudo chmod a+r "$dir/$name"
done
ls -lh "$dir"
