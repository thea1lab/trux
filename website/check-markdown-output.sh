#!/usr/bin/env bash
# Checks the Markdown versions of the docs pages after a Hugo build:
#   1. no shortcode syntax ({{< or {{%) is left in any generated .md or
#      llms*.txt file (outside inline code), and
#   2. the guide and manuals exist, every docs page is indexed, and local
#      Markdown links point to files that exist in the build.
#
# Usage: website/check-markdown-output.sh [public-dir]   (default: website/public)
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
public="${1:-$root/public}"
base_url="https://thea1lab.github.io/trux/"
status=0

mapfile -t files < <(find "$public" -name '*.md' -o -name 'llms*.txt' | sort)
if [[ ${#files[@]} -eq 0 ]]; then
  echo "no Markdown output found in $public" >&2
  exit 1
fi

for f in "${files[@]}"; do
  # Drop inline code spans, where shortcode syntax is shown on purpose.
  if leftovers="$(sed -E 's/`[^`]*`//g' "$f" | grep -n -E '\{\{[<%]')"; then
    echo "unconverted shortcode syntax in ${f#"$public"/}:" >&2
    echo "$leftovers" >&2
    status=1
  fi
done

for required in llms.txt llms-full.txt docs/agents/index.md; do
  if [[ ! -s "$public/$required" ]]; then
    echo "missing or empty agent documentation: $required" >&2
    exit 1
  fi
done

for page in "${files[@]}"; do
  path="${page#"$public"/}"
  if [[ "$path" == docs/*index.md ]] && ! grep -Fq "]($base_url$path)" "$public/llms.txt"; then
    echo "missing from llms.txt: $path" >&2
    status=1
  fi
done

links=0
while read -r link; do
  url="${link#"]("}"
  url="${url%")"}"
  path="${url#"$base_url"}"
  path="${path%%#*}"
  if [[ "$path" == */ ]]; then path+="index.html"; fi
  links=$((links + 1))
  if [[ ! -f "$public/$path" ]]; then
    echo "agent documentation links to a missing file: $url" >&2
    status=1
  fi
done < <(grep -hoE "\]\(${base_url}[^)]+\)" "$public/llms.txt" "$public/llms-full.txt" | sort -u)

if [[ $status -eq 0 ]]; then
  echo "checked ${#files[@]} Markdown files and $links internal documentation links"
fi
exit $status
