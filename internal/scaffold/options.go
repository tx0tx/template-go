package scaffold

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Visibilities.
const (
	Public  Visibility = "public"
	Private Visibility = "private"
)

// Names of the template's own identity, which Apply replaces.
const (
	TemplateName   = "template-go"
	TemplateModule = "github.com/tx0tx/template-go"
	TemplatePrefix = "TEMPLATE_GO"
	defaultOwner   = "tx0tx"
)

// Errors returned for bad options.
var (
	ErrName       = errors.New("invalid name")
	ErrVisibility = errors.New("invalid visibility")
)

// Options describe the repository to create.
type Options struct {
	// Name is the repository and binary name: lower case letters, digits and hyphens.
	Name string
	// Module is the Go module path. Empty means github.com/tx0tx/<Name>.
	Module string
	// Visibility is Public or Private; empty means Public.
	Visibility Visibility
	// Fuzz installs the nightly fuzz workflow.
	Fuzz bool
	// Date is stamped on the "Where we are" section of tasks/todo.md, as
	// YYYY-MM-DD. Empty means today.
	Date string
}

func namePattern() *regexp.Regexp { return regexp.MustCompile(`^[a-z][a-z0-9-]*$`) }

// Normalize fills defaults and validates o.
func (o Options) Normalize() (Options, error) {
	if !namePattern().MatchString(o.Name) {
		return o, fmt.Errorf("%w %q: use lower-case letters, digits and hyphens, starting with a letter", ErrName, o.Name)
	}

	if o.Module == "" {
		o.Module = "github.com/" + defaultOwner + "/" + o.Name
	}

	if o.Date == "" {
		o.Date = time.Now().Format(time.DateOnly)
	}

	if o.Visibility == "" {
		o.Visibility = Public
	}

	if o.Visibility != Public && o.Visibility != Private {
		return o, fmt.Errorf("%w %q: want public or private", ErrVisibility, o.Visibility)
	}

	return o, nil
}

// Slug returns the owner/repo form of the module path, as GitHub URLs spell it.
func (o Options) Slug() string {
	return strings.TrimPrefix(o.Module, "github.com/")
}

// EnvPrefix returns Name in upper case with hyphens as underscores.
func (o Options) EnvPrefix() string {
	return strings.ToUpper(strings.ReplaceAll(o.Name, "-", "_"))
}
