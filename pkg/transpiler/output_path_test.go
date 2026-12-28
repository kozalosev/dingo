package transpiler

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGoPathToDingoPath(t *testing.T) {
	for _, marker := range []string{"go.mod", "dingo.toml"} {
		root := t.TempDir()
		for _, file := range []string{marker, "build/go.mod", "build/pkg/a.go", "inplace/b.dingo"} {
			path := filepath.Join(root, filepath.FromSlash(file))
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, nil, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		for goFile, want := range map[string]string{
			"build/pkg/a.go": "pkg/a.dingo",
			"build/main.go":  "main.dingo",
			"inplace/b.go":   "inplace/b.dingo",
		} {
			got, err := GoPathToDingoPath(filepath.Join(root, filepath.FromSlash(goFile)), nil)
			if err != nil {
				t.Errorf("%s, %s: %v", marker, goFile, err)
			} else if want = filepath.Join(root, filepath.FromSlash(want)); got != want {
				t.Errorf("%s, %s: got %s, want %s", marker, goFile, got, want)
			}
		}
	}
}
