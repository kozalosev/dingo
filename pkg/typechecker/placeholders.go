package typechecker

import (
	"go/ast"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/ast/astutil"
)

// Code generators don't know types, so they leave placeholders in the generated
// code. ResolvePlaceholders replaces them once the code is type-checked.
const (
	// InferredType stands for the common type of the values that are returned from
	// a function literal or assigned to a variable:
	//
	//	func() InferredType { if ok { return a }; return b }()
	//	var x InferredType
	//	if ok { x = a } else { x = b }
	InferredType = "__dingoInferred__"

	// HasValue(x) reports whether x has a value that should be used instead of the
	// default one, and ValueOf(x, def) returns it. Depending on the types, these are
	// x != nil and *x, x != nil and x, or x.IsSome() and x.MustSome().
	HasValue = "__dingoHasValue__"
	ValueOf  = "__dingoValueOf__"

	// HasField is HasValue for x that may also be of a type that always has a
	// value: a field after ?. such as c?.Name.
	HasField = "__dingoHasField__"
)

// HasPlaceholders reports whether there is something to resolve in the file.
func HasPlaceholders(file *ast.File) bool {
	found := false
	ast.Inspect(file, func(n ast.Node) bool {
		if ident, ok := n.(*ast.Ident); ok {
			switch ident.Name {
			case InferredType, HasValue, ValueOf, HasField:
				found = true
			}
		}
		return !found
	})
	return found
}

// ResolvePlaceholders replaces the placeholders whose types are known. As they can
// depend on each other, call it again after a new type check while it returns true.
// If final is set, the rest are replaced as well: unknown types become any.
func ResolvePlaceholders(fset *token.FileSet, file *ast.File, checker *Checker, final bool) bool {
	r := &placeholderResolver{
		fset:    fset,
		file:    file,
		info:    checker.Info(),
		pkg:     checker.pkg,
		final:   final,
		parents: make(map[ast.Node]ast.Node),
		values:  make(map[ast.Expr][]ast.Expr),
	}
	return r.resolve()
}

type placeholderResolver struct {
	fset    *token.FileSet
	file    *ast.File
	info    *types.Info
	pkg     *types.Package
	final   bool
	parents map[ast.Node]ast.Node
	values  map[ast.Expr][]ast.Expr // InferredType -> values of this type
	changed bool
}

func (r *placeholderResolver) resolve() bool {
	var stack []ast.Node
	var inferred []*ast.Ident
	ast.Inspect(r.file, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		if len(stack) > 0 {
			r.parents[n] = stack[len(stack)-1]
		}
		stack = append(stack, n)
		if ident, ok := n.(*ast.Ident); ok && ident.Name == InferredType {
			inferred = append(inferred, ident)
		}
		return true
	})
	for _, ident := range inferred {
		r.values[ident] = r.findValues(ident)
	}

	// Find all types before the code is changed: new nodes have no type information
	resolved := make(map[*ast.Ident]types.Type)
	for _, ident := range inferred {
		if t := r.placeholderType(ident); t != nil {
			resolved[ident] = t
		}
	}
	for ident, t := range resolved {
		r.replaceType(ident, t)
	}
	r.replaceCalls()
	return r.changed
}

// findValues returns the expressions that define the type of a placeholder.
func (r *placeholderResolver) findValues(ident *ast.Ident) []ast.Expr {
	var values []ast.Expr

	if spec, ok := r.parents[ident].(*ast.ValueSpec); ok { // var x InferredType
		decl := r.parents[r.parents[spec]] // ValueSpec -> GenDecl -> DeclStmt
		stmts := stmtList(r.parents[decl])
		for i, stmt := range stmts {
			if stmt != decl {
				continue
			}
			for _, next := range stmts[i+1:] {
				inspectOwn(next, func(n ast.Node) {
					if assign, ok := n.(*ast.AssignStmt); ok && assign.Tok == token.ASSIGN && len(assign.Lhs) == 1 && len(assign.Rhs) == 1 {
						if lhs, ok := assign.Lhs[0].(*ast.Ident); ok && lhs.Name == spec.Names[0].Name {
							values = append(values, assign.Rhs[0])
						}
					}
				})
				switch next.(type) {
				case *ast.IfStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt:
					return values
				}
			}
		}
		return values
	}

	if lit := r.enclosingLit(ident); lit != nil {
		inspectOwn(lit.Body, func(n ast.Node) {
			if ret, ok := n.(*ast.ReturnStmt); ok && len(ret.Results) == 1 {
				values = append(values, ret.Results[0])
			}
		})
	}
	return values
}

