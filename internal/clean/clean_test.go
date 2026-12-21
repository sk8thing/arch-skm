package clean

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func isolate(t *testing.T) {
	t.Helper()

	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
}

func writeFile(t *testing.T, path string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatalf("create parent directory: %v", err)
	}
	if err := os.WriteFile(path, []byte("content"), 0644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestRunRemovesContents(t *testing.T) {
	isolate(t)
	dir := t.TempDir()

	writeFile(t, filepath.Join(dir, "file"))
	writeFile(t, filepath.Join(dir, "nested", "file"))

	outside := filepath.Join(t.TempDir(), "keep")
	writeFile(t, outside)
	if err := os.Symlink(outside, filepath.Join(dir, "link")); err != nil {
		t.Fatalf("create symlink: %v", err)
	}

	var out bytes.Buffer
	if err := Run(t.Context(), Options{Dirs: []string{dir}, Stdout: &out}); err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read cleaned directory: %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("cleaned directory has %d entries, want 0", len(entries))
	}

	if _, err := os.Stat(outside); err != nil {
		t.Errorf("symlink target was removed: %v", err)
	}

	for _, want := range []string{"Cleaning " + dir, "Removed " + filepath.Join(dir, "file")} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output = %q, want it to contain %q", out.String(), want)
		}
	}
}

func TestRunSkipsMissingDirectory(t *testing.T) {
	isolate(t)
	dir := filepath.Join(t.TempDir(), "missing")

	var out bytes.Buffer
	if err := Run(t.Context(), Options{Dirs: []string{dir}, Stdout: &out}); err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	if !strings.Contains(out.String(), "does not exist") {
		t.Errorf("output = %q, want it to mention the missing directory", out.String())
	}
}

func TestRunRejectsFile(t *testing.T) {
	isolate(t)
	path := filepath.Join(t.TempDir(), "file")
	writeFile(t, path)

	err := Run(t.Context(), Options{Dirs: []string{path}, Stdout: io.Discard})
	if err == nil {
		t.Fatal("Run() succeeded, want error")
	}
	if !strings.Contains(err.Error(), "not a directory") {
		t.Errorf("Run() error = %q, want it to mention the file type", err)
	}
}

func TestRunValidatesDirectories(t *testing.T) {
	isolate(t)

	tests := []struct {
		name string
		dir  string
		want string
	}{
		{"empty", "", "required"},
		{"relative", "build", "must be absolute"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := Run(t.Context(), Options{Dirs: []string{tt.dir}, Stdout: io.Discard})
			if err == nil {
				t.Fatal("Run() succeeded, want error")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("Run() error = %q, want it to contain %q", err, tt.want)
			}
		})
	}
}

func TestRunCollapsesNestedDirectories(t *testing.T) {
	isolate(t)
	outer := t.TempDir()
	inner := filepath.Join(outer, "inner")

	writeFile(t, filepath.Join(outer, "file"))
	writeFile(t, filepath.Join(inner, "file"))

	var out bytes.Buffer
	if err := Run(t.Context(), Options{Dirs: []string{inner, outer, outer}, Stdout: &out}); err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	entries, err := os.ReadDir(outer)
	if err != nil {
		t.Fatalf("read cleaned directory: %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("cleaned directory has %d entries, want 0", len(entries))
	}

	if got := strings.Count(out.String(), "Cleaning "+outer); got != 1 {
		t.Errorf("output cleans %q %d times, want once", outer, got)
	}
	if strings.Contains(out.String(), "Cleaning "+inner) {
		t.Errorf("output = %q, want nested directory to be collapsed", out.String())
	}
}

func TestRunRefusesProtectedPaths(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	configDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configDir)
	cwd := t.TempDir()
	t.Chdir(cwd)

	tests := []struct {
		name string
		dir  string
	}{
		{"root", string(os.PathSeparator)},
		{"home", home},
		{"home parent", filepath.Dir(home)},
		{"working directory", cwd},
		{"config directory parent", configDir},
		{"system directory", "/tmp"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := Run(t.Context(), Options{Dirs: []string{tt.dir}, Stdout: io.Discard})
			if err == nil {
				t.Fatal("Run() succeeded, want error")
			}
			if !strings.Contains(err.Error(), "refusing to clean") {
				t.Errorf("Run() error = %q, want it to refuse the path", err)
			}
		})
	}
}

func TestRunStopsOnCanceledContext(t *testing.T) {
	isolate(t)
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "file"))

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := Run(ctx, Options{Dirs: []string{dir}, Stdout: io.Discard})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Run() error = %v, want context.Canceled", err)
	}

	entries, readErr := os.ReadDir(dir)
	if readErr != nil {
		t.Fatalf("read directory: %v", readErr)
	}
	if len(entries) != 1 {
		t.Errorf("directory has %d entries, want the file to remain", len(entries))
	}
}

func TestRunContinuesAfterDirectoryError(t *testing.T) {
	isolate(t)
	bad := filepath.Join(t.TempDir(), "file")
	writeFile(t, bad)
	good := t.TempDir()
	writeFile(t, filepath.Join(good, "file"))

	err := Run(t.Context(), Options{Dirs: []string{bad, good}, Stdout: io.Discard})
	if err == nil {
		t.Fatal("Run() succeeded, want error")
	}

	entries, readErr := os.ReadDir(good)
	if readErr != nil {
		t.Fatalf("read directory: %v", readErr)
	}
	if len(entries) != 0 {
		t.Errorf("good directory has %d entries, want 0", len(entries))
	}
}
