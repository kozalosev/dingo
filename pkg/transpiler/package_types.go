package transpiler

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/build"
	goparser "go/parser"
	"go/scanner"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/mod/modfile"

	dingoast "github.com/MadAppGang/dingo/pkg/ast"
	"github.com/MadAppGang/dingo/pkg/codegen"
)

// PackageTypes resolves the types that a .dingo file gets from other files: the
// rest of its package, other packages of the module and external packages.
//
// The packages of the module are read from their sources, .dingo files included:
// declarations are valid Go after TransformSource, and function bodies aren't
// needed. It makes the result independent of the order in which files are
// transpiled. External packages are read from the export data of the go command.
//
// The loaded packages are cached, so an instance must not outlive a build.
type PackageTypes struct {
	loadDir string   // directory for the go command
	imports []string // packages to look up with the first external import

	mu       sync.Mutex
	fset     *token.FileSet
	packages map[string]*types.Package // nil while a package is being loaded
	external types.Importer
	modules  map[string]moduleInfo // directory -> module
}

type moduleInfo struct {
	path, root string
}

// NewPackageTypes creates a resolver. loadDir is a directory of the module that
// can load the external packages; imports lists all packages that are going to be
// imported, so that one go command can look them all up.
func NewPackageTypes(loadDir string, imports []string) *PackageTypes {
	return &PackageTypes{
		loadDir:  loadDir,
		imports:  imports,
		fset:     token.NewFileSet(),
		packages: make(map[string]*types.Package),
		modules:  make(map[string]moduleInfo),
	}
}

// importerFor returns the importer for the files of a directory.
func (p *PackageTypes) importerFor(dir string) types.Importer {
	return packageImporter{types: p, module: p.moduleOf(dir)}
}

type packageImporter struct {
	types  *PackageTypes
	module moduleInfo
}

func (i packageImporter) Import(path string) (*types.Package, error) {
	i.types.mu.Lock()
	defer i.types.mu.Unlock()
	return i.types.load(path, i.module)
}

// lockedImporter is used while the mutex is already held.
type lockedImporter packageImporter

func (i lockedImporter) Import(path string) (*types.Package, error) {
	return i.types.load(path, i.module)
}

func (p *PackageTypes) load(path string, module moduleInfo) (*types.Package, error) {
	if path == "unsafe" {
		return types.Unsafe, nil
	}
	if pkg, ok := p.packages[path]; ok {
		if pkg == nil {
			return nil, fmt.Errorf("package %s can't be loaded", path)
		}
		return pkg, nil
	}
	p.packages[path] = nil // import cycles and failures

	pkg, err := p.loadLocal(path, module)
	if pkg == nil && err == nil {
		pkg, err = p.loadExternal(path)
	}
	if err != nil {
		return nil, err
	}
	p.packages[path] = pkg
	return pkg, nil
}

// loadLocal loads a package of the module. Returns nil for other packages.
func (p *PackageTypes) loadLocal(path string, module moduleInfo) (*types.Package, error) {
	if module.path == "" || (path != module.path && !strings.HasPrefix(path, module.path+"/")) {
		return nil, nil
	}
	dir := filepath.Join(module.root, filepath.FromSlash(strings.TrimPrefix(path, module.path)))

	files := parseDeclarations(p.fset, dir, "", "", false)
	if len(files) == 0 {
		return nil, nil // e.g. a nested module
	}
	config := types.Config{
		Importer:         lockedImporter{types: p, module: module},
		IgnoreFuncBodies: true,
		FakeImportC:      true,
		Error:            func(error) {}, // partial information is enough
	}
	pkg, _ := config.Check(path, p.fset, files, nil)
	return pkg, nil
}

func (p *PackageTypes) loadExternal(path string) (*types.Package, error) {
	if p.external == nil {
		patterns := p.imports
		if len(patterns) == 0 {
			patterns = []string{path}
		}
		if imp, err := codegen.NewGCExportImporter(p.fset, p.loadDir, patterns...); err == nil {
			p.external = imp
		}
	}
	if p.external != nil {
		if pkg, err := p.external.Import(path); err == nil {
			return pkg, nil
		}
	}

	// Imported by another file or added by the transpiler
	imp, err := codegen.NewGCExportImporter(p.fset, p.loadDir, path)
	if err != nil {
		return nil, err
	}
	return imp.Import(path)
}

// moduleOf finds the module of a directory.
func (p *PackageTypes) moduleOf(dir string) moduleInfo {
	p.mu.Lock()
	defer p.mu.Unlock()

	if module, ok := p.modules[dir]; ok {
		return module
	}
	var module moduleInfo
	for root := dir; ; root = filepath.Dir(root) {
		if data, err := os.ReadFile(filepath.Join(root, "go.mod")); err == nil {
			module = moduleInfo{path: modfile.ModulePath(data), root: root}
			break
		}
		if filepath.Dir(root) == root {
			break
		}
	}
	p.modules[dir] = module
	return module
}

