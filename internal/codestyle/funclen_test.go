// Package codestyle holds tests that check the house rules from CLAUDE.md.
package codestyle

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// maxFunctionLines is the house rule: from the line with "func" up to and
// including the closing brace, a function is never longer than this.
const maxFunctionLines = 20

func TestFunctionsAreShort(t *testing.T) {
	root := filepath.Join("..", "..")
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		checkFile(t, path)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// checkFile reports every function and function literal in the file that is
// longer than maxFunctionLines.
func checkFile(t *testing.T, path string) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
	if err != nil {
		t.Errorf("parse %s: %v", path, err)
		return
	}
	ast.Inspect(file, func(node ast.Node) bool {
		if isFunction(node) {
			checkLength(t, fset, node)
		}
		return true
	})
}

func isFunction(node ast.Node) bool {
	switch node.(type) {
	case *ast.FuncDecl, *ast.FuncLit:
		return true
	}
	return false
}

func checkLength(t *testing.T, fset *token.FileSet, node ast.Node) {
	start, end := fset.Position(node.Pos()), fset.Position(node.End())
	if lines := end.Line - start.Line + 1; lines > maxFunctionLines {
		t.Errorf("%s:%d: function is %d lines long, the maximum is %d",
			start.Filename, start.Line, lines, maxFunctionLines)
	}
}
