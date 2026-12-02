package scaffold_test

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/tx0tx/template-go/internal/golden"
	"github.com/tx0tx/template-go/internal/scaffold"
)

const templateRoot = "../.."

var jobLine = regexp.MustCompile(`^ {2}[a-z][a-z0-9-]*:\s*$`)

// copyTemplate copies the files git tracks or would track (so ignored build
// output and tool caches stay out) into a temp directory.
func copyTemplate(t *testing.T) string {
	t.Helper()

	list := exec.CommandContext(t.Context(), "git", "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	list.Dir = templateRoot

	out, err := list.Output()
	if err != nil {
		t.Fatalf("git ls-files: %v", err)
	}

	dst := t.TempDir()

	for name := range strings.SplitSeq(strings.TrimRight(string(out), "\x00"), "\x00") {
		src := filepath.Join(templateRoot, name)

		info, statErr := os.Stat(src)
		if statErr != nil { // listed but deleted in the working tree
			continue
		}

		data, readErr := os.ReadFile(src) //nolint:gosec // walking the repository
		if readErr != nil {
			t.Fatalf("read %s: %v", src, readErr)
		}

		target := filepath.Join(dst, name)
		if mkErr := os.MkdirAll(filepath.Dir(target), 0o755); mkErr != nil { //nolint:gosec // temp tree
			t.Fatalf("mkdir: %v", mkErr)
		}

		if wErr := os.WriteFile(target, data, info.Mode().Perm()); wErr != nil { //nolint:gosec // temp tree
			t.Fatalf("write %s: %v", target, wErr)
		}
	}

	return dst
}

func tree(t *testing.T, root string) []byte {
	t.Helper()

	var files []string

	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}

		rel, _ := filepath.Rel(root, path) //nolint:errcheck // both paths are under root

		files = append(files, filepath.ToSlash(rel))

		return nil
	})
	if err != nil {
		t.Fatalf("walk: %v", err)
	}

	slices.Sort(files)

	return []byte(strings.Join(files, "\n") + "\n")
}

func read(t *testing.T, root, name string) []byte {
	t.Helper()

	data, err := os.ReadFile(filepath.Join(root, name)) //nolint:gosec // test paths
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}

	return data
}

func TestApplyGolden(t *testing.T) {
	t.Parallel()

	base := scaffold.Options{Name: "demo", Module: "github.com/tx0tx/demo", Date: "2026-01-02"}

	with := func(mutate func(*scaffold.Options)) scaffold.Options {
		opts := base
		mutate(&opts)

		return opts
	}

	tests := []struct {
		name string
		opts scaffold.Options
	}{
		{name: "go-public", opts: with(func(o *scaffold.Options) { o.Visibility = scaffold.Public })},
		{name: "go-private", opts: with(func(o *scaffold.Options) { o.Visibility = scaffold.Private })},
		{name: "go-public-fuzz", opts: with(func(o *scaffold.Options) { o.Visibility = scaffold.Public; o.Fuzz = true })},
		{name: "library-public", opts: with(func(o *scaffold.Options) { o.Visibility = scaffold.Public; o.Kind = scaffold.KindLibrary })},
		{name: "library-private", opts: with(func(o *scaffold.Options) { o.Visibility = scaffold.Private; o.Kind = scaffold.KindLibrary })},
		{name: "service-public", opts: with(func(o *scaffold.Options) { o.Visibility = scaffold.Public; o.Kind = scaffold.KindService })},
		{name: "service-private", opts: with(func(o *scaffold.Options) { o.Visibility = scaffold.Private; o.Kind = scaffold.KindService })},
		{name: "service-connect-public", opts: with(func(o *scaffold.Options) {
			o.Visibility, o.Kind, o.Connect = scaffold.Public, scaffold.KindService, true
		})},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			root := copyTemplate(t)
			if _, err := scaffold.Apply(root, &tt.opts); err != nil {
				t.Fatalf("Apply: %v", err)
			}

			golden.Assert(t, tt.name+"/tree.txt", tree(t, root))
			golden.Assert(t, tt.name+"/CODEOWNERS", read(t, root, ".github/CODEOWNERS"))
			golden.Assert(t, tt.name+"/todo.md", read(t, root, "tasks/todo.md"))
			golden.Assert(t, tt.name+"/ci-jobs.txt", ciJobs(read(t, root, ".github/workflows/ci.yml")))

			for _, leftover := range []string{"template-go", "TEMPLATE_GO", "template-only", "public-only"} {
				assertNoLeftover(t, root, leftover)
			}
		})
	}
}

