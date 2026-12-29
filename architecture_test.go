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

var allowedImports = map[string][]string{
	"message":    {},
	"policy":     {},
	"agent":      {"message", "policy"},
	"sandbox":    {},
	"memory":     {},
	"skill":      {},
	"tool":       {"agent", "memory", "policy", "sandbox", "skill"},
	"openrouter": {"agent", "message"},
	"config":     {"policy"},
	"prompt":     {"message"},
	"session":    {"message"},
	"explore":    {"agent", "message", "policy", "prompt"},
	"cli":        {"agent", "message", "policy", "prompt"},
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

func TestExternalTypesStayPrivate(t *testing.T) {
	checkExportedTypes(t, "openrouter", "Client")
	checkExportedTypes(t, "sandbox", "Config", "Limits", "Result", "Sandbox")
}

func checkExportedTypes(t *testing.T, pkg string, public ...string) {
	t.Helper()
	for _, f := range parse(t, pkg) {
		for _, decl := range f.Decls {
			g, ok := decl.(*ast.GenDecl)
			if !ok || g.Tok != token.TYPE {
				continue
			}
			for _, s := range g.Specs {
				if name := s.(*ast.TypeSpec).Name.Name; ast.IsExported(name) && !slices.Contains(public, name) {
					t.Errorf("%s exports type %s", pkg, name)
				}
			}
		}
	}
}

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
