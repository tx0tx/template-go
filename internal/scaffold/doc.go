// Package scaffold turns a checkout of tx0tx/template-go into a new
// repository: it deletes what only the template needs, applies the chosen
// visibility, kind and options, and renames everything to the new name. It is
// the single implementation behind both `make init` and `newrepo new`.
//
// The template is the source of truth. This package holds no copy of any
// template file; the markers and manifests it reads live in the template tree.
package scaffold
