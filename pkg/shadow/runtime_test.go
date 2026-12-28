package shadow

import (
	"os"
	"path/filepath"
	"testing"
)

func writeTestFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestProvidesRuntime(t *testing.T) {
	for name, tt := range map[string]struct {
		goMod string
		want  bool
	}{
		"missing":      {"module example.com/app\n\ngo 1.25\n", false},
		"required":     {"module example.com/app\n\nrequire github.com/MadAppGang/dingo v0.14.0\n", true},
		"in a block":   {"module example.com/app\n\nrequire (\n\tgithub.com/MadAppGang/dingo v0.14.0 // indirect\n)\n", true},
		"dingo itself": {"module github.com/MadAppGang/dingo\n", true},
		"other module": {"module example.com/app\n\nrequire github.com/MadAppGang/dingo-extras v1.0.0\n", false},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := providesRuntime(writeTestFile(t, "go.mod", tt.goMod))
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestImportsRuntime(t *testing.T) {
	with := writeTestFile(t, "a.dingo", "package a\n\nimport \"github.com/MadAppGang/dingo/pkg/dgo\"\n")
	without := writeTestFile(t, "b.dingo", "package b\n\nimport \"fmt\"\n")

	if !importsRuntime([]string{without, with}) {
		t.Error("the import wasn't found")
	}
	if importsRuntime([]string{without}) {
		t.Error("found an import that isn't there")
	}
}
