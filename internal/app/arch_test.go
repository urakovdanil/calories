package app

import (
	"bytes"
	"errors"
	"go/build"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const module = "calorie_tracker"

// allowed lists, per layer, the internal layers it may import.
var allowed = map[string][]string{
	"entity":         {"entity"},
	"usecase":        {"entity"},
	"worker":         {"entity"},
	"adapter":        {"entity", "infrastructure"},
	"infrastructure": {},
	"api":            {"entity", "usecase"},
	"cmd":            {"entity", "usecase", "worker", "adapter", "infrastructure", "api", "web"},
}

// forbidden lists, per layer, external import prefixes it must not use.
var forbidden = map[string][]string{
	"entity":  {"github.com/jackc/pgx", "net/http"},
	"usecase": {"github.com/jackc/pgx", "net/http"},
	"worker":  {"github.com/jackc/pgx", "net/http"},
	"api":     {"github.com/jackc/pgx"},
}

// knownViolations are the violations still present, keyed "from -> to", with
// the step that removes them. The list may only shrink: a fixed
// violation still listed here fails the test too.
var knownViolations = map[string]string{}

// layerOf returns the layer of a module-relative package path, or "" if the
// path is not an internal package of this module. A package under internal/
// but outside internal/app gets layer "flat", which no rule allows.
func layerOf(rel string) string {
	switch {
	case strings.HasPrefix(rel, "cmd/"):
		return "cmd"
	case rel == "web":
		return "web"
	case strings.HasPrefix(rel, "internal/app/"):
		return strings.SplitN(strings.TrimPrefix(rel, "internal/app/"), "/", 2)[0]
	case strings.HasPrefix(rel, "internal/") && rel != "internal/app":
		return "flat"
	}
	return ""
}

func TestLayerDependencies(t *testing.T) {
	t.Parallel()
	root, err := filepath.Abs("../..")
	require.NoError(t, err)
	found := map[string]bool{}
	for _, top := range []string{"internal", "cmd"} {
		err := filepath.WalkDir(filepath.Join(root, top), func(path string, d fs.DirEntry, err error) error {
			if err != nil || !d.IsDir() {
				return err
			}
			if name := d.Name(); name == "testdata" || strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
			pkg, err := build.ImportDir(path, 0)
			if err != nil {
				if _, ok := errors.AsType[*build.NoGoError](err); ok {
					return nil
				}
				return err
			}
			rel, _ := filepath.Rel(root, path)
			rel = filepath.ToSlash(rel)
			from := layerOf(rel)
			if from == "" || from == "web" {
				return nil
			}
			if _, ok := allowed[from]; !ok {
				t.Errorf("%s: unknown layer %q", rel, from)
				return nil
			}
			for _, imp := range pkg.Imports {
				if key, bad := check(rel, from, imp); bad {
					found[key] = true
				}
			}
			for _, name := range pkg.GoFiles {
				if poolAllowed(rel, name) {
					continue
				}
				b, err := os.ReadFile(filepath.Join(path, name))
				if err != nil {
					return err
				}
				require.False(t, bytes.Contains(b, []byte(".Pool()")), "%s/%s uses the connection pool: only adapter/store/storage.go may", rel, name)
			}
			return nil
		})
		require.NoError(t, err)
	}
	for key := range found {
		_, ok := knownViolations[key]
		require.False(t, !ok, "new layer violation: %s", key)
	}
	for key, step := range knownViolations {
		require.False(t, !found[key], "violation %q is fixed (%s): remove it from knownViolations", key, step)
	}
}

// poolAllowed reports whether a non-test file may call postgres.Client.Pool:
// only the package that defines it and store's withTx.
func poolAllowed(rel, file string) bool {
	return rel == "internal/app/infrastructure/postgres" || rel == "internal/app/adapter/store" && file == "storage.go"
}

// check reports whether importing imp from package rel (in layer from)
// breaks the layer rules, and the knownViolations key for it.
func check(rel, from, imp string) (string, bool) {
	if dep, ok := strings.CutPrefix(imp, module+"/"); ok {
		to := layerOf(dep)
		if to == "" || slices.Contains(allowed[from], to) {
			return "", false
		}
		return rel + " -> " + dep, true
	}
	for _, p := range forbidden[from] {
		if imp == p || strings.HasPrefix(imp, p+"/") {
			return rel + " -> " + p, true
		}
	}
	return "", false
}
