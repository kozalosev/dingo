package shadow

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestResources(t *testing.T) {
	files := appFiles()
	for name, content := range map[string]string{
		"db/migrations/1.sql":     "SELECT 1;",
		"a/testdata/input.go":     "package broken",
		"a/testdata/x.dingo":      "x",
		".env":                    "SECRET=1",
		".github/ci.yml":          "x",
		"node_modules/x/index.js": "x",
		"nested/go.mod":           "module example.com/nested\n",
		"nested/data.txt":         "x",
		"data/app.db":             "x",
		".gitignore":              "/data/\n/build/\n",
	} {
		files[name] = content
	}

	for _, git := range []bool{false, true} {
		w := newWorkspace(t, files)
		if git {
			if out, err := exec.Command("git", "init", "-q", w.root).CombinedOutput(); err != nil {
				t.Skipf("git init: %v\n%s", err, out)
			}
		}
		if _, err := w.build(); err != nil {
			t.Fatal(err)
		}
		for name, want := range map[string]bool{
			"db/migrations/1.sql": true, "a/testdata/input.go": true, "a/testdata/x.dingo": true,
			".env": false, ".github": false, "node_modules": false, "nested": false, "data/app.db": !git,
		} {
			if w.exists(name) != want {
				t.Errorf("git = %t, %s: exists = %t, want %t", git, name, !want, want)
			}
		}

		w.write("db/migrations/1.sql", "SELECT 2222;")
		w.remove("a/testdata/x.dingo")
		if _, err := w.build(); err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(filepath.Join(w.root, "build", "db", "migrations", "1.sql"))
		if err != nil || string(got) != "SELECT 2222;" {
			t.Errorf("the resource isn't updated: %q, %v", got, err)
		}
		if w.exists("a/testdata/x.dingo") {
			t.Error("a deleted resource is still there")
		}
	}
}
