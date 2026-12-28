package shadow

import (
	"bytes"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// copyResources copies the files that aren't sources to the shadow directory: go:embed
// and tests look for them next to the .go files. Returns their relative paths.
func (b *Builder) copyResources() ([]string, error) {
	files, err := b.findResources()
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		src := filepath.Join(b.WorkspaceRoot, file)
		dst := filepath.Join(b.ShadowDir, file)
		info, err := os.Stat(src)
		if err != nil {
			return nil, err
		}
		if old, err := os.Stat(dst); err == nil && old.Size() == info.Size() && old.ModTime().Equal(info.ModTime()) {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
			return nil, err
		}
		if err := copyFile(src, dst); err != nil {
			return nil, err
		}
		if err := os.Chtimes(dst, info.ModTime(), info.ModTime()); err != nil {
			return nil, err
		}
	}
	return files, nil
}

// findResources lists the files to copy. In a git repository, ignored files are skipped:
// they are usually build artifacts, local data or secrets.
func (b *Builder) findResources() ([]string, error) {
	candidates, err := b.gitFiles()
	if err != nil {
		if candidates, err = b.walkFiles(); err != nil {
			return nil, err
		}
	}

	nested := make(map[string]bool)
	var files []string
	for _, file := range candidates {
		if !isResource(filepath.ToSlash(file)) || b.inNestedModule(filepath.Dir(file), nested) {
			continue
		}
		path := filepath.Join(b.WorkspaceRoot, file)
		if strings.HasPrefix(path, b.ShadowDir+string(filepath.Separator)) {
			continue
		}
		// git also lists deleted files, symlinks and submodules
		if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() {
			continue
		}
		files = append(files, file)
	}
	return files, nil
}

// isResource reports whether a file of the workspace belongs in the shadow directory
// and isn't copied or transpiled as a source.
func isResource(file string) bool {
	parts := strings.Split(file, "/")
	inTestdata := false
	for _, part := range parts {
		if strings.HasPrefix(part, ".") || part == "node_modules" {
			return false
		}
		inTestdata = inTestdata || part == "testdata"
	}
	if parts[0] == "vendor" {
		return false // linked by handleVendor
	}
	if inTestdata {
		return true
	}
	name := parts[len(parts)-1]
	switch filepath.Ext(name) {
	case ".go", ".dingo":
		return false
	}
	return name != "go.mod" && name != "go.sum" && name != "go.work" && name != "go.work.sum"
}

// inNestedModule reports whether a directory belongs to another module inside of the
// workspace. The results are cached in known.
func (b *Builder) inNestedModule(dir string, known map[string]bool) bool {
	if dir == "." {
		return false
	}
	nested, ok := known[dir]
	if !ok {
		_, err := os.Stat(filepath.Join(b.WorkspaceRoot, dir, "go.mod"))
		nested = err == nil || b.inNestedModule(filepath.Dir(dir), known)
		known[dir] = nested
	}
	return nested
}

// gitFiles lists tracked and new files that aren't ignored.
func (b *Builder) gitFiles() ([]string, error) {
	cmd := exec.Command("git", "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	cmd.Dir = b.WorkspaceRoot
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	var files []string
	for _, file := range bytes.Split(out, []byte{0}) {
		if len(file) > 0 {
			files = append(files, filepath.FromSlash(string(file)))
		}
	}
	return files, nil
}

// walkFiles lists all files except the ones in directories that never have resources.
func (b *Builder) walkFiles() ([]string, error) {
	var files []string
	err := filepath.WalkDir(b.WorkspaceRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			rel, err := filepath.Rel(b.WorkspaceRoot, path)
			files = append(files, rel)
			return err
		}
		name := d.Name()
		if path != b.WorkspaceRoot && (strings.HasPrefix(name, ".") || name == "node_modules" ||
			path == b.ShadowDir || path == filepath.Join(b.WorkspaceRoot, "vendor")) {
			return filepath.SkipDir
		}
		return nil
	})
	return files, err
}
