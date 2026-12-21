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
    examples/modules/{basic,mut_parameters,private_names,same_package_math,transitive}/main.tx
    examples/greeting/main.tx
    examples/projects/{io_basics,interactive_counter,file_notes,csv_roster,csv_quoting}/main.tx
    examples/{json_parsing,sqlite_database}.tx
    benchmarks/runtime/{map_churn,loop_field,read_csv,string_builder,mut_replace,ownership,nested_lifetimes}.tx
)
# Run programs with file effects in an isolated fixture tree.
mkdir -p "$work/examples/projects"
cp --parents examples/projects/{io_basics/input.{txt,csv},file_notes/seed.txt,csv_roster/roster.csv,csv_quoting/items.csv} "$work/"
for source in "${sources[@]}"; do
    name=$(basename "$source" .tx)
    ./bin/trux emit-c --out-dir "$work" "$source" >/dev/null
    extra=()
    case "$name" in
        json_parsing) extra=(internal/runtime/c/yyjson/yyjson.c) ;;
        sqlite_database) extra=(internal/runtime/c/sqlite/sqlite3.c -DSQLITE_THREADSAFE=0 -DSQLITE_OMIT_LOAD_EXTENSION) ;;
    esac
    flags=(-std=c11 -O1 -g -no-pie -fno-omit-frame-pointer -fsanitize=address,undefined)
    if (( ${#extra[@]} )); then
        object="$work/$(basename "${extra[0]}" .c).o"
        "${CC:-cc}" "${flags[@]}" -c "${extra[@]}" -o "$object"
        extra=("$object")
    fi
    "${CC:-cc}" "${flags[@]}" \
        "$work/$name.c" "${extra[@]}" -lm -o "$work/check"
    if [[ $name == read_csv ]]; then
        awk 'BEGIN {for (i=0;i<500000;i++) print "one,two,three,four"}' > "$work/data.csv"
        echo "$work/data.csv" | "$work/check"
    else
        case "$source" in
            examples/projects/verified_*/main.tx) name=main ;;
            examples/projects/*/main.tx) name=$(basename "$(dirname "$source")") ;;
            examples/greet.tx|examples/greeting/main.tx) name=greeting ;;
            examples/modules/*/main.tx) name=modules_$(basename "$(dirname "$source")") ;;
        esac
        case "$name" in
            io_basics) printf 'Ada\n41\n' ;;
            interactive_counter) printf 'Ada\n7\n' ;;
            file_notes) printf 'review IO examples\n' ;;
            csv_roster) printf 'Cara\nops\n' ;;
        esac > "$work/input"
        (cd "$work" && ./check <input >output)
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

# Long-running servers are terminated after the responses are checked.
python3 benchmarks/runtime/sanitize_http.py "$work"
