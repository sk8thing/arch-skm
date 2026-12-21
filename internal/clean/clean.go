package clean

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Options controls which directories are cleaned and where progress is written.
type Options struct {
	Dirs   []string
	Stdout io.Writer
}

// Run removes the contents of each configured directory while keeping the
// directories themselves in place. Directories that do not exist are skipped.
func Run(ctx context.Context, opts Options) error {
	stdout := opts.Stdout
	if stdout == nil {
		stdout = os.Stdout
	}

	dirs, err := prepare(opts.Dirs)
	if err != nil {
		return err
	}

	var errs []error
	for _, dir := range dirs {
		if err := ctx.Err(); err != nil {
			errs = append(errs, err)
			break
		}

		info, err := os.Stat(dir)
		if errors.Is(err, fs.ErrNotExist) {
			fmt.Fprintf(stdout, "%s: does not exist, skipping\n", dir)
			continue
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("access %q: %w", dir, err))
			continue
		}
		if !info.IsDir() {
			errs = append(errs, fmt.Errorf("%q is not a directory", dir))
			continue
		}

		entries, err := os.ReadDir(dir)
		if err != nil {
			errs = append(errs, fmt.Errorf("read %q: %w", dir, err))
			continue
		}

		fmt.Fprintf(stdout, "Cleaning %s\n", dir)
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				errs = append(errs, err)
				break
			}

			path := filepath.Join(dir, entry.Name())
			if err := os.RemoveAll(path); err != nil {
				errs = append(errs, fmt.Errorf("remove %q: %w", path, err))
				continue
			}

			fmt.Fprintf(stdout, "Removed %s\n", path)
		}
	}

	return errors.Join(errs...)
}

func prepare(dirs []string) ([]string, error) {
	protected := protectedPaths()

	cleaned := make([]string, 0, len(dirs))
	for _, dir := range dirs {
		dir, err := validate(dir, protected)
		if err != nil {
			return nil, err
		}
		cleaned = append(cleaned, dir)
	}

	return collapse(cleaned), nil
}

func validate(dir string, protected []string) (string, error) {
	if dir == "" {
		return "", fmt.Errorf("clean directory is required")
	}
	if !filepath.IsAbs(dir) {
		return "", fmt.Errorf("clean directory %q must be absolute", dir)
	}

	dir = canonical(dir)

	for _, path := range protected {
		if contains(dir, path) {
			return "", fmt.Errorf("refusing to clean %q: it contains %q", dir, path)
		}
	}

	return dir, nil
}

func protectedPaths() []string {
	var protected []string

	if home, err := os.UserHomeDir(); err == nil {
		protected = append(protected, canonical(home))
	}
	if cwd, err := os.Getwd(); err == nil {
		protected = append(protected, canonical(cwd))
	}
	if configDir, err := os.UserConfigDir(); err == nil {
		protected = append(protected, canonical(filepath.Join(configDir, "skm")))
	}

	for _, dir := range systemDirs {
		protected = append(protected, canonical(dir))
	}

	return protected
}

func collapse(dirs []string) []string {
	sort.SliceStable(dirs, func(i, j int) bool {
		return len(dirs[i]) < len(dirs[j])
	})

	kept := make([]string, 0, len(dirs))
	for _, dir := range dirs {
		nested := false
		for _, parent := range kept {
			if contains(parent, dir) {
				nested = true
				break
			}
		}
		if !nested {
			kept = append(kept, dir)
		}
	}

	return kept
}

func canonical(path string) string {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return filepath.Clean(path)
	}

	return resolved
}

func contains(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	if err != nil {
		return false
	}

	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)))
}

var systemDirs = []string{
	"/",
	"/bin",
	"/boot",
	"/dev",
	"/etc",
	"/home",
	"/lib",
	"/lib64",
	"/media",
	"/mnt",
	"/opt",
	"/proc",
	"/root",
	"/run",
	"/sbin",
	"/srv",
	"/sys",
	"/tmp",
	"/usr",
	"/var",
	"/var/tmp",
}
