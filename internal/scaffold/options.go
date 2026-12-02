package scaffold

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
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
	// TemplatePackage is the package name the template's library kind uses.
	TemplatePackage = "templatego"
	defaultOwner    = "tx0tx"
)

// Errors returned for bad options.
var (
	ErrName       = errors.New("invalid name")
	ErrVisibility = errors.New("invalid visibility")
	ErrKind       = errors.New("invalid kind")
)

// Options describe the repository to create.
type Options struct {
	// Name is the repository and binary name: lower case letters, digits and hyphens.
	Name string
	// Module is the Go module path. Empty means github.com/tx0tx/<Name>.
	Module string
	// Visibility is Public or Private; empty means Public.
	Visibility Visibility
	// Kind is KindCLI, KindService or KindLibrary; empty means KindCLI.
	Kind Kind
	// Connect adds ConnectRPC with buf to a service.
	Connect bool
	// Fuzz installs the nightly fuzz workflow.
	Fuzz bool
	// Date is stamped on the "Where we are" section of tasks/todo.md, as
	// YYYY-MM-DD. Empty means today.
	Date string
}

func namePattern() *regexp.Regexp { return regexp.MustCompile(`^[a-z][a-z0-9-]*$`) }

// Normalize fills defaults and validates o.
func (o *Options) Normalize() error {
	if !namePattern().MatchString(o.Name) {
		return fmt.Errorf("%w %q: use lower-case letters, digits and hyphens, starting with a letter", ErrName, o.Name)
	}

	if o.Module == "" {
		o.Module = "github.com/" + defaultOwner + "/" + o.Name
	}

	if o.Date == "" {
		o.Date = time.Now().Format(time.DateOnly)
	}

	if o.Kind == "" {
		o.Kind = KindCLI
	}

	if !slices.Contains([]Kind{KindCLI, KindService, KindLibrary}, o.Kind) {
		return fmt.Errorf("%w %q: want cli, service or library", ErrKind, o.Kind)
	}

	if o.Connect && o.Kind != KindService {
		return fmt.Errorf("%w: connect needs the service kind, not %q", ErrKind, o.Kind)
	}

	if o.Visibility == "" {
		o.Visibility = Public
	}

	if o.Visibility != Public && o.Visibility != Private {
		return fmt.Errorf("%w %q: want public or private", ErrVisibility, o.Visibility)
	}

	return nil
}

// Slug returns the owner/repo form of the module path, as GitHub URLs spell it.
func (o *Options) Slug() string {
	return strings.TrimPrefix(o.Module, "github.com/")
}

// EnvPrefix returns Name in upper case with hyphens as underscores.
func (o *Options) EnvPrefix() string {
	return strings.ToUpper(strings.ReplaceAll(o.Name, "-", "_"))
}
