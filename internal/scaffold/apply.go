package scaffold

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Marker words. A line containing "<word>:begin" starts a block and one
// containing "<word>:end" ends it, in any comment syntax. The words are
// template-only, public-only, kinds:<kind>[,<kind>...] and feature:<name>.

const (
	manifestName = ".template-files"
	optionalFuzz = "optional/fuzz.yml"
	fuzzTarget   = ".github/workflows/fuzz.yml"
	ciWorkflow   = ".github/workflows/ci.yml"
	filePerm     = 0o644
	dirPerm      = 0o755
)

// blocks is the result of cutBlocks.
type blocks struct {
	kept    []byte
	removed []byte
}

// publicOnlyFiles exist only in public repositories.
func publicOnlyFiles() []string {
	return []string{"LICENSE", "NOTICE", ".github/workflows/scorecard.yml"}
}

// SkipPaths are never touched and never copied from a template checkout:
// version control, build output, and what the shared CI workflows leave in the
// work tree (.jp is their tooling checkout, .go-ci-reports and coverage.out
// their test reports).
func SkipPaths() []string {
	return []string{".git", "bin", ".cover", ".jp", ".go-ci-reports", "coverage.out"}
}

func jobKey() *regexp.Regexp { return regexp.MustCompile(`(?m)^ {2}([a-z][a-z0-9_-]*):\s*$`) }

func needsLine() *regexp.Regexp { return regexp.MustCompile(`(?m)^(\s*needs:\s*)\[([^\]]*)\]`) }

// Apply turns the template checkout in root into the repository opts
// describes. Run it once on a fresh checkout.
//
// It returns the commands to run in root afterwards, such as `go mod tidy`.
func Apply(root string, opts *Options) ([][]string, error) {
	if err := opts.Normalize(); err != nil {
		return nil, err
	}

	if _, err := os.Stat(filepath.Join(root, manifestName)); err != nil {
		return nil, fmt.Errorf("%s not found: not a template checkout, or already initialized: %w", manifestName, err)
	}

	post := make([][]string, 0, 1)

	// applyFuzz and applyKinds come first: they read files that removeTemplateFiles deletes.
	steps := []func() error{
		func() error { return applyFuzz(root, opts.Fuzz) },
		func() error {
			cmds, err := applyKinds(root, opts)
			post = cmds

			return err
		},
		func() error { return removeTemplateFiles(root) },
		func() error { return removePublicOnlyFiles(root, opts.Visibility) },
		func() error { return applyMarkers(root, opts) },
		func() error { return renameAll(root, opts) },
		func() error { return stampDate(root, opts.Date) },
	}

	for _, step := range steps {
		if err := step(); err != nil {
			return nil, err
		}
	}

	return append(post, []string{"go", "mod", "tidy"}), nil
}

// markerWord finds a block-start marker and captures its word.
func markerWord() *regexp.Regexp {
	return regexp.MustCompile(`(template-only|public-only|kinds:[a-z,]+|feature:[a-z]+):begin`)
}

// keepBlock decides whether the block named by a marker word stays.
func keepBlock(word string, opts *Options) bool {
	switch {
	case word == "template-only":
		return false
	case word == "public-only":
		return opts.Visibility == Public
	case strings.HasPrefix(word, "kinds:"):
		return slices.Contains(strings.Split(strings.TrimPrefix(word, "kinds:"), ","), string(opts.Kind))
	case strings.HasPrefix(word, "feature:"):
		return opts.Features().has(strings.TrimPrefix(word, "feature:"))
	}

	return false
}

// applyMarkers resolves every marker block in every text file, and drops the
// names of removed jobs from the needs lists of the CI workflow.
func applyMarkers(root string, opts *Options) error {
	return walkText(root, func(path string, data []byte) []byte {
		if !markerWord().Match(data) {
			return data
		}

		cut := cutBlocks(data, func(word string) bool { return keepBlock(word, opts) })
		if filepath.ToSlash(rel(root, path)) == ciWorkflow {
			return dropNeeds(cut.kept, jobNames(cut.removed))
		}

		return cut.kept
	})
}

