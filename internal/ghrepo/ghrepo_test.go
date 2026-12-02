package ghrepo_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/tx0tx/template-go/internal/ghrepo"
	"github.com/tx0tx/template-go/internal/golden"
)

var errNotFound = errors.New("HTTP 404")

// fakeRunner records every command and answers the few gh reads Create makes.
type fakeRunner struct {
	mu          sync.Mutex
	calls       []string
	hasCommits  bool
	noRuleset   bool
	postedBody  string
	failCreates bool
}

func (f *fakeRunner) Run(_ context.Context, _ string, stdin []byte, name string, args ...string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	line := name + " " + strings.Join(args, " ")
	f.calls = append(f.calls, line)

	switch {
	case strings.Contains(line, "/commits?per_page=1"):
		if f.hasCommits {
			return []byte(`[{"sha":"abc"}]`), nil
		}

		return nil, errNotFound
	case line == "gh api repos/tx0tx/retry/rulesets":
		if f.noRuleset {
			return []byte(`[{"id":1,"name":"other"}]`), nil
		}

		return []byte(`[{"id":7,"name":"main"}]`), nil
	case line == "gh api repos/tx0tx/retry/rulesets/7":
		return []byte(`{"id":7,"node_id":"x","name":"main","target":"branch","enforcement":"active","source":"tx0tx/retry",` +
			`"conditions":{"ref_name":{"include":["~DEFAULT_BRANCH"],"exclude":[]}},"rules":[{"type":"deletion"}],"bypass_actors":[]}`), nil
	case strings.Contains(line, "/rulesets --input -"):
		f.postedBody = string(stdin)
	case f.failCreates && strings.HasPrefix(line, "gh repo create"):
		return nil, errNotFound
	}

	return nil, nil
}

func (f *fakeRunner) transcript() []byte { return []byte(strings.Join(f.calls, "\n") + "\n") }

func spec(public bool) *ghrepo.Spec {
	return &ghrepo.Spec{Owner: "tx0tx", Name: "demo", Description: "A demo", Public: public, Dir: "/work/demo", Team: "kaixo"}
}

func TestCreate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		public bool
	}{
		{name: "public", public: true},
		{name: "private", public: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			runner := &fakeRunner{}

			var out bytes.Buffer
			if err := ghrepo.Create(t.Context(), runner, spec(tt.public), false, &out); err != nil {
				t.Fatalf("Create: %v", err)
			}

			golden.Assert(t, "create-"+tt.name+".txt", runner.transcript())

			if tt.public {
				for _, field := range []string{"node_id", `"id"`, "source"} {
					if strings.Contains(runner.postedBody, field) {
						t.Errorf("ruleset body still has %s: %s", field, runner.postedBody)
					}
				}

				if !strings.Contains(runner.postedBody, "~DEFAULT_BRANCH") {
					t.Errorf("ruleset body lost its conditions: %s", runner.postedBody)
				}
			} else if !strings.Contains(out.String(), "GitHub Team") {
				t.Errorf("private run should say rulesets need GitHub Team, got %q", out.String())
			}
		})
	}
}

func TestCreateRefusesARepositoryWithCommits(t *testing.T) {
	t.Parallel()

	runner := &fakeRunner{hasCommits: true}

	err := ghrepo.Create(t.Context(), runner, spec(true), false, &bytes.Buffer{})
	if !errors.Is(err, ghrepo.ErrHasCommits) {
		t.Fatalf("err = %v, want ErrHasCommits", err)
	}

	if len(runner.calls) != 1 {
		t.Errorf("only the preflight read should run, got %v", runner.calls)
	}
}

func TestCreateWithoutAMainRuleset(t *testing.T) {
	t.Parallel()

	runner := &fakeRunner{noRuleset: true}

	if err := ghrepo.Create(t.Context(), runner, spec(true), false, &bytes.Buffer{}); !errors.Is(err, ghrepo.ErrNoRuleset) {
		t.Errorf("err = %v, want ErrNoRuleset", err)
	}
}

func TestCreateStopsOnTheFirstFailure(t *testing.T) {
	t.Parallel()

	runner := &fakeRunner{failCreates: true}

	if err := ghrepo.Create(t.Context(), runner, spec(true), false, &bytes.Buffer{}); err == nil {
		t.Fatal("Create succeeded although gh repo create failed")
	}

	if len(runner.calls) != 2 { // the preflight read and the failed create; nothing after
		t.Errorf("work continued after a failed create: %v", runner.calls)
	}
}

func TestDryRunRunsNothing(t *testing.T) {
	t.Parallel()

	for _, public := range []bool{true, false} {
		runner := &fakeRunner{}

		var out bytes.Buffer
		if err := ghrepo.Create(t.Context(), runner, spec(public), true, &out); err != nil {
			t.Fatalf("Create dry run: %v", err)
		}

		if len(runner.calls) != 0 {
			t.Errorf("dry run executed %v", runner.calls)
		}

		name := "dry-run-private.txt"
		if public {
			name = "dry-run-public.txt"
		}

		golden.Assert(t, name, out.Bytes())
	}
}

func TestNoTeamSkipsTheGrant(t *testing.T) {
	t.Parallel()

	s := spec(true)
	s.Team = ""
	runner := &fakeRunner{}

	if err := ghrepo.Create(t.Context(), runner, s, false, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}

	for _, call := range runner.calls {
		if strings.Contains(call, "/teams/") {
			t.Errorf("granted a team although none was set: %s", call)
		}
	}
}

func TestExecRunner(t *testing.T) {
	t.Parallel()

	runner := ghrepo.ExecRunner{}

	t.Run("returns standard output and honors stdin", func(t *testing.T) {
		t.Parallel()

		out, err := runner.Run(t.Context(), t.TempDir(), []byte("piped"), "cat")
		if err != nil || string(out) != "piped" {
			t.Errorf("Run() = %q, %v", out, err)
		}
	})

	t.Run("a failing command reports its standard error", func(t *testing.T) {
		t.Parallel()

		_, err := runner.Run(t.Context(), t.TempDir(), nil, "sh", "-c", "echo oops >&2; exit 3")
		if err == nil || !strings.Contains(err.Error(), "oops") {
			t.Errorf("Run() error = %v, want one that carries stderr", err)
		}
	})
}
