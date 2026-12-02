package ghrepo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
)

// Defaults for the org standard.
const (
	apiCommand        = "api"
	DefaultOrg        = "tx0tx"
	DefaultTeam       = "kaixo"
	rulesetSourceRepo = "tx0tx/retry"
	rulesetName       = "main"
	templateRepo      = "tx0tx/template-go"
)

// Errors returned by Create.
var (
	ErrHasCommits = errors.New("repository already has commits")
	ErrNoRuleset  = errors.New("no ruleset named main on the source repository")
)

// Runner runs one external command and returns its standard output.
type Runner interface {
	Run(ctx context.Context, dir string, stdin []byte, name string, args ...string) ([]byte, error)
}

// ExecRunner runs real commands.
type ExecRunner struct{}

// Spec describes the repository to create.
type Spec struct {
	Owner       string
	Name        string
	Description string
	Public      bool
	// Dir is the local repository holding the scaffolded tree.
	Dir string
	// Team is granted write access (CODEOWNERS is ignored without it); empty skips the grant.
	Team string
}

type executor struct {
	runner Runner
	dryRun bool
	out    io.Writer
	dir    string
}

// Run implements Runner.
func (ExecRunner) Run(ctx context.Context, dir string, stdin []byte, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // the callers pass fixed program names
	cmd.Dir = dir

	var stdout, stderr bytes.Buffer

	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}

	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}

	return stdout.Bytes(), nil
}

// FullName returns owner/name.
func (s *Spec) FullName() string { return s.Owner + "/" + s.Name }

// TemplateRepo is the repository the generator fetches.
func TemplateRepo() string { return templateRepo }

// Create makes the repository, pushes the scaffold, and applies the org
// standard. With dryRun true it runs nothing and writes each command it would
// run to out.
func Create(ctx context.Context, runner Runner, spec *Spec, dryRun bool, out io.Writer) error {
	exe := &executor{runner: runner, dryRun: dryRun, out: out, dir: spec.Dir}

	if err := exe.preflight(ctx, spec); err != nil {
		return err
	}

	createArgs := []string{"repo", "create", spec.FullName(), "--private", "--source", ".", "--remote", "origin", "--push"}
	if spec.Public {
		createArgs[3] = "--public"
	}

	if spec.Description != "" {
		createArgs = append(createArgs, "--description", spec.Description)
	}

	if err := exe.gh(ctx, "create the repository and push the initial scaffold to main", createArgs...); err != nil {
		return err
	}

	if err := exe.settings(ctx, spec); err != nil {
		return err
	}

	if spec.Public {
		if err := exe.publicOnly(ctx, spec); err != nil {
			return err
		}
	} else {
		printf(out, "note: private repository: no branch ruleset was created (rulesets on private repositories need GitHub Team);\n")
		printf(out, "      ci-gate stays advisory until the plan allows a ruleset.\n")
	}

	return exe.grantTeam(ctx, spec)
}

func printf(w io.Writer, format string, args ...any) {
	if _, err := fmt.Fprintf(w, format, args...); err != nil {
		return // progress output only; there is nothing useful to do when it fails
	}
}

func (e *executor) say(title string, args ...string) {
	printf(e.out, "  # %s\n  gh %s\n", title, strings.Join(args, " "))
}

// gh runs gh with args, or only prints the command in a dry run.
func (e *executor) gh(ctx context.Context, title string, args ...string) error {
	_, err := e.ghOut(ctx, title, nil, args...)

	return err
}

func (e *executor) ghOut(ctx context.Context, title string, stdin []byte, args ...string) ([]byte, error) {
	e.say(title, args...)

	if e.dryRun {
		return nil, nil
	}

	out, err := e.runner.Run(ctx, e.dir, stdin, "gh", args...)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", title, err)
	}

	return out, nil
}

// preflight refuses to touch a repository that already has commits.
func (e *executor) preflight(ctx context.Context, spec *Spec) error {
	args := []string{apiCommand, "repos/" + spec.FullName() + "/commits?per_page=1"}
	e.say("refuse if the repository already has commits", args...)

	if e.dryRun {
		return nil
	}

	out, err := e.runner.Run(ctx, e.dir, nil, "gh", args...)
	if err != nil {
		// A missing repository, or an empty one (409), is what we want.
		return nil //nolint:nilerr // any failure here means there is nothing to protect
	}

	var commits []json.RawMessage
	if json.Unmarshal(out, &commits) == nil && len(commits) > 0 {
		return fmt.Errorf("%w: %s", ErrHasCommits, spec.FullName())
	}

	return nil
}

