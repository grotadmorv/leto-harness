package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const internalPath = "github.com/grotadmorv/leto-harness/internal/"

// allowedImports is the dependency rule: imports only point towards the domain.
var allowedImports = map[string][]string{
	"message":    {},
	"agent":      {"message"},
	"openrouter": {"agent", "message"},
	"cli":        {"agent", "message"},
}

func TestDependencyRule(t *testing.T) {
	dirs, err := os.ReadDir("internal")
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range dirs {
		allowed, known := allowedImports[d.Name()]
		if !known {
			t.Errorf("package %s has no entry in allowedImports", d.Name())
			continue
		}
		for _, f := range parse(t, d.Name()) {
			for _, imp := range f.Imports {
				dep, ours := strings.CutPrefix(strings.Trim(imp.Path.Value, `"`), internalPath)
				if ours && !slices.Contains(allowed, dep) {
					t.Errorf("%s must not import %s", d.Name(), dep)
				}
			}
		}
	}
}

// The anti-corruption layer only holds if the provider's types stay private.
func TestOpenRouterTypesStayPrivate(t *testing.T) {
	for _, f := range parse(t, "openrouter") {
		for _, decl := range f.Decls {
			g, ok := decl.(*ast.GenDecl)
			if !ok || g.Tok != token.TYPE {
				continue
			}
			for _, s := range g.Specs {
				if name := s.(*ast.TypeSpec).Name.Name; ast.IsExported(name) && name != "Client" {
					t.Errorf("openrouter exports type %s", name)
				}
			}
		}
	}
}

// parse returns the non-test files of an internal package.
func parse(t *testing.T, pkg string) []*ast.File {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join("internal", pkg, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	var files []*ast.File
	for _, p := range paths {
		if strings.HasSuffix(p, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), p, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	return files
}