// enclosingLit returns the function literal that has ident as its result type.
func (r *placeholderResolver) enclosingLit(ident *ast.Ident) *ast.FuncLit {
	var n ast.Node = ident
	for i := 0; i < 4; i++ { // Ident -> Field -> FieldList -> FuncType -> FuncLit
		n = r.parents[n]
	}
	lit, _ := n.(*ast.FuncLit)
	return lit
}

// inspectOwn visits the nodes of a function, but not of function literals in it.
func inspectOwn(root ast.Node, visit func(ast.Node)) {
	ast.Inspect(root, func(n ast.Node) bool {
		if _, ok := n.(*ast.FuncLit); ok && n != root {
			return false
		}
		if n != nil {
			visit(n)
		}
		return true
	})
}

func stmtList(n ast.Node) []ast.Stmt {
	switch block := n.(type) {
	case *ast.BlockStmt:
		return block.List
	case *ast.CaseClause:
		return block.Body
	case *ast.CommClause:
		return block.Body
	}
	return nil
}

// placeholderType returns the type for a placeholder, or nil if it's unknown yet.
func (r *placeholderResolver) placeholderType(ident *ast.Ident) types.Type {
	t, known := r.commonType(r.values[ident])
	if !known && !r.final {
		return nil
	}

	untyped := isUntyped(t)
	if t == nil || untyped {
		expected, known := r.expectedType(ident)
		if !known && !r.final {
			return nil
		}
		if expected != nil && (!untyped || !types.IsInterface(expected)) {
			t = expected
		}
	}
	if t == nil || t == types.Typ[types.UntypedNil] || !r.canBeNamed(t) {
		return types.Universe.Lookup("any").Type()
	}
	return types.Default(t)
}

// commonType returns the type that all values can have. It is untyped if all of
// them are untyped constants, and nil if there is no such type. known is false if
// the type of a value is unknown.
func (r *placeholderResolver) commonType(values []ast.Expr) (common types.Type, known bool) {
	known = len(values) > 0
	mismatch := false
	for _, value := range values {
		t := r.typeOf(value)
		switch {
		case t == nil:
			known = false
		case common == nil || types.Identical(common, t):
			common = t
		case isUntyped(common) && isUntyped(t):
			if isNumeric(common) && isNumeric(t) {
				if t.(*types.Basic).Kind() > common.(*types.Basic).Kind() {
					common = t
				}
			} else {
				mismatch = true
			}
		case !isUntyped(t) && assignable(common, t):
			common = t
		case !isUntyped(common) && assignable(t, common):
		default:
			mismatch = true
		}
	}
	if mismatch {
		return nil, known
	}
	return common, known
}

// assignable is types.AssignableTo, except that nil and its type mismatch are left
// for the Go compiler, whose message is better than an unexpected any.
func assignable(from, to types.Type) bool {
	return types.AssignableTo(from, to) || from == types.Typ[types.UntypedNil]
}

func isUntyped(t types.Type) bool {
	basic, ok := t.(*types.Basic)
	return ok && basic.Info()&types.IsUntyped != 0
}

func isNumeric(t types.Type) bool {
	basic, ok := t.(*types.Basic)
	return ok && basic.Info()&types.IsNumeric != 0
}

