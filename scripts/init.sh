#!/usr/bin/env bash
# Turn this template into a new repository: rename the module, the cmd
# directory, the docs and the badges, drop everything that only the template
# needs, then delete this script. Run through `make init NAME=<repo>`.
set -euo pipefail

name="${1:-}"
module="${2:-}"
old_module="github.com/tx0tx/template-go"
old_name="template-go"

if [[ ! "$name" =~ ^[a-z][a-z0-9-]*$ ]]; then
	echo "usage: make init NAME=<repo> [MODULE=github.com/<owner>/<repo>]" >&2
	echo "NAME must be lower-case letters, digits and hyphens, starting with a letter." >&2
	exit 2
fi
module="${module:-github.com/tx0tx/$name}"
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

# The README's "Using this template" section is for the template itself.
strip_template_only README.md

# Rewrite names in every text file, longest spelling first. -I skips binaries.
files=$(grep -rIl --exclude-dir=.git --exclude-dir=bin --exclude-dir=.cover --exclude=init.sh -e "$old_name" . || true)
for f in $files; do
	sed -i.bak -e "s#$old_module#$module#g" -e "s#tx0tx/$old_name#$slug#g" -e "s#$old_name#$name#g" "$f" && rm "$f.bak"
done

git mv "cmd/$old_name" "cmd/$name" 2>/dev/null || mv "cmd/$old_name" "cmd/$name"

# doc.go's package name follows the repository name.
pkg="${name//-/}"
sed -i.bak "s/^package templatego\$/package $pkg/; s/Package templatego/Package $pkg/" doc.go && rm doc.go.bak

rm scripts/init.sh
rmdir scripts 2>/dev/null || true

echo "initialized $slug (module $module, binary $name)"
echo "next: review README.md, then run 'make ci'"