// removePublicOnlyFiles deletes the files only public repositories have.
func removePublicOnlyFiles(root string, vis Visibility) error {
	if vis == Public {
		return nil
	}

	for _, name := range publicOnlyFiles() {
		if err := os.Remove(filepath.Join(root, name)); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remove %s: %w", name, err)
		}
	}

	return nil
}

// whereWeAre matches the dated heading of the handoff section in tasks/todo.md.
func whereWeAre() *regexp.Regexp {
	return regexp.MustCompile(`(?m)^## Where we are \(\d{4}-\d{2}-\d{2}\)`)
}

// stampDate dates the "Where we are" section of tasks/todo.md.
func stampDate(root, date string) error {
	path := filepath.Join(root, "tasks", "todo.md")

	data, err := os.ReadFile(path) //nolint:gosec // fixed name under the checkout
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}

	out := whereWeAre().ReplaceAll(data, []byte("## Where we are ("+date+")"))

	if err := os.WriteFile(path, out, filePerm); err != nil { //nolint:gosec // fixed name under the checkout
		return fmt.Errorf("write %s: %w", path, err)
	}

	return nil
}

// applyFuzz installs the optional nightly fuzz workflow when asked.
func applyFuzz(root string, enable bool) error {
	if !enable {
		return nil
	}

	data, err := os.ReadFile(filepath.Join(root, optionalFuzz)) //nolint:gosec // fixed name under the checkout
	if err != nil {
		return fmt.Errorf("read %s: %w", optionalFuzz, err)
	}

	if err := os.WriteFile(filepath.Join(root, fuzzTarget), data, filePerm); err != nil { //nolint:gosec // fixed name under the checkout
		return fmt.Errorf("write %s: %w", fuzzTarget, err)
	}

	return nil
}

// removeTemplateFiles deletes every path the manifest lists, then the manifest.
func removeTemplateFiles(root string) error {
	data, err := os.ReadFile(filepath.Join(root, manifestName)) //nolint:gosec // fixed name under the checkout
	if err != nil {
		return fmt.Errorf("read %s: %w", manifestName, err)
	}

	var paths []string

	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line != "" && !strings.HasPrefix(line, "#") && line != manifestName {
			paths = append(paths, line)
		}
	}

	// The manifest goes last so a failure part-way can be retried.
	paths = append(paths, manifestName)

	absRoot, err := filepath.Abs(root)
	if err != nil {
		return fmt.Errorf("resolve %s: %w", root, err)
	}

	for _, p := range paths {
		target := filepath.Join(absRoot, filepath.FromSlash(p))
		if !strings.HasPrefix(target, absRoot+string(filepath.Separator)) {
			return fmt.Errorf("%s lists %q: %w", manifestName, p, fs.ErrInvalid)
		}

		if err := os.RemoveAll(target); err != nil { //nolint:gosec // target is checked to be inside root above
			return fmt.Errorf("remove %s: %w", p, err)
		}
	}

	return nil
}

// renameAll replaces the template's names with the new ones in every text
// file, longest spelling first, then renames cmd/<template> to cmd/<name>.
func renameAll(root string, opts *Options) error {
	replacements := [][2]string{
		{TemplateModule, opts.Module},
		{"tx0tx/" + TemplateName, opts.Slug()},
		{TemplateName, opts.Name},
		{TemplatePrefix, opts.EnvPrefix()},
		{TemplatePackage, strings.ReplaceAll(opts.Name, "-", "")},
	}

	err := walkText(root, func(_ string, data []byte) []byte {
		for _, r := range replacements {
			data = bytes.ReplaceAll(data, []byte(r[0]), []byte(r[1]))
		}

		return data
	})
	if err != nil {
		return err
	}

	return renameDirs(root, map[string]string{TemplateName: opts.Name, TemplatePackage: strings.ReplaceAll(opts.Name, "-", "")})
}

