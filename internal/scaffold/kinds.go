package scaffold

import (
	"bufio"
	"bytes"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Kinds of repository.
const (
	KindCLI     Kind = "cli"
	KindService Kind = "service"
	KindLibrary Kind = "library"
)

// Where the template keeps what only some kinds and features need. The
// directories start with an underscore so the Go tool ignores the code in them.
const (
	kindsDir     = "_kinds"
	featuresDir  = "_features"
	overlayDir   = "files"
	removeList   = "remove.txt"
	postInitList = "post-init.txt"
)

// Features are the optional additions to a kind.
type Features map[string]bool

func (f Features) has(name string) bool { return f[name] }

// Features returns the features o switches on.
func (o *Options) Features() Features {
	return Features{"connect": o.Connect}
}

// applyKinds applies the overlay of the chosen kind, then of each enabled
// feature: the removal list first, then the files, which overwrite.
func applyKinds(root string, opts *Options) ([][]string, error) {
	overlays := []string{filepath.Join(kindsDir, string(opts.Kind))}

	for _, name := range slices.Sorted(maps.Keys(opts.Features())) {
		if opts.Features().has(name) {
			overlays = append(overlays, filepath.Join(featuresDir, name))
		}
	}

	var post [][]string

	for _, dir := range overlays {
		if err := applyOverlay(root, dir); err != nil {
			return nil, err
		}

		cmds, err := readPostInit(filepath.Join(root, dir, postInitList))
		if err != nil {
			return nil, err
		}

		post = append(post, cmds...)
	}

	return post, nil
}

// readPostInit reads the commands an overlay wants run after scaffolding, one
// per line, split on spaces. A missing file lists none.
func readPostInit(list string) ([][]string, error) {
	data, err := os.ReadFile(list) //nolint:gosec // path built from the checkout and fixed names
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}

		return nil, fmt.Errorf("read %s: %w", list, err)
	}

	var cmds [][]string

	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		if line := strings.TrimSpace(scanner.Text()); line != "" && !strings.HasPrefix(line, "#") {
			cmds = append(cmds, strings.Fields(line))
		}
	}

	return cmds, nil
}

// applyOverlay removes the paths in <dir>/remove.txt, then copies <dir>/files
// over the tree. A missing directory is an empty overlay.
func applyOverlay(root, dir string) error {
	base := filepath.Join(root, dir)
	if _, err := os.Stat(base); err != nil {
		return nil //nolint:nilerr // a kind without an overlay changes nothing
	}

	if err := removeListed(root, filepath.Join(base, removeList)); err != nil {
		return err
	}

	return copyOver(filepath.Join(base, overlayDir), root)
}

func removeListed(root, list string) error {
	data, err := os.ReadFile(list) //nolint:gosec // path built from the checkout and fixed names
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}

		return fmt.Errorf("read %s: %w", list, err)
	}

	absRoot, err := filepath.Abs(root)
	if err != nil {
		return fmt.Errorf("resolve %s: %w", root, err)
	}

	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		target := filepath.Join(absRoot, filepath.FromSlash(line))
		if !strings.HasPrefix(target, absRoot+string(filepath.Separator)) {
			return fmt.Errorf("%s lists %q: %w", list, line, fs.ErrInvalid)
		}

		if err := os.RemoveAll(target); err != nil { //nolint:gosec // target is checked to be inside root above
			return fmt.Errorf("remove %s: %w", line, err)
		}
	}

	return nil
}

// copyOver copies the tree at src onto dst, overwriting existing files.
func copyOver(src, dst string) error {
	if _, err := os.Stat(src); err != nil {
		return nil //nolint:nilerr // an overlay without files only removes
	}

	err := filepath.WalkDir(src, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		relPath := rel(src, path)
		target := filepath.Join(dst, relPath)

		if entry.IsDir() {
			return os.MkdirAll(target, dirPerm)
		}

		data, readErr := os.ReadFile(path) //nolint:gosec // path comes from walking the overlay
		if readErr != nil {
			return fmt.Errorf("read %s: %w", path, readErr)
		}

		info, statErr := entry.Info()
		if statErr != nil {
			return fmt.Errorf("stat %s: %w", path, statErr)
		}

		return os.WriteFile(target, data, info.Mode().Perm()) //nolint:gosec // target is inside the checkout
	})
	if err != nil {
		return fmt.Errorf("copy overlay %s: %w", src, err)
	}

	return nil
}
