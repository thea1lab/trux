#!/usr/bin/env bash
# Keep going after failures so one missing proof cannot hide the next one.
set -eu
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
passed=0
failed=0
check() {
  local file=$1
  shift
  if bin/trux "$@" "$file" >"$tmp/log" 2>&1; then
    printf 'PASS %s\n' "$file"
    passed=$((passed+1))
  else
    printf 'FAIL %s\n' "$file"
    sed 's/^/  /' "$tmp/log"
    failed=$((failed+1))
  fi
}
find examples benchmarks -name '*.tx' ! -path '*/errors/*' -type f | LC_ALL=C sort >"$tmp/files"
while IFS= read -r file; do
  if grep -Eq '^[[:space:]]*func[[:space:]]+main[[:space:]]*\(' "$file"; then
    check "$file" build -o "$tmp/app"
  fi
done <"$tmp/files"
printf '%d builds passed, %d failed\n' "$passed" "$failed"
test "$passed" -gt 0 && test "$failed" -eq 0