// settings applies the repository settings every repo gets.
func (e *executor) settings(ctx context.Context, spec *Spec) error {
	repo := "repos/" + spec.FullName()

	calls := [][]string{
		{
			apiCommand,
			"-X",
			"PATCH",
			repo,
			"-F",
			"delete_branch_on_merge=true",
			"-F",
			"has_wiki=false",
			"-F",
			"has_projects=false",
			"--silent",
		},
		{
			"api",
			"-X",
			"PUT",
			repo + "/actions/permissions",
			"-F",
			"enabled=true",
			"-f",
			"allowed_actions=all",
			"-F",
			"sha_pinning_required=true",
			"--silent",
		},
	}

	for _, args := range calls {
		if err := e.gh(ctx, "repository settings", args...); err != nil {
			return err
		}
	}

	return nil
}

// publicOnly copies the main ruleset from retry and turns on the security features.
func (e *executor) publicOnly(ctx context.Context, spec *Spec) error {
	repo := "repos/" + spec.FullName()

	if err := e.copyRuleset(ctx, spec); err != nil {
		return err
	}

	for _, endpoint := range []string{"private-vulnerability-reporting", "vulnerability-alerts"} {
		if err := e.gh(ctx, "turn on "+endpoint, apiCommand, "-X", "PUT", repo+"/"+endpoint, "--silent"); err != nil {
			return err
		}
	}

	return nil
}

// copyRuleset recreates the ruleset named main from the source repository.
func (e *executor) copyRuleset(ctx context.Context, spec *Spec) error {
	target := "repos/" + spec.FullName() + "/rulesets"
	post := []string{apiCommand, "-X", "POST", target, "--input", "-"}

	if e.dryRun {
		e.say("read the main ruleset from "+rulesetSourceRepo, apiCommand, "repos/"+rulesetSourceRepo+"/rulesets")
		e.say("recreate it, without server-assigned fields", post...)

		return nil
	}

	id, err := e.findRuleset(ctx)
	if err != nil {
		return err
	}

	raw, err := e.ghOut(ctx, "read the ruleset", nil, apiCommand, fmt.Sprintf("repos/%s/rulesets/%d", rulesetSourceRepo, id))
	if err != nil {
		return err
	}

	body, err := stripServerFields(raw)
	if err != nil {
		return err
	}

	_, err = e.ghOut(ctx, "recreate it, without server-assigned fields", body, post...)

	return err
}

// findRuleset returns the id of the source repository's ruleset named main.
func (e *executor) findRuleset(ctx context.Context) (int, error) {
	list, err := e.ghOut(ctx, "find the main ruleset on "+rulesetSourceRepo, nil, apiCommand, "repos/"+rulesetSourceRepo+"/rulesets")
	if err != nil {
		return 0, err
	}

	var rulesets []struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	}

	if err := json.Unmarshal(list, &rulesets); err != nil {
		return 0, fmt.Errorf("decode rulesets: %w", err)
	}

	for _, ruleset := range rulesets {
		if ruleset.Name == rulesetName {
			return ruleset.ID, nil
		}
	}

	return 0, ErrNoRuleset
}

// stripServerFields keeps only the fields a ruleset accepts on creation.
func stripServerFields(raw []byte) ([]byte, error) {
	var full map[string]json.RawMessage
	if err := json.Unmarshal(raw, &full); err != nil {
		return nil, fmt.Errorf("decode ruleset: %w", err)
	}

	keep := map[string]json.RawMessage{}

	for _, key := range []string{"name", "target", "enforcement", "conditions", "rules", "bypass_actors"} {
		if value, ok := full[key]; ok {
			keep[key] = value
		}
	}

	body, err := json.Marshal(keep)
	if err != nil {
		return nil, fmt.Errorf("encode ruleset: %w", err)
	}

	return body, nil
}

// grantTeam gives the team write access: CODEOWNERS is ignored without it.
func (e *executor) grantTeam(ctx context.Context, spec *Spec) error {
	if spec.Team == "" {
		return nil
	}

	endpoint := fmt.Sprintf("orgs/%s/teams/%s/repos/%s", spec.Owner, spec.Team, spec.FullName())

	return e.gh(ctx, "grant the team write access (CODEOWNERS needs it)", apiCommand, "-X", "PUT", endpoint, "-f", "permission=push")
}