// renameDirs renames every directory whose name is a key of names, deepest
// first so a parent's rename never invalidates a child's path.
func renameDirs(root string, names map[string]string) error {
	var dirs []string

	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case entry.IsDir() && slices.Contains(SkipPaths(), entry.Name()):
			return filepath.SkipDir
		case entry.IsDir() && path != root:
			if _, ok := names[entry.Name()]; ok {
				dirs = append(dirs, path)
			}
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("walk %s: %w", root, err)
	}

	slices.Reverse(dirs)

	for _, dir := range dirs {
		target := filepath.Join(filepath.Dir(dir), names[filepath.Base(dir)])
		if err := os.Rename(dir, target); err != nil {
			return fmt.Errorf("rename %s: %w", rel(root, dir), err)
		}
	}

	return nil
}

// walkText rewrites every text file under root with edit; a file whose
// content does not change is not written.
func walkText(root string, edit func(path string, data []byte) []byte) error {
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case entry.IsDir() && slices.Contains(SkipPaths(), entry.Name()):
			return filepath.SkipDir
		case entry.IsDir():
			return nil
		}

		return editFile(path, edit)
	})
	if err != nil {
		return fmt.Errorf("walk %s: %w", root, err)
	}

	return nil
}

func editFile(path string, edit func(path string, data []byte) []byte) error {
	data, err := os.ReadFile(path) //nolint:gosec // path comes from walking the checkout
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}

	if bytes.IndexByte(data, 0) >= 0 { // binary
		return nil
	}

	out := edit(path, data)
	if bytes.Equal(out, data) {
		return nil
	}

	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("stat %s: %w", path, err)
	}

	if err := os.WriteFile(path, out, info.Mode().Perm()); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}

	return nil
}

// cutBlocks resolves the marker blocks in data. keep reports whether the block
// of a marker word stays; a block that stays loses only its marker lines, one
// that goes is removed whole. It returns the new text and the removed blocks.
func cutBlocks(data []byte, keep func(word string) bool) blocks {
	var keptBuf, cutBuf bytes.Buffer

	pattern := markerWord()
	word, inside := "", false

	for _, line := range bytes.SplitAfter(data, []byte("\n")) {
		if m := pattern.FindSubmatch(line); m != nil && !inside {
			word, inside = string(m[1]), true

			continue
		}

		if inside && bytes.Contains(line, []byte(word+":end")) {
			word, inside = "", false

			continue
		}

		if !inside || keep(word) {
			keptBuf.Write(line)
		} else {
			cutBuf.Write(line)
		}
	}

	return blocks{kept: keptBuf.Bytes(), removed: cutBuf.Bytes()}
}

// jobNames returns the job keys (two-space indented) found in a workflow fragment.
func jobNames(fragment []byte) []string {
	matches := jobKey().FindAllSubmatch(fragment, -1)
	names := make([]string, 0, len(matches))

	for _, m := range matches {
		names = append(names, string(m[1]))
	}

	return names
}

// dropNeeds removes the named jobs from inline `needs: [a, b]` lists.
func dropNeeds(data []byte, names []string) []byte {
	pattern := needsLine()

	return pattern.ReplaceAllFunc(data, func(match []byte) []byte {
		parts := pattern.FindSubmatch(match)

		var kept []string

		for item := range strings.SplitSeq(string(parts[2]), ",") {
			if item = strings.TrimSpace(item); item != "" && !slices.Contains(names, item) {
				kept = append(kept, item)
			}
		}

		return fmt.Appendf(nil, "%s[%s]", parts[1], strings.Join(kept, ", "))
	})
}

func rel(root, path string) string {
	r, err := filepath.Rel(root, path)
	if err != nil {
		return path
	}

	return r
}
