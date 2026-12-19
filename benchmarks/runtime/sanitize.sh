#!/usr/bin/env bash
# Linux: exercise the emitted C and runtime, including their arena lifetimes.
set -euo pipefail
cd "$(dirname "$0")/../.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
export ASAN_OPTIONS=detect_leaks=1:detect_stack_use_after_return=1:halt_on_error=1
export UBSAN_OPTIONS=halt_on_error=1:print_stacktrace=1
# All ownership workloads now run alongside the other verified examples.
sources=(
    examples/{hello,arithmetic,assertions,collections,control_flow,else_if,fibonacci,greet,jagged_lists,loops,range,return_paths,strings}.tx
    examples/projects/{scorebook,verified_scores,verified_loops,native_stats}/main.tx
    examples/{callbacks,methods,try,generic,primitives,matrix_multiply_2x2,nested_slices,mut_parameters,ownership_clone,performance_integer}.tx
    examples/modules/mut_parameters/main.tx
    benchmarks/runtime/{map_churn,loop_field,read_csv,string_builder,mut_replace,ownership,nested_lifetimes}.tx
)
for source in "${sources[@]}"; do
    name=$(basename "$source" .tx)
    ./bin/trux emit-c --out-dir "$work" "$source" >/dev/null
    "${CC:-cc}" -std=c11 -O1 -g -no-pie -fno-omit-frame-pointer -fsanitize=address,undefined \
        "$work/$name.c" -lm -o "$work/check"
    if [[ $name == read_csv ]]; then
        awk 'BEGIN {for (i=0;i<500000;i++) print "one,two,three,four"}' > "$work/data.csv"
        echo "$work/data.csv" | "$work/check"
    else
        "$work/check" > "$work/output"
        case "$source" in
            examples/projects/scorebook/main.tx) name=scorebook ;;
            examples/greet.tx) name=greeting ;;
            examples/modules/mut_parameters/main.tx) name=modules_mut_parameters ;;
        esac
        if [[ -f website/outputs/$name.txt ]]; then
            diff -u "website/outputs/$name.txt" "$work/output"
        fi
    fi
    echo "checked $source"
done

# Exercise the cross-package ABI, including a string returned by a sibling.
./bin/trux emit-c --separate --out-dir "$work" examples/projects/gradebook/main.tx >/dev/null
"${CC:-cc}" -std=c11 -O1 -g -no-pie -fno-omit-frame-pointer -fsanitize=address,undefined \
    "$work"/main_pkg_*.c -lm -o "$work/gradebook"
"$work/gradebook" > "$work/output"
printf 'pass\n' | diff -u - "$work/output"
echo "checked examples/projects/gradebook/main.tx (separate compilation)"
