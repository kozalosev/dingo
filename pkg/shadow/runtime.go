package shadow

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"golang.org/x/mod/modfile"

	"github.com/MadAppGang/dingo/pkg/version"
)

const (
	runtimeModule  = "github.com/MadAppGang/dingo"
	runtimePackage = runtimeModule + "/pkg/dgo"
)

// ensureRuntime adds the dgo runtime to the shadow go.mod if any of the files
// imports it and the module doesn't require it yet.
//
// A workspace go.mod usually lacks this requirement: the only imports of dgo are
// in .dingo files, which the go command can't see, so `go mod tidy` removes it.
// The version matches the transpiler, because the generated code relies on it.
func (b *Builder) ensureRuntime(files []string) error {
	// With vendoring, dependencies are managed by the user
	if b.hasVendor() || !importsRuntime(files) {
		return nil
	}

	provided, err := providesRuntime(filepath.Join(b.ShadowDir, "go.mod"))
	if err != nil || provided {
		return err
	}

	cmd := exec.Command("go", "get", runtimePackage+"@v"+version.Version)
	cmd.Dir = b.ShadowDir
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("failed to add the Dingo runtime %s: %w\n%s", runtimePackage, err, bytes.TrimSpace(out))
	}
	return nil
}

// importsRuntime reports whether any of the files (.dingo or .go) imports dgo.
func importsRuntime(files []string) bool {
	quoted := []byte(`"` + runtimePackage + `"`)
	for _, file := range files {
		// Unreadable files are reported by the transpilation step
		if src, err := os.ReadFile(file); err == nil && bytes.Contains(src, quoted) {
			return true
		}
	}
	return false
}

// providesRuntime reports whether the go.mod file is the runtime module itself
// or already requires it.
func providesRuntime(goModPath string) (bool, error) {
	data, err := os.ReadFile(goModPath)
	if err != nil {
		return false, err
	}
	mod, err := modfile.ParseLax(goModPath, data, nil)
	if err != nil {
		return false, err
	}
	if mod.Module != nil && mod.Module.Mod.Path == runtimeModule {
		return true, nil
	}
	for _, req := range mod.Require {
		if req.Mod.Path == runtimeModule {
			return true, nil
		}
	}
	return false, nil
}

// hasVendor reports whether the workspace has a vendor directory.
func (b *Builder) hasVendor() bool {
	_, err := os.Stat(filepath.Join(b.WorkspaceRoot, "vendor"))
	return err == nil
}
