#!/usr/bin/env bash
# Turn this template into a new repository: rename the module, the cmd
# directory, the docs and the badges, drop everything that only the template
# needs, then delete this script. Run through `make init NAME=<repo>`.
set -euo pipefail

name="${1:-}"
module="${2:-}"
fuzz="${3:-}" # 1 adds the nightly fuzz workflow
old_module="github.com/tx0tx/template-go"
old_name="template-go"
old_prefix="TEMPLATE_GO" # environment variable prefix

if [[ ! "$name" =~ ^[a-z][a-z0-9-]*$ ]]; then
	echo "usage: make init NAME=<repo> [MODULE=github.com/<owner>/<repo>] [FUZZ=1]" >&2
	echo "NAME must be lower-case letters, digits and hyphens, starting with a letter." >&2
	exit 2
fi
module="${module:-github.com/tx0tx/$name}"
prefix=$(tr 'a-z-' 'A-Z_' <<<"$name") # NAME with hyphens as underscores, upper case
slug="${module#github.com/}" # owner/repo, as GitHub URLs and badges spell it

cd "$(dirname "$0")/.."
[[ -f scripts/init.sh && -d "cmd/$old_name" ]] || { echo "init: already run, or not a template checkout" >&2; exit 1; }

# Delete the template-only parts of a file: the lines from a
# "template-only:begin" marker to its "template-only:end" marker.
strip_template_only() {
	sed -i.bak '/template-only:begin/,/template-only:end/d' "$1" && rm "$1.bak"
}

strip_template_only Makefile
strip_template_only .github/workflows/ci.yml
sed -i.bak 's/, template\]/]/' .github/workflows/ci.yml && rm .github/workflows/ci.yml.bak
rm .github/workflows/template.yml

# The nightly fuzz workflow is opt-in: FUZZ=1 installs it, otherwise it is dropped.
if [[ "$fuzz" == "1" ]]; then
	cp optional/fuzz.yml .github/workflows/fuzz.yml
fi
rm -r optional

# The README's "Using this template" section is for the template itself.
strip_template_only README.md

# Rewrite names in every text file, longest spelling first. -I skips binaries.
files=$(grep -rIl --exclude-dir=.git --exclude-dir=bin --exclude-dir=.cover --exclude=init.sh -e "$old_name" -e "$old_prefix" . || true)
for f in $files; do
	sed -i.bak -e "s#$old_module#$module#g" -e "s#tx0tx/$old_name#$slug#g" -e "s#$old_name#$name#g" -e "s#$old_prefix#$prefix#g" "$f" && rm "$f.bak"
done

git mv "cmd/$old_name" "cmd/$name" 2>/dev/null || mv "cmd/$old_name" "cmd/$name"

rm scripts/init.sh
rmdir scripts 2>/dev/null || true

echo "initialized $slug (module $module, binary $name)"
echo "next: review README.md, then run 'make ci'"
