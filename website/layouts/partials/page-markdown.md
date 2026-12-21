{{- /*
  The Markdown version of a docs page, used by the "markdown" output format
  (…/index.md), the copy button, and llms-full.txt.

  It starts from the page source and rewrites this site's shortcodes into plain
  Markdown, so agents get real code instead of shortcode calls. When you add a
  shortcode to the content, add a pattern for it here; the build fails if
  shortcode syntax is left in the output (see the check below).
*/ -}}
{{- $md := printf "> Proofs are mandatory. Some snippets omit contracts. Check [which programs build](/docs/design-notes/verification-status/). See [proof rules](/docs/guide/contracts/).\n\n%s" .RawContent -}}

{{- /* {{< include "path[:from:to]" "lang" >}}: the file's contents as fenced code. */ -}}
{{- range findRESubmatch `\{\{<\s*include\s+"([^"]+)"(?:\s+"([^"]+)")?\s*>\}\}` $md -}}
  {{- $spec := index . 1 -}}
  {{- $parts := split $spec ":" -}}
  {{- $path := index $parts 0 -}}
  {{- $asset := cond (hasPrefix $path "website/outputs/") (replace $path "website/outputs/" "outputs/" 1) $path -}}
  {{- $res := resources.Get $asset -}}
  {{- if not $res }}{{ errorf "page-markdown: include %q not found" $path }}{{ end -}}
  {{- $text := $res.Content -}}
  {{- if ge (len $parts) 3 -}}
    {{- $lines := split $text "\n" -}}
    {{- $from := sub (int (index $parts 1)) 1 -}}
    {{- $text = delimit (first (sub (int (index $parts 2)) $from) (after $from $lines)) "\n" -}}
  {{- end -}}
  {{- $lang := index . 2 | default "text" -}}
  {{- $md = replace $md (index . 0) (printf "```%s\n%s\n```" $lang (strings.TrimRight "\n" $text)) 1 -}}
{{- end -}}

{{- /* Diagram assets are published by the HTML shortcode. */ -}}
{{- $md = replaceRE `\{\{<\s*diagram\s+"([^"]+)"\s+"([^"]+)"\s*>\}\}` "![$2]($1)" $md -}}

{{- /* Alerts become plain paragraphs (their bold title line stays). */ -}}
{{- $md = replaceRE `\{\{%\s*alert[^%]*%\}\}` "" $md -}}
{{- $md = replaceRE `\{\{%\s*/alert\s*%\}\}` "" $md -}}
{{- /* Collapsible blocks and tabs become a bold label followed by their content. */ -}}
{{- $md = replaceRE `\{\{<\s*details\s+summary="([^"]*)"\s*>\}\}` "**$1**" $md -}}
{{- $md = replaceRE `\{\{<\s*/details\s*>\}\}` "" $md -}}
{{- $md = replaceRE `\{\{<\s*/?tabs[^>]*>\}\}` "" $md -}}
{{- $md = replaceRE `\{\{%\s*tab\s+tabName="([^"]*)"\s*%\}\}` "**$1**" $md -}}
{{- $md = replaceRE `\{\{%\s*/tab\s*%\}\}` "" $md -}}
{{- /* Escaped shortcode examples (written with the comment-style escape) show the shortcode literally. */ -}}
{{- $md = replaceRE `\{\{<\s*/\*\s*(.*?)\s*\*/\s*>\}\}` "{{< $1 >}}" $md -}}
{{- /* Explicit heading IDs ("## Title {#id}") are site markup, not content. */ -}}
{{- $md = replaceRE `(?m)^(#{1,6} .*?)\s*\{#[\w-]+\}[ \t]*$` "$1" $md -}}
{{- /* Route whole-page references to Markdown. Section anchors belong to the HTML pages. */ -}}
{{- $md = replaceRE `\]\((/docs/[^#)[:space:]]*/|/docs/)\)` "](${1}index.md)" $md -}}
{{- $md = replaceRE `\]\(/docs/` (printf "](%sdocs/" site.BaseURL) $md -}}
{{- $md = replaceRE `\n{3,}` "\n\n" $md | strings.TrimSpace -}}

{{- /* Inline repo paths become links to the latest main branch. Fenced code stays fenced, and a path that is already a link stays as written. */ -}}
{{- $fences := slice -}}
{{- $fencePat := printf "(?s)%s.*?%s" "```" "```" -}}
{{- range $i, $fence := findRE $fencePat $md 5000 -}}
  {{- $token := printf "TRUXFENCE%dTOKEN" $i -}}
  {{- $fences = $fences | append (dict "token" $token "text" $fence) -}}
  {{- $md = replace $md $fence $token 1 -}}
{{- end -}}
{{- $links := slice -}}
{{- range $i, $link := findRE `(?s)\[[^]]*\]\([^)]*\)` $md 5000 -}}
  {{- $token := printf "TRUXLINK%dTOKEN" $i -}}
  {{- $links = $links | append (dict "token" $token "text" $link) -}}
  {{- $md = replace $md $link $token 1 -}}
{{- end -}}
{{- $inlinePat := printf "`(%s)`" (partial "docs/repo-path-re.html" .) -}}
{{- range findRE $inlinePat $md 5000 -}}
  {{- $raw := replaceRE "^`|`$" "" . -}}
  {{- $url := partial "docs/repo-file-url.html" (dict "path" $raw "page" $) -}}
  {{- if $url -}}
    {{- $md = replace $md (printf "`%s`" $raw) (printf "[%s](%s)" $raw $url) -}}
  {{- end -}}
{{- end -}}
{{- range $links -}}
  {{- $md = replace $md .token .text 1 -}}
{{- end -}}
{{- range $fences -}}
  {{- $md = replace $md .token .text 1 -}}
{{- end -}}

{{- /* Fail the build on shortcode syntax that no pattern above handled. */ -}}
{{- $leftover := replaceRE "`[^`\n]*`" "" $md -}}
{{- with findRE `\{\{[<%]` $leftover 1 -}}
  {{- errorf "page-markdown: unconverted shortcode syntax in %s; add a pattern to layouts/partials/page-markdown.md" $.RelPermalink -}}
{{- end -}}

# {{ .Title }}
{{ with .Description }}
> {{ . }}
{{ end }}
Source: {{ .Permalink }}

{{ $md }}
