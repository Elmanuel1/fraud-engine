// Package architecture has the coding rules that a linter cannot see. A broken rule fails make build.
package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type source struct {
	path  string
	text  string
	tree  *ast.File
	lines *token.FileSet
}

// production returns every Go file that is not a test.
func production(t *testing.T) (files []source) {
	t.Helper()
	err := filepath.WalkDir("..", func(path string, _ fs.DirEntry, err error) error {
		if err != nil || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		files = append(files, read(t, path))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("found no code to check")
	}
	return files
}

func read(t *testing.T, path string) source {
	t.Helper()
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := token.NewFileSet()
	tree, err := parser.ParseFile(lines, path, text, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	return source{path, string(text), tree, lines}
}

func (s source) at(node ast.Node) token.Position { return s.lines.Position(node.Pos()) }
