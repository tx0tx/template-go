package newrepocli_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tx0tx/template-go/internal/ghrepo"
	"github.com/tx0tx/template-go/internal/golden"
	"github.com/tx0tx/template-go/internal/newrepocli"
)

var _ ghrepo.Runner = (*recorder)(nil)

type recorder struct {
	calls []string
	// failOn makes any command starting with it fail.
	failOn string
}

func (r *recorder) Run(_ context.Context, _ string, _ []byte, name string, args ...string) ([]byte, error) {
	line := name + " " + strings.Join(args, " ")
	r.calls = append(r.calls, line)

	if r.failOn != "" && strings.HasPrefix(line, r.failOn) {
		return nil, errors.New("exit status 128")
	}

	switch line {
	case "gh api repos/tx0tx/retry/rulesets":
		return []byte(`[{"id":7,"name":"main"}]`), nil
	case "gh api repos/tx0tx/retry/rulesets/7":
		return []byte(`{"id":7,"name":"main","target":"branch","enforcement":"active","conditions":{},"rules":[]}`), nil
	}

	return nil, nil
}

func run(t *testing.T, args ...string) (string, *recorder, error) {
	t.Helper()

	return runWith(t, &recorder{}, args...)
}

func runWith(t *testing.T, rec *recorder, args ...string) (string, *recorder, error) {
	t.Helper()

	var out, errOut bytes.Buffer

	cmd := newrepocli.NewRootCmd(newrepocli.Deps{Runner: rec, Out: &out, Err: &errOut})
	cmd.SetArgs(args)

	err := cmd.ExecuteContext(t.Context())

	return out.String(), rec, err
}

func TestNewDryRun(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
	}{
		{name: "public", args: []string{"--public"}},
		{name: "private", args: []string{"--private"}},
		{name: "public-fuzz", args: []string{"--public", "--fuzz"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			args := append([]string{"new", "demo", "--stack", "go", "--dry-run", "--template-dir", "../.."}, tt.args...)

			out, rec, err := run(t, args...)
			if err != nil {
				t.Fatalf("new --dry-run: %v", err)
			}

			// The file tree changes with every template change and is golden-tested in
			// internal/scaffold; here the tree only has to be printed, and the commands are exact.
			tree, commands, found := strings.Cut(out, "\nGitHub commands:\n")
			if !found || !strings.Contains(tree, "  .github/CODEOWNERS\n") || !strings.Contains(tree, "  cmd/demo/main.go\n") {
				t.Fatalf("dry run did not print the tree and the commands:\n%s", out)
			}

			golden.Assert(t, "new-dry-run-"+tt.name+".txt", []byte(commands))

			for _, call := range rec.calls {
				if strings.HasPrefix(call, "gh ") {
					t.Errorf("dry run reached GitHub: %s", call)
				}

				if strings.HasPrefix(call, "git ") || strings.HasPrefix(call, "go ") {
					t.Errorf("dry run ran a mutating command: %s", call)
				}
			}
		})
	}
}

func TestNewRealRunOrder(t *testing.T) {
	t.Parallel()

	_, rec, err := run(t, "new", "demo", "--public", "--template-dir", "../..")
	if err != nil {
		t.Fatalf("new: %v", err)
	}

	order := []string{
		"go mod tidy",
		"git init",
		"git add",
		"git commit",
		"gh api repos/tx0tx/demo/commits",
		"gh repo create tx0tx/demo --public",
	}
	last := -1

	for _, want := range order {
		found := -1

		for i, call := range rec.calls {
			if strings.HasPrefix(call, want) {
				found = i

				break
			}
		}

		if found <= last {
			t.Errorf("%q is missing or out of order in %v", want, rec.calls)
		}

		last = found
	}
}

func TestNewRealRunNeedsAGitIdentity(t *testing.T) {
	t.Parallel()

	rec := &recorder{failOn: "git var GIT_AUTHOR_IDENT"}

	_, rec, err := runWith(t, rec, "new", "demo", "--public", "--template-dir", "../..")
	if !errors.Is(err, newrepocli.ErrIdentity) {
		t.Fatalf("err = %v, want ErrIdentity", err)
	}

	if !strings.Contains(err.Error(), "git config --global user.email") {
		t.Errorf("err = %v, want it to say how to set an identity", err)
	}

	for _, call := range rec.calls {
		if !strings.HasPrefix(call, "git var ") {
			t.Errorf("ran %q after the identity check failed", call)
		}
	}
}

func TestNewRejectsBadInput(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
		want error
	}{
		{name: "no visibility", args: []string{"new", "demo"}, want: newrepocli.ErrVisibility},
		{name: "both visibilities", args: []string{"new", "demo", "--public", "--private"}, want: newrepocli.ErrVisibility},
		{name: "node stack is a stub", args: []string{"new", "demo", "--public", "--stack", "node"}, want: newrepocli.ErrStack},
		{name: "unknown stack", args: []string{"new", "demo", "--public", "--stack", "cobol"}, want: newrepocli.ErrStack},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if _, rec, err := run(t, tt.args...); !errors.Is(err, tt.want) || len(rec.calls) != 0 {
				t.Errorf("err = %v, calls = %v, want %v and no calls", err, rec.calls, tt.want)
			}
		})
	}
}

