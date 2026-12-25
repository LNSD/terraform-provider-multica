// Command testphases checks the //* Given, //* When and //* Then markers of
// every test function under the directories it is given
// (docs/code/tests-functions.md §2): each marker once, in that order, at the
// indent of the function body, with exactly one statement under //* When
// and at least one statement under //* Then. It also rejects marker lines
// inside string literals and outside test functions.
//
//	go run ./tools/testphases .
package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	marker       = regexp.MustCompile(`^//\* (Given|When|Then)$`)
	markerInText = regexp.MustCompile(`(?m)^\s*//\* (Given|When|Then)\s*$`)
	phases       = []string{"Given", "When", "Then"}
)

func main() {
	roots := os.Args[1:]
	if len(roots) == 0 {
		roots = []string{"."}
	}
	var problems []string
	for _, root := range roots {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() && (d.Name() == ".git" || d.Name() == ".cache") {
				return filepath.SkipDir
			}
			if d.IsDir() || !strings.HasSuffix(path, "_test.go") {
				return nil
			}
			found, err := checkFile(path)
			problems = append(problems, found...)
			return err
		})
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
	}
	if len(problems) > 0 {
		fmt.Fprintln(os.Stderr, "Test phase markers break docs/code/tests-functions.md §2:")
		for _, p := range problems {
			fmt.Fprintln(os.Stderr, p)
		}
		os.Exit(1)
	}
}

// checkFile returns one line per problem in the test file at path.
func checkFile(path string) ([]string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	var problems []string
	report := func(pos token.Pos, format string, args ...any) {
		problems = append(problems, fmt.Sprintf("%s: %s", fset.Position(pos), fmt.Sprintf(format, args...)))
	}

	ast.Inspect(file, func(n ast.Node) bool {
		if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING && markerInText.MatchString(lit.Value) {
			report(lit.Pos(), "marker inside a string literal")
		}
		return true
	})

	tests := map[*ast.FuncDecl]bool{}
	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && isTest(fn) {
			tests[fn] = true
		}
	}
	for _, group := range file.Comments {
		for _, c := range group.List {
			if !marker.MatchString(c.Text) {
				continue
			}
			if fn := enclosingFunc(file, c.Pos()); fn == nil || !tests[fn] {
				report(c.Pos(), "marker %q outside a test function", c.Text)
			}
		}
	}
	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && tests[fn] {
			problems = append(problems, checkTest(fset, file, fn)...)
		}
	}
	return problems, nil
}

// checkTest returns the problems with the markers of the test fn.
func checkTest(fset *token.FileSet, file *ast.File, fn *ast.FuncDecl) []string {
	var problems []string
	report := func(pos token.Pos, format string, args ...any) {
		problems = append(problems, fmt.Sprintf("%s: %s: %s", fset.Position(pos), fn.Name.Name, fmt.Sprintf(format, args...)))
	}
	indent := fset.Position(fn.Pos()).Column + 1
	var found []*ast.Comment
	for _, group := range file.Comments {
		for _, c := range group.List {
			if c.Pos() > fn.Body.Lbrace && c.End() < fn.Body.Rbrace && marker.MatchString(c.Text) {
				found = append(found, c)
			}
		}
	}
	names := []string{}
	for _, c := range found {
		names = append(names, strings.TrimPrefix(c.Text, "//* "))
		for _, stmt := range fn.Body.List {
			if stmt.Pos() < c.Pos() && c.Pos() < stmt.End() {
				report(c.Pos(), "marker %q inside a statement", c.Text)
				break
			}
		}
		if fset.Position(c.Pos()).Column != indent {
			report(c.Pos(), "marker %q not at the indent of the function body", c.Text)
		}
	}
	if strings.Join(names, ",") != strings.Join(phases, ",") {
		report(fn.Pos(), "markers %v, want each of %v once, in that order", names, phases)
		return problems
	}
	when, then := found[1], found[2]
	count := 0
	for _, stmt := range fn.Body.List {
		if stmt.Pos() > when.End() && stmt.End() <= then.Pos() {
			count++
		}
	}
	if count != 1 {
		report(when.Pos(), "got %d statements under //* When, want 1", count)
	}
	for _, stmt := range fn.Body.List {
		if stmt.Pos() > then.End() {
			return problems
		}
	}
	report(then.Pos(), "no statement after //* Then")
	return problems
}

// isTest reports whether fn is a top-level Test function the go tool runs.
func isTest(fn *ast.FuncDecl) bool {
	if fn.Recv != nil || fn.Body == nil || !strings.HasPrefix(fn.Name.Name, "Test") || fn.Name.Name == "TestMain" {
		return false
	}
	params := fn.Type.Params.List
	if len(params) != 1 {
		return false
	}
	star, ok := params[0].Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	sel, ok := star.X.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "T"
}

// enclosingFunc returns the top-level function whose body holds pos.
func enclosingFunc(file *ast.File, pos token.Pos) *ast.FuncDecl {
	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Body != nil && fn.Body.Lbrace < pos && pos < fn.Body.Rbrace {
			return fn
		}
	}
	return nil
}
