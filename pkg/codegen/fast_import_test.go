package codegen

import (
	"go/token"
	"os"
	"path/filepath"
	"testing"

	"github.com/MadAppGang/dingo/pkg/typechecker"
)

// A package with only .dingo files must not make the importer fail as a whole:
// the fallback is the source importer, which is slower by orders of magnitude.
func TestGCExportImporter_DingoOnlyPackage(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "domain"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"go.mod":              "module example.com/app\n\ngo 1.25\n",
		"domain/domain.dingo": "package domain\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	imp, err := NewGCExportImporter(token.NewFileSet(), dir, "fmt", "example.com/app/domain")
	if err != nil {
		t.Fatalf("importer must tolerate a package without Go files: %v", err)
	}
	if _, err := imp.Import("fmt"); err != nil {
		t.Errorf("fmt: %v", err)
	}
	if _, err := imp.Import("example.com/app/domain"); err == nil {
		t.Error("expected an error for the package without Go files")
	}
}

func TestFastImport(t *testing.T) {
	pkg, err := typechecker.FastImport(token.NewFileSet(), "strings")
	if err != nil {
		t.Fatal(err)
	}
	if pkg.Scope().Lookup("Contains") == nil {
		t.Error("strings.Contains not found")
	}
}