func TestApplyRenamesTheEnvPrefix(t *testing.T) {
	t.Parallel()

	root := copyTemplate(t)
	opts := scaffold.Options{Name: "my-app", Module: "github.com/example/my-app", Visibility: scaffold.Public}

	if _, err := scaffold.Apply(root, &opts); err != nil {
		t.Fatalf("Apply: %v", err)
	}

	cfg := string(read(t, root, "internal/config/config.go"))
	if !strings.Contains(cfg, `AppName   = "my-app"`) || !strings.Contains(cfg, `EnvPrefix = "MY_APP"`) {
		t.Errorf("config.go was not renamed:\n%s", cfg)
	}

	if _, err := os.Stat(filepath.Join(root, "cmd", "my-app", "main.go")); err != nil {
		t.Errorf("cmd directory was not renamed: %v", err)
	}
}

func TestApplyRefusesAnInitializedTree(t *testing.T) {
	t.Parallel()

	root := copyTemplate(t)
	opts := scaffold.Options{Name: "demo", Visibility: scaffold.Public}

	if _, err := scaffold.Apply(root, &opts); err != nil {
		t.Fatalf("first Apply: %v", err)
	}

	if _, err := scaffold.Apply(root, &opts); err == nil {
		t.Error("second Apply succeeded")
	}
}

func TestOptions(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		in      scaffold.Options
		wantErr bool
	}{
		{name: "defaults", in: scaffold.Options{Name: "ok-1"}},
		{name: "upper case name", in: scaffold.Options{Name: "Bad"}, wantErr: true},
		{name: "leading digit", in: scaffold.Options{Name: "1bad"}, wantErr: true},
		{name: "empty", in: scaffold.Options{}, wantErr: true},
		{name: "bad visibility", in: scaffold.Options{Name: "ok", Visibility: "internal"}, wantErr: true},
		{name: "bad kind", in: scaffold.Options{Name: "ok", Kind: "worker"}, wantErr: true},
		{name: "connect needs a service", in: scaffold.Options{Name: "ok", Kind: scaffold.KindLibrary, Connect: true}, wantErr: true},
		{name: "connect on a service", in: scaffold.Options{Name: "ok", Kind: scaffold.KindService, Connect: true}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := tt.in

			err := got.Normalize()
			if (err != nil) != tt.wantErr {
				t.Fatalf("Normalize() error = %v, wantErr %v", err, tt.wantErr)
			}

			if err == nil && (got.Module != "github.com/tx0tx/"+tt.in.Name || got.Visibility != scaffold.Public || got.Kind == "") {
				t.Errorf("defaults not applied: %+v", got)
			}
		})
	}
}

// assertNoLeftover fails when any file under root still contains text.
func assertNoLeftover(t *testing.T, root, text string) {
	t.Helper()

	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}

		data, readErr := os.ReadFile(path) //nolint:gosec // walking a temp tree
		if readErr != nil {
			return fmt.Errorf("read %s: %w", path, readErr)
		}

		if strings.Contains(string(data), text) {
			t.Errorf("%s still contains %q", path, text)
		}

		return nil
	})
	if err != nil {
		t.Fatalf("walk: %v", err)
	}
}

// ciJobs summarizes a workflow as its job names and the ci-gate needs list,
// which is what changes with the generated variant; the rest is the template's.
func ciJobs(workflow []byte) []byte {
	var out []string

	for line := range strings.SplitSeq(string(workflow), "\n") {
		if jobLine.MatchString(line) || strings.HasPrefix(strings.TrimSpace(line), "needs: [") {
			out = append(out, line)
		}
	}

	return []byte(strings.Join(out, "\n") + "\n")
}

func TestApplyInTheWorkingDirectory(t *testing.T) {
	root := copyTemplate(t)
	t.Chdir(root)

	if _, err := scaffold.Apply(".", &scaffold.Options{Name: "here", Visibility: scaffold.Public}); err != nil {
		t.Fatalf("Apply(\".\"): %v", err)
	}

	if _, err := os.Stat("cmd/here/main.go"); err != nil {
		t.Errorf("not renamed: %v", err)
	}
}

