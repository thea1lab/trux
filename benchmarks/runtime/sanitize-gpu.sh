#!/usr/bin/env bash
# Run separately from host ASan. CUDA instrumentation needs a real device.
set -euo pipefail
cd "$(dirname "$0")/../.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

sanitizer=(compute-sanitizer --error-exitcode 1)
# Debian packages install the injection libraries outside the binary directory.
libs=/usr/lib/nvidia-cuda-toolkit/compute-sanitizer
if [[ $(command -v compute-sanitizer) == /usr/bin/compute-sanitizer && -f $libs/libsanitizer-collection.so ]]; then
    # The tool expects its helper executable beside the libraries.
    mkdir "$work/injection"
    ln -s "$libs"/*.so /usr/bin/TreeLauncherSubreaper "$work/injection/"
    sanitizer+=(--injection-path "$work/injection")
fi

for source in examples/gpu_*.tx; do
    name=$(basename "$source" .tx)
    ./bin/trux build -o "$work/$name" "$source"
    "${sanitizer[@]}" --tool memcheck --leak-check full "$work/$name"
    "${sanitizer[@]}" --tool initcheck "$work/$name"
    if [[ $name == gpu_tiled ]]; then
        "${sanitizer[@]}" --tool racecheck "$work/$name"
        "${sanitizer[@]}" --tool synccheck "$work/$name"
    fi
    echo "checked $source"
done