// typeOf returns the type of an expression that can contain placeholders, or nil.
func (r *placeholderResolver) typeOf(expr ast.Expr) types.Type {
	expr = ast.Unparen(expr)
	if call, ok := expr.(*ast.CallExpr); ok {
		switch fun := ast.Unparen(call.Fun).(type) {
		case *ast.Ident:
			if fun.Name == ValueOf && len(call.Args) == 2 {
				_, t := r.valueKind(call)
				return t
			}
		case *ast.FuncLit:
			if ident := inferredResult(fun); ident != nil {
				if t, known := r.commonType(r.values[ident]); known {
					return t
				}
				return nil
			}
		}
	}
	if tv, ok := r.info.Types[expr]; ok && isUsableInferenceType(tv.Type) {
		if _, isTuple := tv.Type.(*types.Tuple); !isTuple {
			return tv.Type
		}
	}
	if ident, ok := expr.(*ast.Ident); ok {
		if obj := r.info.ObjectOf(ident); obj != nil && isUsableInferenceType(obj.Type()) {
			return obj.Type()
		}
	}
	return nil
}

func inferredResult(lit *ast.FuncLit) *ast.Ident {
	if results := lit.Type.Results; results != nil && len(results.List) == 1 {
		if ident, ok := results.List[0].Type.(*ast.Ident); ok && ident.Name == InferredType {
			return ident
		}
	}
	return nil
}

// expectedType returns the type that the context requires from a function literal
// call, or nil if there is no requirement. known is false if it's unknown yet.
func (r *placeholderResolver) expectedType(ident *ast.Ident) (expected types.Type, known bool) {
	lit := r.enclosingLit(ident)
	if lit == nil {
		return nil, true
	}
	expr, ok := r.parents[lit].(ast.Expr) // the call
	if !ok {
		return nil, true
	}
	for {
		paren, ok := r.parents[expr].(*ast.ParenExpr)
		if !ok {
			break
		}
		expr = paren
	}

	var t types.Type
	switch parent := r.parents[expr].(type) {
	case *ast.ReturnStmt:
		for n := r.parents[ast.Node(parent)]; n != nil; n = r.parents[n] {
			var results *ast.FieldList
			switch fn := n.(type) {
			case *ast.FuncLit:
				if inferredResult(fn) != nil {
					return nil, false // the outer one goes first
				}
				results = fn.Type.Results
			case *ast.FuncDecl:
				results = fn.Type.Results
			default:
				continue
			}
			t = r.resultType(results, indexOf(parent.Results, expr))
			break
		}
	case *ast.AssignStmt:
		if i := indexOf(parent.Rhs, expr); parent.Tok != token.DEFINE && i >= 0 && i < len(parent.Lhs) {
			t = r.typeOf(parent.Lhs[i])
		}
	case *ast.ValueSpec:
		if parent.Type != nil {
			t = r.info.TypeOf(parent.Type)
		}
	case *ast.BinaryExpr:
		if parent.Op != token.SHL && parent.Op != token.SHR {
			other := parent.X
			if other == expr {
				other = parent.Y
			}
			if t = r.typeOf(other); isUntyped(t) {
				t = nil
			}
		}
	case *ast.CallExpr:
		if i := indexOf(parent.Args, expr); i >= 0 {
			t = r.parameterType(parent, i)
		}
	case *ast.KeyValueExpr:
		if composite, ok := r.parents[parent].(*ast.CompositeLit); ok && parent.Value == expr {
			t = r.elementType(composite, parent.Key)
		}
	case *ast.CompositeLit:
		t = r.elementType(parent, nil)
	}
	if !isUsableInferenceType(t) {
		return nil, true
	}
	return t, true
}

func indexOf(exprs []ast.Expr, expr ast.Expr) int {
	for i, e := range exprs {
		if e == expr {
			return i
		}
	}
	return -1
}

func (r *placeholderResolver) resultType(results *ast.FieldList, index int) types.Type {
	if results == nil || index < 0 {
		return nil
	}
	for _, field := range results.List {
		index -= max(len(field.Names), 1)
		if index < 0 {
			return r.info.TypeOf(field.Type)
		}
	}
	return nil
}

func (r *placeholderResolver) parameterType(call *ast.CallExpr, index int) types.Type {
	tv, ok := r.info.Types[call.Fun]
	if !ok {
		return nil
	}
	if tv.IsType() { // conversion
		return nil
	}
	sig, ok := tv.Type.(*types.Signature)
	if !ok || sig.TypeParams().Len() > 0 {
		return nil
	}
	params := sig.Params()
	if sig.Variadic() && index >= params.Len()-1 {
		if slice, ok := params.At(params.Len() - 1).Type().(*types.Slice); ok && !call.Ellipsis.IsValid() {
			return slice.Elem()
		}
		return nil
	}
	if index >= params.Len() {
		return nil
	}
	return params.At(index).Type()
}

