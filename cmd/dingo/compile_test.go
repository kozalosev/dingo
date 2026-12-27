package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestParseCompileArgs_FlagValues(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		goArgs   []string
		packages []string
	}{
		{"separate value", []string{"-tags", "foo", "./cmd/app"}, []string{"-tags=foo", "./cmd/app"}, []string{"./cmd/app"}},
		{"joined value", []string{"-tags=foo", "./cmd/app"}, []string{"-tags=foo", "./cmd/app"}, []string{"./cmd/app"}},
		{"double dash", []string{"--ldflags", "-s -w", "."}, []string{"--ldflags=-s -w", "."}, []string{"."}},
		{"boolean flag", []string{"-race", "./..."}, []string{"-race", "./..."}, []string{"./..."}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts, err := parseCompileArgs(tt.args)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(opts.GoArgs, tt.goArgs) {
				t.Errorf("GoArgs = %q, want %q", opts.GoArgs, tt.goArgs)
			}
			if !reflect.DeepEqual(opts.PackagePaths, tt.packages) {
				t.Errorf("PackagePaths = %q, want %q", opts.PackagePaths, tt.packages)
			}
		})
	}

	if _, err := parseCompileArgs([]string{"-tags"}); err == nil {
		t.Error("expected an error for a flag without its value")
	}
}

func TestShadowPackagePath(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	// The working directory can differ from root by symlinks (macOS)
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	for input, want := range map[string]string{
		".":                               ".",
		"./...":                           "./...",
		"...":                             "./...",
		"./cmd/app":                       "./cmd/app",
		"./cmd/...":                       "./cmd/...",
		filepath.Join(root, "cmd", "app"): "./cmd/app",
	} {
		if got := shadowPackagePath(input, root); got != want {
			t.Errorf("shadowPackagePath(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestAbsOutputPath(t *testing.T) {
	root := t.TempDir()
	sep := string(filepath.Separator)

	if got, want := absOutputPath("bin/", root), filepath.Join(root, "bin")+sep; got != want {
		t.Errorf("directory: got %q, want %q", got, want)
	}
	if got, want := absOutputPath("bin/app", root), filepath.Join(root, "bin", "app"); got != want {
		t.Errorf("file: got %q, want %q", got, want)
	}
}

func TestResolveDingoFiles(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	if err := os.MkdirAll("cmd/app", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("cmd/app/main.dingo", []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	opts := &CompileOptions{PackagePaths: []string{"./..."}}
	if err := resolveDingoFiles(opts); err != nil {
		t.Fatal(err)
	}
	if len(opts.DingoFiles) != 1 {
		t.Errorf("DingoFiles = %q, want one file", opts.DingoFiles)
	}

	// No package in the root itself
	err := resolveDingoFiles(&CompileOptions{PackagePaths: []string{"."}})
	if err == nil || !strings.Contains(err.Error(), "./...") {
		t.Errorf("expected an error suggesting ./..., got %v", err)
	}

	if err := resolveDingoFiles(&CompileOptions{PackagePaths: []string{"./.../app"}}); err == nil {
		t.Error("expected an error for '...' in the middle of a pattern")
	}
}

func TestParseCompileArgs_ProgramArgs(t *testing.T) {
	opts, err := parseCompileArgs([]string{"-race", "main.dingo", "--", "--verbose", "in.txt", "x.dingo"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"--verbose", "in.txt", "x.dingo"}; !reflect.DeepEqual(opts.ProgramArgs, want) {
		t.Errorf("ProgramArgs = %q, want %q", opts.ProgramArgs, want)
	}
	if opts.Verbose || len(opts.PackagePaths) != 0 || len(opts.DingoFiles) != 1 {
		t.Errorf("program arguments were parsed as options: %+v", opts)
	}
}

func TestParseGoArgs_Test(t *testing.T) {
	opts, err := parseGoArgs([]string{"-run", "TestX", "-test.count", "1", "-v", "./a", "-args", "b", "-run"}, "test")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"-run=TestX", "-test.count=1", "-v", "./a"}; !reflect.DeepEqual(opts.GoArgs, want) {
		t.Errorf("GoArgs = %q, want %q", opts.GoArgs, want)
	}
	if want := []string{"-args", "b", "-run"}; !reflect.DeepEqual(opts.ProgramArgs, want) {
		t.Errorf("ProgramArgs = %q, want %q", opts.ProgramArgs, want)
	}
	if want := []string{"./a"}; !reflect.DeepEqual(opts.PackagePaths, want) {
		t.Errorf("PackagePaths = %q, want %q", opts.PackagePaths, want)
	}
}

func TestTestOutputFlags(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct{ goFlags, want, goFlagsAfter []string }{
		{[]string{"-v"}, nil, []string{"-v"}},
		{[]string{"-coverprofile=c.out"}, []string{"-outputdir=" + cwd}, []string{"-coverprofile=c.out"}},
		{[]string{"-trace=t", "-outputdir=x"}, nil, []string{"-trace=t", "-outputdir=" + filepath.Join(cwd, "x")}},
	} {
		got, err := testOutputFlags(&CompileOptions{}, tt.goFlags)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, tt.want) || !reflect.DeepEqual(tt.goFlags, tt.goFlagsAfter) {
			t.Errorf("got %q and %q, want %q and %q", got, tt.goFlags, tt.want, tt.goFlagsAfter)
		}
	}
}