// siblings parses the declarations of the other files of a package. A file that
// redeclares something of the given one isn't really a part of the package, e.g.
// when a directory contains several independent programs.
func (p *PackageTypes) siblings(fset *token.FileSet, filename string, file *ast.File) []*ast.File {
	declared := make(map[string]bool)
	for _, name := range declaredNames(file) {
		declared[name] = true
	}

	withTests := strings.HasSuffix(strings.TrimSuffix(filename, filepath.Ext(filename)), "_test")
	var result []*ast.File
	for _, sibling := range parseDeclarations(fset, filepath.Dir(filename), filepath.Base(filename), file.Name.Name, withTests) {
		conflict := false
		for _, name := range declaredNames(sibling) {
			conflict = conflict || declared[name]
		}
		if !conflict {
			result = append(result, sibling)
		}
	}
	return result
}

// declaredNames returns the package-level names of a file.
func declaredNames(file *ast.File) []string {
	var names []string
	add := func(name string) {
		if name != "_" && name != "init" {
			names = append(names, name)
		}
	}
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil {
				add(d.Name.Name)
			}
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					add(s.Name.Name)
				case *ast.ValueSpec:
					for _, name := range s.Names {
						add(name.Name)
					}
				}
			}
		}
	}
	return names
}

// parseDeclarations parses the declarations of the .dingo and .go files of a
// directory. An empty pkgName takes the package of the first file.
func parseDeclarations(fset *token.FileSet, dir, except, pkgName string, withTests bool) []*ast.File {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}

	var files []*ast.File
	for _, entry := range entries {
		name := entry.Name()
		ext := filepath.Ext(name)
		base := strings.TrimSuffix(name, ext)
		if name == except || entry.IsDir() || (ext != ".dingo" && ext != ".go") {
			continue
		}
		if strings.HasSuffix(base, "_test") && !withTests {
			continue
		}
		if ext == ".go" {
			if base+".dingo" == except {
				continue
			}
			if _, err := os.Stat(filepath.Join(dir, base+".dingo")); err == nil {
				continue // generated from the .dingo file
			}
			if match, err := build.Default.MatchFile(dir, name); err != nil || !match {
				continue
			}
		}

		path := filepath.Join(dir, name)
		src, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if ext == ".dingo" {
			if src, err = dingoast.TransformSource(src, path); err != nil {
				continue
			}
		}
		file, _ := goparser.ParseFile(fset, path, dropFunctionBodies(src), goparser.SkipObjectResolution)
		if file == nil || file.Name == nil || file.Name.Name == "" {
			continue
		}
		if pkgName == "" {
			pkgName = file.Name.Name
		}
		if file.Name.Name == pkgName {
			files = append(files, file)
		}
	}
	return files
}

// dropFunctionBodies replaces the bodies of the functions with {}: they can
// contain Dingo syntax that isn't transformed yet.
func dropFunctionBodies(src []byte) []byte {
	fset := token.NewFileSet()
	file := fset.AddFile("", fset.Base(), len(src))
	var s scanner.Scanner
	s.Init(file, src, func(token.Position, string) {}, 0)

	var (
		out       bytes.Buffer
		copied    int
		signature bool // after func, before the body
		types     int  // depth of interface{...} and struct{...} in a signature
		body      int  // depth of the body
		nested    int  // depth of the parentheses in a signature
		last      token.Token
	)
	for {
		pos, tok, _ := s.Scan()
		if tok == token.EOF {
			break
		}
		offset := file.Offset(pos)

		switch {
		case body > 0:
			if tok == token.LBRACE {
				body++
			} else if tok == token.RBRACE {
				if body--; body == 0 {
					copied = offset
				}
			}
		case tok == token.FUNC && !signature:
			signature, nested = true, 0
		case signature:
			switch tok {
			case token.LPAREN, token.LBRACK:
				nested++
			case token.RPAREN, token.RBRACK:
				if nested--; nested < 0 {
					signature = false // func type in a list
				}
			case token.LBRACE:
				if types > 0 || last == token.INTERFACE || last == token.STRUCT {
					types++
				} else {
					signature, body = false, 1
					out.Write(src[copied : offset+1])
				}
			case token.RBRACE:
				if types > 0 {
					types--
				} else {
					signature = false // func type at the end of a struct
				}
			case token.SEMICOLON, token.COMMA, token.ASSIGN:
				if nested == 0 && types == 0 {
					signature = false
				}
			}
		}
		last = tok
	}
	if body == 0 {
		out.Write(src[copied:])
	}
	return out.Bytes()
}

// importPaths returns the imports of a file.
func importPaths(file *ast.File) []string {
	var paths []string
	for _, spec := range file.Imports {
		if path, err := strconv.Unquote(spec.Path.Value); err == nil {
			paths = append(paths, path)
		}
	}
	return paths
}