func (r *placeholderResolver) elementType(lit *ast.CompositeLit, key ast.Expr) types.Type {
	t := r.typeOf(lit)
	if t == nil {
		return nil
	}
	switch t := t.Underlying().(type) {
	case *types.Slice:
		return t.Elem()
	case *types.Array:
		return t.Elem()
	case *types.Map:
		return t.Elem()
	case *types.Struct:
		if name, ok := key.(*ast.Ident); ok {
			for i := 0; i < t.NumFields(); i++ {
				if t.Field(i).Name() == name.Name {
					return t.Field(i).Type()
				}
			}
		}
	}
	return nil
}

// canBeNamed reports whether the type can be written in the file.
func (r *placeholderResolver) canBeNamed(t types.Type) bool {
	ok := true
	walkTypeNames(t, func(name *types.TypeName) {
		if name.Pkg() != nil && name.Pkg() != r.pkg && !name.Exported() {
			ok = false
		}
	})
	return ok
}

// walkTypeNames visits the names in the notation of a type.
func walkTypeNames(t types.Type, visit func(*types.TypeName)) {
	walkArgs := func(args *types.TypeList) {
		for i := 0; i < args.Len(); i++ {
			walkTypeNames(args.At(i), visit)
		}
	}
	switch t := t.(type) {
	case *types.Named:
		visit(t.Obj())
		walkArgs(t.TypeArgs())
	case *types.Alias:
		visit(t.Obj())
		walkArgs(t.TypeArgs())
	case *types.Pointer:
		walkTypeNames(t.Elem(), visit)
	case *types.Slice:
		walkTypeNames(t.Elem(), visit)
	case *types.Array:
		walkTypeNames(t.Elem(), visit)
	case *types.Chan:
		walkTypeNames(t.Elem(), visit)
	case *types.Map:
		walkTypeNames(t.Key(), visit)
		walkTypeNames(t.Elem(), visit)
	case *types.Signature:
		for _, tuple := range []*types.Tuple{t.Params(), t.Results()} {
			for i := 0; i < tuple.Len(); i++ {
				walkTypeNames(tuple.At(i).Type(), visit)
			}
		}
	case *types.Struct:
		for i := 0; i < t.NumFields(); i++ {
			walkTypeNames(t.Field(i).Type(), visit)
		}
	}
}

func (r *placeholderResolver) replaceType(ident *ast.Ident, t types.Type) {
	inf := &LambdaTypeInferrer{fset: r.fset, file: r.file, info: r.info}
	expr := inf.typeToExpr(t)
	if named, ok := t.(*types.TypeParam); ok {
		expr = &ast.Ident{Name: named.Obj().Name()}
	}
	if expr == nil || t == types.Universe.Lookup("any").Type() {
		expr = &ast.Ident{Name: "any"}
	}
	walkTypeNames(t, func(name *types.TypeName) {
		if pkg := name.Pkg(); pkg != nil && pkg != r.pkg {
			astutil.AddImport(r.fset, r.file, pkg.Path())
		}
	})

	switch parent := r.parents[ident].(type) {
	case *ast.ValueSpec:
		parent.Type = expr
	case *ast.Field:
		parent.Type = expr
	}
	r.changed = true
}

// How a value of the left operand of ?? is checked and used.
type valueKind int

const (
	unknownValue valueKind = iota
	plainValue             // always there
	nilableValue           // x != nil, x
	pointerValue           // x != nil, *x
	someValue              // x.IsSome(), x.MustSome()
	someItself             // x.IsSome(), x
	okValue                // x.IsOk(), x.MustOk()
	okItself               // x.IsOk(), x
)

