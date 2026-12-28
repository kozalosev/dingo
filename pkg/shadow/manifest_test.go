package shadow

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/MadAppGang/dingo/pkg/config"
)

// workspace is a module in a temporary directory.
type workspace struct {
	t    *testing.T
	root string
}

func newWorkspace(t *testing.T, files map[string]string) workspace {
	w := workspace{t, t.TempDir()}
	w.write("go.mod", "module example.com/app\n\ngo 1.25\n")
	for name, content := range files {
		w.write(name, content)
	}
	return w
}

func (w workspace) write(name, content string) {
	w.t.Helper()
	file := filepath.Join(w.root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		w.t.Fatal(err)
	}
}

func (w workspace) remove(name string) {
	w.t.Helper()
	if err := os.Remove(filepath.Join(w.root, filepath.FromSlash(name))); err != nil {
		w.t.Fatal(err)
	}
}

// build returns the names of the transpiled files.
func (w workspace) build() ([]string, error) {
	var transpiled []string
	b := NewBuilder(w.root, "build", config.DefaultConfig())
	b.OnProgress = func(_, _ int, file string) {
		transpiled = append(transpiled, filepath.ToSlash(file))
	}
	_, err := b.Build(nil)
	sort.Strings(transpiled)
	return transpiled, err
}

func (w workspace) expect(want ...string) {
	w.t.Helper()
	got, err := w.build()
	if err != nil {
		w.t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		w.t.Errorf("transpiled %q, want %q", got, want)
	}
}

func (w workspace) exists(name string) bool {
	_, err := os.Stat(filepath.Join(w.root, "build", filepath.FromSlash(name)))
	return err == nil
}

func appFiles() map[string]string {
	return map[string]string{
		"main.dingo":    "package main\n\nimport \"example.com/app/a\"\n\nfunc main() { a.F() }\n",
		"a/a.dingo":     "package a\n\nimport \"example.com/app/b\"\n\nfunc F() { b.F() }\n",
		"b/b.dingo":     "package b\n\nfunc F() { G() }\n",
		"b/g.go":        "package b\n\nfunc G() {}\n",
		"other/o.dingo": "package other\n\nfunc F() {}\n",
	}
}

func TestIncrementalBuild(t *testing.T) {
	w := newWorkspace(t, appFiles())
	w.expect("a/a.dingo", "b/b.dingo", "main.dingo", "other/o.dingo")
	w.expect()

	// Importers depend on the types of the package
	w.write("b/b.dingo", "package b\n\nfunc F() int { return 1 }\n")
	w.expect("a/a.dingo", "b/b.dingo", "main.dingo")
	w.write("b/g.go", "package b\n\nfunc G() int { return 1 }\n")
	w.expect("a/a.dingo", "b/b.dingo", "main.dingo")

	// An older file can be different too, for example after git checkout
	file := filepath.Join(w.root, "other", "o.dingo")
	info, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	w.write("other/o.dingo", "package other\n\nfunc G() {}\n")
	old := info.ModTime().Add(-1e12)
	if err := os.Chtimes(file, old, old); err != nil {
		t.Fatal(err)
	}
	w.expect("other/o.dingo")

	w.write("go.mod", "module example.com/app\n\ngo 1.24\n")
	w.expect("a/a.dingo", "b/b.dingo", "main.dingo", "other/o.dingo")
}

func TestStaleFilesAreRemoved(t *testing.T) {
	w := newWorkspace(t, appFiles())
	w.expect("a/a.dingo", "b/b.dingo", "main.dingo", "other/o.dingo")
	w.write("build/mine.txt", "not from Dingo")

	w.remove("other/o.dingo")
	w.remove("b/g.go")
	w.write("b/h.dingo", "package b\n\nfunc G() {}\n")
	w.expect("a/a.dingo", "b/b.dingo", "b/h.dingo", "main.dingo")

	for name, want := range map[string]bool{
		"other": false, "b/g.go": false, "b/h.go": true, "b/b.go": true, "main.go": true, "mine.txt": true,
	} {
		if w.exists(name) != want {
			t.Errorf("%s: exists = %t, want %t", name, !want, want)
		}
	}
}

func TestRevertAfterFailedBuild(t *testing.T) {
	files := appFiles()
	w := newWorkspace(t, files)
	w.expect("a/a.dingo", "b/b.dingo", "main.dingo", "other/o.dingo")

	w.write("a/a.dingo", strings.Replace(files["a/a.dingo"], "b.F()", "b.F(); b.F()", 1))
	w.write("main.dingo", "package main\n\nfunc main() { x := }\n")
	if _, err := w.build(); err == nil {
		t.Fatal("expected a syntax error")
	}

	w.write("a/a.dingo", files["a/a.dingo"])
	w.write("main.dingo", files["main.dingo"])
	w.expect("a/a.dingo", "main.dingo")
}
