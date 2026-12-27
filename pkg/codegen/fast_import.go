package codegen

import (
	"go/token"
	"go/types"

	"github.com/MadAppGang/dingo/pkg/typechecker"
)

func init() {
	typechecker.FastImport = func(fset *token.FileSet, pkgPath string) (*types.Package, error) {
		imp, err := NewGCExportImporter(fset, ".", pkgPath)
		if err != nil {
			return nil, err
		}
		return imp.Import(pkgPath)
	}
}
