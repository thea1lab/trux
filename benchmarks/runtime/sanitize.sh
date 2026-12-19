#!/usr/bin/env bash
# Linux: exercise the emitted C and runtime, including their arena lifetimes.
set -euo pipefail
cd "$(dirname "$0")/../.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
export ASAN_OPTIONS=detect_leaks=1:detect_stack_use_after_return=1:halt_on_error=1
export UBSAN_OPTIONS=halt_on_error=1:print_stacktrace=1
for source in examples/{arithmetic,collections,control_flow,jagged_lists,loops,range,nested_slices,mut_parameters,ownership_clone,return_paths,strings}.tx benchmarks/runtime/{map_churn,ownership,read_csv,loop_field,string_builder,mut_replace,nested_lifetimes}.tx; do
    name=$(basename "$source" .tx)
    ./bin/trux emit-c --out-dir "$work" "$source" >/dev/null
    "${CC:-cc}" -std=c11 -O1 -g -no-pie -fno-omit-frame-pointer -fsanitize=address,undefined \
        "$work/$name.c" -lm -o "$work/check"
    if [[ $name == read_csv ]]; then
        awk 'BEGIN {for (i=0;i<500000;i++) print "one,two,three,four"}' > "$work/data.csv"
        echo "$work/data.csv" | "$work/check"
    else
        "$work/check" > "$work/output"
        if [[ -f website/outputs/$name.txt ]]; then
            diff -u "website/outputs/$name.txt" "$work/output"
        fi
    fi
    echo "checked $source"
done