func TestNewRejectsABadName(t *testing.T) {
	t.Parallel()

	if _, _, err := run(t, "new", "Bad_Name", "--public", "--template-dir", "../.."); err == nil {
		t.Error("accepted an invalid name")
	}
}

func TestNewFetchesTheTemplateWhenNoLocalCopyIsGiven(t *testing.T) {
	t.Parallel()

	// The recorder's clone creates nothing, so scaffolding then fails; what
	// matters is that the clone of the template's main was the first command.
	_, rec, err := run(t, "new", "demo", "--public")
	if err == nil {
		t.Fatal("expected the empty clone to fail scaffolding")
	}

	clone := "git clone --quiet --depth 1 https://github.com/tx0tx/template-go.git"
	cloned := slices.ContainsFunc(rec.calls, func(call string) bool { return strings.HasPrefix(call, clone) })

	if !cloned {
		t.Errorf("calls = %v, want a shallow clone of template-go", rec.calls)
	}
}

func TestInit(t *testing.T) {
	t.Parallel()

	t.Run("fails outside a template checkout", func(t *testing.T) {
		t.Parallel()

		if _, _, err := run(t, "init", "--name", "demo", "--dir", t.TempDir(), "--no-tidy"); err == nil {
			t.Error("init succeeded in an empty directory")
		}
	})

	t.Run("rejects a bad name before touching anything", func(t *testing.T) {
		t.Parallel()

		if _, rec, err := run(t, "init", "--name", "Bad"); err == nil || len(rec.calls) != 0 {
			t.Errorf("err = %v, calls = %v", err, rec.calls)
		}
	})

	t.Run("rejects a bad visibility", func(t *testing.T) {
		t.Parallel()

		if _, _, err := run(t, "init", "--name", "demo", "--visibility", "internal"); err == nil {
			t.Error("accepted visibility internal")
		}
	})
}

func TestInitRewritesACopyOfTheTemplate(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "copy")
	if err := os.CopyFS(dir, os.DirFS("../..")); err != nil {
		t.Fatalf("copy template: %v", err)
	}

	out, _, err := run(t, "init", "--name", "demo-app", "--dir", dir, "--visibility", "private", "--fuzz", "--no-tidy")
	if err != nil {
		t.Fatalf("init: %v", err)
	}

	if !strings.Contains(out, "initialized tx0tx/demo-app") {
		t.Errorf("output = %q", out)
	}

	for _, want := range []string{"cmd/demo-app/main.go", ".github/workflows/fuzz.yml", ".github/CODEOWNERS"} {
		if _, err := os.Stat(filepath.Join(dir, want)); err != nil {
			t.Errorf("missing %s: %v", want, err)
		}
	}

	for _, gone := range []string{"LICENSE", ".template-files", "cmd/newrepo", ".github/workflows/scorecard.yml"} {
		if _, err := os.Stat(filepath.Join(dir, gone)); err == nil {
			t.Errorf("%s should have been removed", gone)
		}
	}
}

func TestNewPrivateRealRunPrintsTheManualSteps(t *testing.T) {
	t.Parallel()

	out, _, err := run(t, "new", "demo", "--private", "--template-dir", "../..")
	if err != nil {
		t.Fatalf("new: %v", err)
	}

	for _, want := range []string{"created https://github.com/tx0tx/demo", "APP_PRIVATE_KEY", "needs GitHub Team"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestNewServiceWithConnectDryRuns(t *testing.T) {
	t.Parallel()

	out, rec, err := run(t, "new", "demo", "--public", "--kind", "service", "--connect", "--dry-run", "--template-dir", "../..")
	if err != nil {
		t.Fatalf("new: %v", err)
	}

	for _, want := range []string{"  Dockerfile\n", "  proto/example/v1/example.proto\n", "  buf.yaml\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("tree lacks %q", want)
		}
	}

	for _, call := range rec.calls {
		if strings.HasPrefix(call, "gh ") || strings.HasPrefix(call, "make generate") {
			t.Errorf("a dry run ran %q", call)
		}
	}
}

func TestNewGeneratesBeforeItTidies(t *testing.T) {
	t.Parallel()

	_, rec, err := run(t, "new", "demo", "--private", "--kind", "service", "--connect", "--template-dir", "../..")
	if err != nil {
		t.Fatalf("new: %v", err)
	}

	index := func(prefix string) int {
		for i, call := range rec.calls {
			if strings.HasPrefix(call, prefix) {
				return i
			}
		}

		return -1
	}

	get, gen, tidy := index("go get connectrpc.com/connect"), index("make generate"), index("go mod tidy")
	if get < 0 || gen <= get || tidy <= gen {
		t.Errorf("want go get, make generate, go mod tidy in order, got %v", rec.calls)
	}
}

func TestNewRejectsABadKind(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
	}{
		{name: "connect needs the service kind", args: []string{"--kind", "library", "--connect"}},
		{name: "an unknown kind", args: []string{"--kind", "worker"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			args := append([]string{"new", "demo", "--public", "--template-dir", "../.."}, tt.args...)
			if _, _, err := run(t, args...); err == nil {
				t.Errorf("accepted %v", tt.args)
			}
		})
	}
}
