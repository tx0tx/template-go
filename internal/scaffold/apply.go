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
// containing "<word>:end" ends it, in any comment syntax.
const (
	markTemplateOnly = "template-only"
	markPublicOnly   = "public-only"
)

const (
	manifestName = ".template-files"
	optionalFuzz = "optional/fuzz.yml"
	fuzzTarget   = ".github/workflows/fuzz.yml"
	ciWorkflow   = ".github/workflows/ci.yml"
	filePerm     = 0o644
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
func Apply(root string, opts Options) error {
	opts, err := opts.Normalize()
	if err != nil {
		return err
	}

	if _, err := os.Stat(filepath.Join(root, manifestName)); err != nil {
		return fmt.Errorf("%s not found: not a template checkout, or already initialized: %w", manifestName, err)
	}

	// applyFuzz comes first: it copies a file that removeTemplateFiles deletes.
	steps := []func() error{
		func() error { return applyFuzz(root, opts.Fuzz) },
		func() error { return removeTemplateFiles(root) },
		func() error { return stripTemplateOnly(root) },
		func() error { return applyVisibility(root, opts.Visibility) },
		func() error { return renameAll(root, opts) },
		func() error { return stampDate(root, opts.Date) },
	}

	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}

	return nil
}

// stripTemplateOnly removes the template-only blocks from every text file, and
// the names of template-only jobs from the needs lists in the CI workflow.
func stripTemplateOnly(root string) error {
	return walkText(root, func(path string, data []byte) []byte {
		if !bytes.Contains(data, []byte(markTemplateOnly+":begin")) {
			return data
		}

		cut := cutBlocks(data, markTemplateOnly, false)
		if filepath.ToSlash(rel(root, path)) == ciWorkflow {
			return dropNeeds(cut.kept, jobNames(cut.removed))
		}

		return cut.kept
	})
}

// applyVisibility keeps public-only blocks and files for public repositories
// and removes them for private ones.
func applyVisibility(root string, vis Visibility) error {
	keep := vis == Public

	if !keep {
		for _, name := range publicOnlyFiles() {
			if err := os.Remove(filepath.Join(root, name)); err != nil && !os.IsNotExist(err) {
				return fmt.Errorf("remove %s: %w", name, err)
			}
		}
	}

	return walkText(root, func(_ string, data []byte) []byte {
		if !bytes.Contains(data, []byte(markPublicOnly+":begin")) {
			return data
		}

		return cutBlocks(data, markPublicOnly, keep).kept
	})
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
func renameAll(root string, opts Options) error {
	replacements := [][2]string{
		{TemplateModule, opts.Module},
		{"tx0tx/" + TemplateName, opts.Slug()},
		{TemplateName, opts.Name},
		{TemplatePrefix, opts.EnvPrefix()},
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

	oldDir := filepath.Join(root, "cmd", TemplateName)
	if _, err := os.Stat(oldDir); err != nil {
		return nil //nolint:nilerr // a template without a cmd directory has nothing to rename
	}

	if err := os.Rename(oldDir, filepath.Join(root, "cmd", opts.Name)); err != nil {
		return fmt.Errorf("rename cmd/%s: %w", TemplateName, err)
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

// cutBlocks processes the blocks delimited by "<word>:begin" and "<word>:end"
// lines. With keep false the blocks and their markers are removed; with keep
// true only the marker lines are removed. It returns the new text and the text
// of the removed blocks.
func cutBlocks(data []byte, word string, keep bool) blocks {
	var keptBuf, cutBuf bytes.Buffer

	inside := false

	for _, line := range bytes.SplitAfter(data, []byte("\n")) {
		switch {
		case bytes.Contains(line, []byte(word+":begin")):
			inside = true
		case bytes.Contains(line, []byte(word+":end")):
			inside = false
		case inside && keep, !inside:
			keptBuf.Write(line)
		default:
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
