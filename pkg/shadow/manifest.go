package shadow

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/MadAppGang/dingo/pkg/transpiler"
	"github.com/MadAppGang/dingo/pkg/version"
)

// manifestName is the name of the manifest in the shadow directory.
const manifestName = ".dingo-manifest.json"

// manifest describes what the shadow directory was built from. Paths are relative
// to the workspace and use forward slashes.
type manifest struct {
	// Toolchain identifies everything that affects all files: the transpiler, its
	// options and the dependencies of the module.
	Toolchain string `json:"toolchain"`

	// Sources maps .dingo and .go files of the workspace to hashes of their content.
	Sources map[string]string `json:"sources"`

	// Outputs are the files written to the shadow directory.
	Outputs []string `json:"outputs"`
}

// readManifest returns the manifest of the previous build, or an empty one.
func (b *Builder) readManifest() manifest {
	var m manifest
	if data, err := os.ReadFile(filepath.Join(b.ShadowDir, manifestName)); err == nil {
		if json.Unmarshal(data, &m) != nil {
			return manifest{}
		}
	}
	return m
}

func (b *Builder) writeManifest(m manifest) error {
	data, err := json.MarshalIndent(m, "", "\t")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(b.ShadowDir, manifestName), data, 0644)
}

// newManifest describes the current state of the workspace, without outputs.
func (b *Builder) newManifest(sources []string) (manifest, error) {
	m := manifest{Sources: make(map[string]string, len(sources))}
	for _, file := range sources {
		hash, err := hashFile(file)
		if err != nil {
			return m, err
		}
		m.Sources[b.relSlash(file)] = hash
	}

	goMod, err := hashFile(filepath.Join(b.WorkspaceRoot, "go.mod"))
	if err != nil {
		return m, err
	}
	m.Toolchain = fmt.Sprintf("%s debug=%t go.mod=%s", transpilerID(), b.Debug, goMod)
	return m, nil
}

// transpilerID identifies the running binary. The version isn't enough, because it
// stays the same in development builds.
func transpilerID() string {
	if exe, err := os.Executable(); err == nil {
		if info, err := os.Stat(exe); err == nil {
			return fmt.Sprintf("%s-%d-%d", version.Version, info.Size(), info.ModTime().UnixNano())
		}
	}
	return version.Version
}

// outdatedPackages returns the directories whose files have to be transpiled again.
// The generated code depends on the types from other files, so these are packages with
// added, changed or removed files and all packages that import them.
func (b *Builder) outdatedPackages(previous, current manifest) map[string]bool {
	outdated := make(map[string]bool)
	if previous.Toolchain != current.Toolchain {
		for file := range current.Sources {
			outdated[path.Dir(file)] = true
		}
		return outdated
	}

	for file, hash := range current.Sources {
		if previous.Sources[file] != hash {
			outdated[path.Dir(file)] = true
		}
	}
	for file := range previous.Sources {
		if _, ok := current.Sources[file]; !ok {
			outdated[path.Dir(file)] = true
		}
	}
	if len(outdated) == 0 {
		return outdated
	}

	importers := b.localImporters(current)
	queue := make([]string, 0, len(outdated))
	for dir := range outdated {
		queue = append(queue, dir)
	}
	for len(queue) > 0 {
		dir := queue[0]
		queue = queue[1:]
		for importer := range importers[dir] {
			if !outdated[importer] {
				outdated[importer] = true
				queue = append(queue, importer)
			}
		}
	}
	return outdated
}

// interimManifest is what a build that fails leaves behind: the outdated files are
// missing from it, because their outputs can be from either version.
func interimManifest(previous, current manifest, outdated map[string]bool) manifest {
	m := manifest{Toolchain: current.Toolchain, Sources: make(map[string]string)}
	m.Outputs = append(m.Outputs, previous.Outputs...)
	for file, hash := range current.Sources {
		if !outdated[path.Dir(file)] {
			m.Sources[file] = hash
		} else if goFile, ok := strings.CutSuffix(file, ".dingo"); ok {
			m.Outputs = append(m.Outputs, goFile+".go")
		}
	}
	return m
}

// localImporters maps the directories of packages to directories that import them.
func (b *Builder) localImporters(m manifest) map[string]map[string]bool {
	collector := transpiler.ImportCollector{}
	module := b.getModuleName()
	importers := make(map[string]map[string]bool)
	for file := range m.Sources {
		src, err := os.ReadFile(filepath.Join(b.WorkspaceRoot, filepath.FromSlash(file)))
		if err != nil {
			continue
		}
		imports, err := collector.CollectImports(src)
		if err != nil {
			continue // reported by the transpilation step
		}
		for _, imp := range imports {
			dir, local := strings.CutPrefix(imp, module+"/")
			if imp == module {
				dir, local = ".", true
			}
			if !local {
				continue
			}
			if importers[dir] == nil {
				importers[dir] = make(map[string]bool)
			}
			importers[dir][path.Dir(file)] = true
		}
	}
	return importers
}

// removeStale removes the outputs of the previous build that the current one doesn't
// have, such as the code of a deleted or renamed file.
func (b *Builder) removeStale(previous, current manifest) error {
	keep := make(map[string]bool, len(current.Outputs))
	for _, file := range current.Outputs {
		keep[file] = true
	}
	for _, file := range previous.Outputs {
		local := filepath.FromSlash(file)
		if keep[file] || !filepath.IsLocal(local) {
			continue
		}
		if err := os.Remove(filepath.Join(b.ShadowDir, local)); err != nil && !os.IsNotExist(err) {
			return err
		}
		// Leave no empty directories behind; Remove fails if there is something else
		for dir := filepath.Dir(local); dir != "."; dir = filepath.Dir(dir) {
			if os.Remove(filepath.Join(b.ShadowDir, dir)) != nil {
				break
			}
		}
	}
	return nil
}

// relSlash converts a path in the workspace to the form used in the manifest.
func (b *Builder) relSlash(file string) string {
	rel, err := filepath.Rel(b.WorkspaceRoot, file)
	if err != nil {
		rel = file
	}
	return filepath.ToSlash(rel)
}

func hashFile(file string) (string, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}
