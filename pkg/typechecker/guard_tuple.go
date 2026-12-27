package typechecker

import (
	"go/ast"
	"go/token"
	"go/types"
)

// RewriteTupleGuards adapts guard statements to Go calls that return (T, error).
// Guards are generated for a Result before types are known:
//
//	tmp := strconv.Atoi(s)
//	if tmp.IsErr() {
//		err := tmp.Err
//		return err
//	}
//	n := tmp.Ok
//
// When the call has two results, this becomes:
//
//	tmp, tmpErr := strconv.Atoi(s)
//	if tmpErr != nil {
//		err := tmpErr
//		return err
//	}
//	n := tmp
//
// The original code never compiles for such calls, so nothing else can match.
// Returns true if the file was changed.
func RewriteTupleGuards(file *ast.File, info *types.Info) bool {
	changed := false
	ast.Inspect(file, func(n ast.Node) bool {
		var stmts []ast.Stmt
		switch block := n.(type) {
		case *ast.BlockStmt:
			stmts = block.List
		case *ast.CaseClause:
			stmts = block.Body
		case *ast.CommClause:
			stmts = block.Body
		}
		for i := 0; i+2 < len(stmts); i++ {
			if rewriteTupleGuard(stmts[i], stmts[i+1], stmts[i+2], info) {
				changed = true
			}
		}
		return true
	})
	return changed
}

func rewriteTupleGuard(call, check, binding ast.Stmt, info *types.Info) bool {
	assign, ok := call.(*ast.AssignStmt)
	if !ok || assign.Tok != token.DEFINE || len(assign.Lhs) != 1 || len(assign.Rhs) != 1 {
		return false
	}
	tmp, ok := assign.Lhs[0].(*ast.Ident)
	if !ok || !returnsValueAndError(info.Types[assign.Rhs[0]].Type) {
		return false
	}

	ifStmt, ok := check.(*ast.IfStmt)
	if !ok || ifStmt.Init != nil {
		return false
	}
	cond, ok := ifStmt.Cond.(*ast.CallExpr)
	if !ok || !isField(cond.Fun, tmp.Name, "IsErr") {
		return false
	}
	bind, ok := binding.(*ast.AssignStmt)
	if !ok || len(bind.Rhs) != 1 || !isField(bind.Rhs[0], tmp.Name, "Ok") {
		return false
	}

	errName := tmp.Name + "Err"
	assign.Lhs = append(assign.Lhs, &ast.Ident{NamePos: tmp.End(), Name: errName})
	ifStmt.Cond = &ast.BinaryExpr{
		X:     &ast.Ident{NamePos: cond.Pos(), Name: errName},
		OpPos: cond.Pos(),
		Op:    token.NEQ,
		Y:     &ast.Ident{NamePos: cond.Pos(), Name: "nil"},
	}
	if len(ifStmt.Body.List) > 0 {
		if first, ok := ifStmt.Body.List[0].(*ast.AssignStmt); ok && len(first.Rhs) == 1 && isField(first.Rhs[0], tmp.Name, "Err") {
			first.Rhs[0] = &ast.Ident{NamePos: first.Rhs[0].Pos(), Name: errName}
		}
	}
	bind.Rhs[0] = &ast.Ident{NamePos: bind.Rhs[0].Pos(), Name: tmp.Name}
	return true
}

func returnsValueAndError(t types.Type) bool {
	results, ok := t.(*types.Tuple)
	return ok && results.Len() == 2 && types.Identical(results.At(1).Type(), types.Universe.Lookup("error").Type())
}

// isField reports whether expr is `name.field`.
func isField(expr ast.Expr, name, field string) bool {
	sel, ok := expr.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != field {
		return false
	}
	ident, ok := sel.X.(*ast.Ident)
	return ok && ident.Name == name
}
