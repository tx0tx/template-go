package newrepocli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/tx0tx/template-go/internal/ghrepo"
	"github.com/tx0tx/template-go/internal/scaffold"
)

// Errors returned by the commands.
var (
	ErrStack      = errors.New("unsupported stack")
	ErrVisibility = errors.New("choose exactly one of --public and --private")
	ErrIdentity   = errors.New("git has no author identity")
)

// Deps are the collaborators the commands need; tests replace them.
type Deps struct {
	Runner ghrepo.Runner
	Out    io.Writer
	Err    io.Writer
}

type newFlags struct {
	stack, kind, org, module, description, team, templateDir string
	public, private, fuzz, dryRun, connect                   bool
}

type initFlags struct {
	name, module, visibility, kind, dir string
	fuzz, noTidy, connect               bool
}

// stacks maps a --stack value to its template repository. node and proto are
// documented stubs: the generator knows the names, but no template exists yet.
func stacks() map[string]string {
	return map[string]string{"go": ghrepo.TemplateRepo(), "node": "", "proto": ""}
}

func printf(w io.Writer, format string, args ...any) {
	if _, err := fmt.Fprintf(w, format, args...); err != nil {
		return // progress output only; there is nothing useful to do when it fails
	}
}

// NewRootCmd builds the newrepo command tree.
func NewRootCmd(deps Deps) *cobra.Command {
	root := &cobra.Command{
		Use:           "newrepo",
		Short:         "Create tx0tx repositories from the current org standard",
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	root.SetOut(deps.Out)
	root.SetErr(deps.Err)
	root.AddCommand(newNewCmd(deps), newInitCmd(deps))

	return root
}

func newNewCmd(deps Deps) *cobra.Command {
	var flags newFlags

	cmd := &cobra.Command{
		Use:   "new <name>",
		Short: "Scaffold a repository from the template's latest main and create it on GitHub",
		Long: `Fetch the template at its latest main, turn it into <name> (the same code
as "make init"), then create the repository, push the scaffold and apply the
org standard.

Public repositories get an Apache-2.0 LICENSE and NOTICE, the Scorecard
workflow, the branch ruleset copied from tx0tx/retry, private vulnerability
reporting and alerts. Private repositories get none of those and a note that
rulesets need GitHub Team. Both get the team grant that makes CODEOWNERS work.

Stacks: go is available. node and proto are placeholders for templates that do
not exist yet.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runNew(cmd.Context(), deps, args[0], &flags)
		},
	}

	set := cmd.Flags()
	set.StringVar(&flags.stack, "stack", "go", "template stack: go (node and proto are not available yet)")
	set.StringVar(&flags.kind, "kind", "cli", "what the repository is: cli, service or library")
	set.BoolVar(&flags.connect, "connect", false, "add ConnectRPC with buf to a service")
	set.BoolVar(&flags.public, "public", false, "create a public repository")
	set.BoolVar(&flags.private, "private", false, "create a private repository")
	set.StringVar(&flags.org, "org", ghrepo.DefaultOrg, "GitHub organization that owns the repository")
	set.StringVar(&flags.module, "module", "", "Go module path (default github.com/<org>/<name>)")
	set.StringVar(&flags.description, "description", "", "repository description")
	set.StringVar(&flags.team, "team", ghrepo.DefaultTeam, "team granted write access, so CODEOWNERS applies (empty skips it)")
	set.BoolVar(&flags.fuzz, "fuzz", false, "add the nightly fuzz workflow (off by default)")
	set.BoolVar(&flags.dryRun, "dry-run", false, "print the file tree and every command; create nothing")
	set.StringVar(&flags.templateDir, "template-dir", "", "use this local checkout of the template instead of fetching it")

	return cmd
}

// options validates the flags and returns the scaffold options.
func (f *newFlags) options(name string) (*scaffold.Options, error) {
	if f.public == f.private {
		return nil, ErrVisibility
	}

	if repo, known := stacks()[f.stack]; !known || repo == "" {
		return nil, fmt.Errorf("%w %q: available: go (node and proto are planned)", ErrStack, f.stack)
	}

	vis := scaffold.Public
	if f.private {
		vis = scaffold.Private
	}

	module := f.module
	if module == "" {
		module = "github.com/" + f.org + "/" + name
	}

	opts := &scaffold.Options{
		Name:       name,
		Module:     module,
		Visibility: vis,
		Kind:       scaffold.Kind(f.kind),
		Connect:    f.connect,
		Fuzz:       f.fuzz,
		Date:       "",
	}
	if err := opts.Normalize(); err != nil {
		return nil, fmt.Errorf("options: %w", err)
	}

	return opts, nil
}

func runNew(ctx context.Context, deps Deps, name string, flags *newFlags) error {
	opts, err := flags.options(name)
	if err != nil {
		return err
	}

	work, err := os.MkdirTemp("", "newrepo-"+name+"-")
	if err != nil {
		return fmt.Errorf("temp dir: %w", err)
	}

	defer os.RemoveAll(work) //nolint:errcheck // best-effort cleanup of a temp dir

	dir := filepath.Join(work, name)
	if err := prepare(ctx, deps, flags, opts, dir); err != nil {
		return err
	}

	if flags.dryRun {
		printf(deps.Out, "dry run: %s/%s (%s %s)\n\nfiles:\n", flags.org, name, opts.Visibility, flags.stack)

		if err := printTree(deps.Out, dir); err != nil {
			return err
		}

		printf(deps.Out, "\nGitHub commands:\n")
	}

	spec := &ghrepo.Spec{
		Owner: flags.org, Name: name, Description: flags.description,
		Public: opts.Visibility == scaffold.Public, Dir: dir, Team: flags.team,
	}
	if err := ghrepo.Create(ctx, deps.Runner, spec, flags.dryRun, deps.Out); err != nil {
		return fmt.Errorf("create repository: %w", err)
	}

	if !flags.dryRun {
		printf(deps.Out, "\ncreated https://github.com/%s/%s\n%s", flags.org, name, nextSteps(opts.Visibility))
	}

	return nil
}

// prepare builds the scaffolded, committed repository in dir.
func prepare(ctx context.Context, deps Deps, flags *newFlags, opts *scaffold.Options, dir string) error {
	if !flags.dryRun {
		if err := requireIdentity(ctx, deps, filepath.Dir(dir)); err != nil {
			return err
		}
	}

	if err := fetch(ctx, deps, stacks()[flags.stack], flags.templateDir, dir); err != nil {
		return err
	}

	post, err := scaffold.Apply(dir, opts)
	if err != nil {
		return fmt.Errorf("scaffold: %w", err)
	}

	if flags.dryRun {
		return nil // prints the tree and the commands; commits, tidies and creates nothing
	}

	if err := runPostInit(ctx, deps, dir, post); err != nil {
		return err
	}

	return commit(ctx, deps, dir)
}

// runPostInit runs the commands scaffolding asked for, in dir.
func runPostInit(ctx context.Context, deps Deps, dir string, cmds [][]string) error {
	for _, argv := range cmds {
		if _, err := deps.Runner.Run(ctx, dir, nil, argv[0], argv[1:]...); err != nil {
			return fmt.Errorf("%s: %w", strings.Join(argv, " "), err)
		}
	}

	return nil
}

// fetch puts a checkout of the template in dir: a copy of local, or a shallow
// clone of repo's default branch.
func fetch(ctx context.Context, deps Deps, repo, local, dir string) error {
	if local != "" {
		if err := os.CopyFS(dir, os.DirFS(local)); err != nil {
			return fmt.Errorf("copy template %s: %w", local, err)
		}

		return dropNonSource(dir)
	}

	if _, err := deps.Runner.Run(
		ctx,
		"",
		nil,
		"git",
		"clone",
		"--quiet",
		"--depth",
		"1",
		"https://github.com/"+repo+".git",
		dir,
	); err != nil {
		return fmt.Errorf("fetch template %s: %w", repo, err)
	}

	return dropNonSource(dir)
}

// dropNonSource removes version control, build output and CI leftovers from a fresh copy.
func dropNonSource(dir string) error {
	for _, name := range scaffold.SkipPaths() {
		if err := os.RemoveAll(filepath.Join(dir, name)); err != nil {
			return fmt.Errorf("drop %s: %w", name, err)
		}
	}

	return nil
}

// requireIdentity fails with instructions when git cannot name an author and
// committer, from the environment or from git config. It never falls back to
// another identity: the commit is the user's.
func requireIdentity(ctx context.Context, deps Deps, dir string) error {
	for _, role := range []string{"GIT_AUTHOR_IDENT", "GIT_COMMITTER_IDENT"} {
		if _, err := deps.Runner.Run(ctx, dir, nil, "git", "var", role); err != nil {
			return fmt.Errorf("%w: run git config --global user.name \"Your Name\" and "+
				"git config --global user.email you@example.com (or set GIT_AUTHOR_NAME, GIT_AUTHOR_EMAIL, "+
				"GIT_COMMITTER_NAME and GIT_COMMITTER_EMAIL): %w", ErrIdentity, err)
		}
	}

	return nil
}

// commit turns dir into a git repository on main with one commit.
func commit(ctx context.Context, deps Deps, dir string) error {
	steps := [][]string{
		{"init", "--quiet", "-b", "main"},
		{"add", "--all"},
		{"commit", "--quiet", "-m", "chore: initial scaffold"},
	}

	for _, args := range steps {
		if _, err := deps.Runner.Run(ctx, dir, nil, "git", args...); err != nil {
			return fmt.Errorf("git %s: %w", args[0], err)
		}
	}

	return nil
}

func nextSteps(vis scaffold.Visibility) string {
	steps := []string{
		"Still to do by hand:",
		"  - set the APP_CLIENT_ID variable and APP_PRIVATE_KEY secret for release-please",
		"  - add the repository to the Renovate app installation",
	}
	if vis == scaffold.Private {
		steps = append(steps, "  - add the main ruleset (needs GitHub Team): pull request required, ci-gate the only required check")
	}

	return strings.Join(steps, "\n") + "\n"
}

func newInitCmd(deps Deps) *cobra.Command {
	var flags initFlags

	cmd := &cobra.Command{
		Use:   "init",
		Short: "Turn this template checkout into a new repository, in place",
		Long: "Rename the module, binary, docs and workflows, drop everything only the template needs, and run go mod tidy.\n" +
			"`make init` runs this.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runInit(cmd.Context(), deps, &flags)
		},
	}

	set := cmd.Flags()
	set.StringVar(&flags.name, "name", "", "repository and binary name (required)")
	set.StringVar(&flags.module, "module", "", "Go module path (default github.com/tx0tx/<name>)")
	set.StringVar(&flags.visibility, "visibility", "public", "public or private")
	set.StringVar(&flags.kind, "kind", "cli", "what the repository is: cli, service or library")
	set.BoolVar(&flags.connect, "connect", false, "add ConnectRPC with buf to a service")
	set.StringVar(&flags.dir, "dir", ".", "template checkout to initialize")
	set.BoolVar(&flags.fuzz, "fuzz", false, "add the nightly fuzz workflow")
	set.BoolVar(&flags.noTidy, "no-tidy", false, "skip go mod tidy")

	return cmd
}

func runInit(ctx context.Context, deps Deps, flags *initFlags) error {
	opts := &scaffold.Options{
		Name: flags.name, Module: flags.module, Visibility: scaffold.Visibility(flags.visibility), Kind: scaffold.Kind(flags.kind),
		Connect: flags.connect, Fuzz: flags.fuzz, Date: "",
	}
	if err := opts.Normalize(); err != nil {
		return fmt.Errorf("options: %w", err)
	}

	post, err := scaffold.Apply(flags.dir, opts)
	if err != nil {
		return fmt.Errorf("scaffold: %w", err)
	}

	if !flags.noTidy {
		if err := runPostInit(ctx, deps, flags.dir, post); err != nil {
			return err
		}
	}

	printf(
		deps.Out,
		"initialized %s (module %s, binary %s)\nnext: review README.md, then run 'make ci'\n",
		opts.Slug(),
		opts.Module,
		opts.Name,
	)

	return nil
}

// printTree lists the files under dir, one per line, sorted.
func printTree(out io.Writer, dir string) error {
	var files []string

	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if entry.IsDir() {
			if entry.Name() == ".git" {
				return filepath.SkipDir
			}

			return nil
		}

		rel, relErr := filepath.Rel(dir, path)
		if relErr != nil {
			return fmt.Errorf("relative path: %w", relErr)
		}

		files = append(files, filepath.ToSlash(rel))

		return nil
	})
	if err != nil {
		return fmt.Errorf("list files: %w", err)
	}

	slices.Sort(files)

	for _, f := range files {
		printf(out, "  %s\n", f)
	}

	return nil
}