func TestApplyRefusesAManifestEntryOutsideTheCheckout(t *testing.T) {
	t.Parallel()

	root := copyTemplate(t)
	manifest := filepath.Join(root, ".template-files")

	if err := os.WriteFile(manifest, []byte("../escape\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := scaffold.Apply(root, &scaffold.Options{Name: "x"}); err == nil {
		t.Error("Apply followed a path out of the checkout")
	}
}

func TestApplyReturnsThePostInitCommands(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		opts scaffold.Options
		want string
	}{
		{name: "cli", opts: scaffold.Options{Name: "x"}, want: "go mod tidy"},
		{name: "service", opts: scaffold.Options{Name: "x", Kind: scaffold.KindService}, want: "go mod tidy"},
		{
			name: "connect generates before tidying", opts: scaffold.Options{Name: "x", Kind: scaffold.KindService, Connect: true},
			want: "go get connectrpc.com/connect google.golang.org/protobuf; make generate; go mod tidy",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			post, err := scaffold.Apply(copyTemplate(t), &tt.opts)
			if err != nil {
				t.Fatal(err)
			}

			lines := make([]string, 0, len(post))
			for _, argv := range post {
				lines = append(lines, strings.Join(argv, " "))
			}

			if got := strings.Join(lines, "; "); got != tt.want {
				t.Errorf("post-init = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestKindsHaveTheirOwnFiles(t *testing.T) {
	t.Parallel()

	tests := []struct {
		kind    scaffold.Kind
		present []string
		absent  []string
	}{
		{kind: scaffold.KindCLI, present: []string{"cmd/demo/main.go", "internal/slug/slug.go"}, absent: []string{"Dockerfile", "pkg"}},
		{
			kind:    scaffold.KindService,
			present: []string{"Dockerfile", "internal/server/server.go", "internal/telemetry/telemetry.go"},
			absent:  []string{"internal/slug", "pkg"},
		},
		{
			kind:    scaffold.KindLibrary,
			present: []string{"pkg/demo/slug.go"},
			absent:  []string{"cmd", "internal", "Dockerfile"},
		},
	}

	for _, tt := range tests {
		t.Run(string(tt.kind), func(t *testing.T) {
			t.Parallel()

			root := copyTemplate(t)
			if _, err := scaffold.Apply(root, &scaffold.Options{Name: "demo", Kind: tt.kind}); err != nil {
				t.Fatal(err)
			}

			for _, name := range tt.present {
				if _, err := os.Stat(filepath.Join(root, name)); err != nil {
					t.Errorf("%s should exist: %v", name, err)
				}
			}

			for _, name := range tt.absent {
				if _, err := os.Stat(filepath.Join(root, name)); err == nil {
					t.Errorf("%s should not exist", name)
				}
			}
		})
	}
}

// releasePleaseJob returns the release-please job of a release workflow: from its
// key to the next job-level comment.
func releasePleaseJob(t *testing.T, workflow []byte) string {
	t.Helper()

	text := string(workflow)

	start := strings.Index(text, "  release-please:")
	end := strings.Index(text[start:], "\n  # ")

	if start < 0 || end < 0 {
		t.Fatalf("release-please job not found in:\n%s", text)
	}

	return text[start : start+end]
}

// Each kind ships its own release.yml, so the part they share must not drift.
func TestReleaseWorkflowsShareTheirReleasePleaseJob(t *testing.T) {
	t.Parallel()

	jobs := make([]string, 0, 3)

	for _, kind := range []scaffold.Kind{scaffold.KindCLI, scaffold.KindService, scaffold.KindLibrary} {
		root := copyTemplate(t)
		if _, err := scaffold.Apply(root, &scaffold.Options{Name: "demo", Kind: kind}); err != nil {
			t.Fatal(err)
		}

		jobs = append(jobs, releasePleaseJob(t, read(t, root, ".github/workflows/release.yml")))
	}

	if jobs[0] != jobs[1] || jobs[0] != jobs[2] {
		t.Errorf("the release-please job differs between kinds:\ncli:\n%s\nservice:\n%s\nlibrary:\n%s", jobs[0], jobs[1], jobs[2])
	}
}
