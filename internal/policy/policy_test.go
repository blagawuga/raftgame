// Package policy holds source-level guarantees as tests.
package policy

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestForbiddenImports is the zero-telemetry guard rail: the only package
// allowed to speak HTTP is internal/review, and the only package allowed to
// start a process is internal/level.
func TestForbiddenImports(t *testing.T) {
	root := filepath.Join("..", "..")
	fset := token.NewFileSet()
	scanned := 0

	for _, sub := range []string{"cmd", "internal"} {
		base := filepath.Join(root, sub)
		err := filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") {
				return nil
			}
			scanned++

			file, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			dir := filepath.ToSlash(filepath.Dir(rel))

			for _, imp := range file.Imports {
				p, err := strconv.Unquote(imp.Path.Value)
				if err != nil {
					return err
				}
				if bad := violation(p, dir); bad != "" {
					t.Errorf("%s imports %q, but %s", rel, p, bad)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walking %s: %v", base, err)
		}
	}

	if scanned == 0 {
		t.Fatal("scanned no Go files; the policy test would pass vacuously")
	}
}

func violation(imp, dir string) string {
	switch {
	case imp == "net" || strings.HasPrefix(imp, "net/http"):
		if dir != "internal/review" {
			return "only internal/review may use the network"
		}
	case imp == "os/exec":
		if dir != "internal/level" {
			return "only internal/level may start processes"
		}
	}
	return ""
}

// TestRulesAreLive keeps the policy honest: if the allowed package stops using
// its privileged import, a renamed package would silently loosen the rule.
func TestRulesAreLive(t *testing.T) {
	root := filepath.Join("..", "..")

	hasImport := func(file, want string) bool {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, filepath.Join(root, file), nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse %s: %v", file, err)
		}
		for _, imp := range f.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			if p == want {
				return true
			}
		}
		return false
	}

	if !hasImport("internal/review/review.go", "net/http") {
		t.Fatal("internal/review no longer imports net/http; update the policy rules")
	}
	if !hasImport("internal/level/run.go", "os/exec") {
		t.Fatal("internal/level no longer imports os/exec; update the policy rules")
	}
}