// valueKind returns the kind and the type of the value for a call of HasValue(x),
// HasField(x) or ValueOf(x, def).
func (r *placeholderResolver) valueKind(call *ast.CallExpr) (valueKind, types.Type) {
	x := r.typeOf(call.Args[0])
	var def types.Type
	if len(call.Args) == 2 {
		if def = r.typeOf(call.Args[1]); def == nil && !r.final {
			return unknownValue, nil
		}
	}
	if x == nil {
		if !r.final {
			return unknownValue, nil
		}
		if _, ok := def.(*types.Basic); ok && def != types.Typ[types.UntypedNil] {
			return pointerValue, def // nil isn't a string or a number
		}
		return nilableValue, nil
	}

	// The default value can also be of the type of x: p1 ?? p2
	choose := func(elem types.Type, value, itself valueKind) (valueKind, types.Type) {
		if def != nil && types.AssignableTo(def, x) && !types.AssignableTo(def, elem) {
			return itself, x
		}
		return value, elem
	}
	if named, ok := types.Unalias(x).(*types.Named); ok && isDgoType(named) {
		switch named.Obj().Name() {
		case "Option":
			return choose(named.TypeArgs().At(0), someValue, someItself)
		case "Result":
			return choose(named.TypeArgs().At(0), okValue, okItself)
		}
	}
	switch t := x.Underlying().(type) {
	case *types.Pointer:
		return choose(t.Elem(), pointerValue, nilableValue)
	case *types.Slice, *types.Map, *types.Chan, *types.Signature, *types.Interface:
		return nilableValue, x
	}
	return plainValue, x
}

func isDgoType(named *types.Named) bool {
	pkg := named.Obj().Pkg()
	return pkg != nil && pkg.Name() == "dgo" && named.TypeArgs().Len() > 0
}

// replaceCalls replaces HasValue, HasField and ValueOf.
func (r *placeholderResolver) replaceCalls() {
	always := make(map[ast.Node]bool) // conditions that are always true

	astutil.Apply(r.file, nil, func(c *astutil.Cursor) bool {
		switch n := c.Node().(type) {
		case *ast.CallExpr:
			fun, ok := n.Fun.(*ast.Ident)
			if !ok || (fun.Name != HasValue && fun.Name != HasField && fun.Name != ValueOf) {
				return true
			}
			kind, _ := r.valueKind(n)
			if kind == unknownValue {
				return true
			}
			r.changed = true
			if fun.Name == ValueOf {
				c.Replace(kind.value(n.Args[0]))
				return true
			}
			if kind == plainValue && fun.Name == HasField {
				yes := &ast.Ident{NamePos: n.Pos(), Name: "true"}
				always[yes] = true
				c.Replace(yes)
				return true
			}
			c.Replace(kind.check(n.Args[0]))

		case *ast.BinaryExpr:
			if n.Op == token.LAND && always[n.Y] {
				c.Replace(n.X)
			}

		case *ast.BlockStmt:
			// if v := x; true { return v }; return def -> return x
			for i, stmt := range n.List {
				if ifStmt, ok := stmt.(*ast.IfStmt); ok && always[ifStmt.Cond] && ifStmt.Init != nil {
					n.List = append(n.List[:i:i], &ast.ReturnStmt{
						Return:  ifStmt.Pos(),
						Results: ifStmt.Init.(*ast.AssignStmt).Rhs,
					})
					break
				}
			}
		}
		return true
	})
}

func (k valueKind) check(x ast.Expr) ast.Expr {
	switch k {
	case someValue, someItself:
		return callMethod(x, "IsSome")
	case okValue, okItself:
		return callMethod(x, "IsOk")
	}
	return &ast.BinaryExpr{X: x, OpPos: x.End(), Op: token.NEQ, Y: &ast.Ident{NamePos: x.End(), Name: "nil"}}
}

func (k valueKind) value(x ast.Expr) ast.Expr {
	switch k {
	case pointerValue:
		return &ast.StarExpr{Star: x.Pos(), X: x}
	case someValue:
		return callMethod(x, "MustSome")
	case okValue:
		return callMethod(x, "MustOk")
	}
	return x
}

func callMethod(x ast.Expr, name string) ast.Expr {
	return &ast.CallExpr{
		Fun:    &ast.SelectorExpr{X: x, Sel: &ast.Ident{NamePos: x.End(), Name: name}},
		Lparen: x.End(),
		Rparen: x.End(),
	}
}
