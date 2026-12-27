package transpiler

import (
	"strings"
	"testing"
)

func TestInferredTypesOfCurrentPackageAreNotQualified(t *testing.T) {
	const src = `package users

import "github.com/MadAppGang/dingo/pkg/dgo"

type User struct{ Name string }

func names(users []User) []string {
	return dgo.Map(users, |u| u.Name)
}
`
	out, err := PureASTTranspile([]byte(src), "test.dingo")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "func(u User) string") {
		t.Errorf("want func(u User) string in:\n%s", out)
	}
}
