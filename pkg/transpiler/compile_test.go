package transpiler

import (
	"go/ast"
	goparser "go/parser"
	"go/token"
	"go/types"
	"testing"
)

// transpileAndCheck returns the Go code and fails if it doesn't compile.
func transpileAndCheck(t *testing.T, src string) string {
	t.Helper()
	out, err := PureASTTranspile([]byte(src), "test.dingo")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	file, err := goparser.ParseFile(fset, "test.go", out, 0)
	if err != nil {
		t.Fatalf("%v in:\n%s", err, out)
	}
	config := types.Config{Importer: NewPackageTypes(".", importPaths(file)).importerFor(".")}
	if _, err := config.Check("main", fset, []*ast.File{file}, nil); err != nil {
		t.Fatalf("%v in:\n%s", err, out)
	}
	return string(out)
}

const inferredTypesHeader = `package main

import (
	"io"
	"os"
	"strings"

	"github.com/MadAppGang/dingo/pkg/dgo"
)

type DB struct {
	Host string
	Port *int
	User dgo.Option[string]
}
type Config struct {
	Name string
	Nick *string
	DB   *DB
	Tags []string
}

func (c *Config) Get() string            { return c.Name }
func (c *Config) Next() *Config          { return nil }
func load() dgo.Result[int, error]       { return dgo.Ok[int, error](1) }
func use(id int64, r io.Reader, xs ...any) {}

var _ = strings.ToUpper
var _ = os.Stdin

func f(ok bool, c, c2 *Config, xs []string, m map[string]int) {
	`
