package transpiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestTypesFromOtherDingoFiles(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"go.mod": "module example.com/app\n\ngo 1.24\n",
		"domain/user.dingo": `package domain

import "strconv"

type UserID int64

type User struct {
	ID   UserID
	Name string
}

enum Status { Active, Banned { reason: string } }

func Load(s string) ([]User, error) {
	id := strconv.Atoi(s) ? "parsing"
	return []User{{ID: UserID(id)}}, nil
}

func All() []User { return nil }
`,
		"app/repo.dingo": `package app

import "example.com/app/domain"

type Row struct{ Owner domain.User }

func rows() []Row { return nil }
`,
		"app/other.dingo": "package app\n\nfunc owners() int { return 1 }\n",
		"app/main.dingo": `package app

import (
	"example.com/app/domain"

	"github.com/MadAppGang/dingo/pkg/dgo"
)

func ids() []domain.UserID {
	return dgo.Map(domain.All(), |u| u.ID)
}

func owners() []string {
	return dgo.Map(rows(), |r| r.Owner.Name)
}
`,
	})

	path := filepath.Join(dir, "app", "main.dingo")
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	out, err := PureASTTranspile(src, path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"func(u domain.User) domain.UserID", "func(r Row) string"} {
		if !strings.Contains(string(out), want) {
			t.Errorf("missing %s in:\n%s", want, out)
		}
	}
}

func TestDropFunctionBodies(t *testing.T) {
	const src = `package p

type Handler func(v interface{}) error

type S struct {
	f func() int
	g func(func() bool)
}

func (s S) M(v interface{ X() }, w struct{ a int }) (n int, err error) {
	x := g()?
	if x { return match y { A => 1 } }
}

var v = func() int { return a ?? b }()

func last[T any]() {}

const c = 1
`
	const want = `package p

type Handler func(v interface{}) error

type S struct {
	f func() int
	g func(func() bool)
}

func (s S) M(v interface{ X() }, w struct{ a int }) (n int, err error) {}

var v = func() int {}()

func last[T any]() {}

const c = 1
`
	if got := string(dropFunctionBodies([]byte(src))); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}
