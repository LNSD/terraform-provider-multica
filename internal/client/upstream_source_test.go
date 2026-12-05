package client

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// upstreamSource is what the contract test needs from the upstream handler
// package (server/internal/handler). It is read with go/parser because the
// package is internal and cannot be imported.
type upstreamSource struct {
	// structs maps a struct name to its JSON field names and location.
	structs map[string]upstreamStruct
	// handlers maps a method name on *Handler to its location.
	handlers map[string]upstreamLocation
	// funcs maps a top-level function name to its location.
	funcs map[string]upstreamLocation
}

type upstreamStruct struct {
	fields   map[string]bool
	location upstreamLocation
}

// upstreamLocation is a declaration in the upstream repository.
type upstreamLocation struct {
	// file is relative to the repository root, for example
	// server/internal/handler/agent.go.
	file string
	line int
}

// readUpstreamSource parses the handler package of the upstream checkout in
// repositoryDir.
func readUpstreamSource(t *testing.T, repositoryDir string) upstreamSource {
	t.Helper()
	packageDir := filepath.Join("server", "internal", "handler")
	files, err := filepath.Glob(filepath.Join(repositoryDir, packageDir, "*.go"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no Go files in %s", filepath.Join(repositoryDir, packageDir))
	}

	source := upstreamSource{
		structs:  map[string]upstreamStruct{},
		handlers: map[string]upstreamLocation{},
		funcs:    map[string]upstreamLocation{},
	}
	fileSet := token.NewFileSet()
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(fileSet, file, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("parse %s: %v", file, err)
		}
		relativeFile := filepath.ToSlash(filepath.Join(packageDir, filepath.Base(file)))
		locate := func(node ast.Node) upstreamLocation {
			return upstreamLocation{file: relativeFile, line: fileSet.Position(node.Pos()).Line}
		}

		for _, declaration := range parsed.Decls {
			switch declaration := declaration.(type) {
			case *ast.FuncDecl:
				if declaration.Recv == nil {
					source.funcs[declaration.Name.Name] = locate(declaration)
				} else if receiverName(declaration.Recv.List[0].Type) == "Handler" {
					source.handlers[declaration.Name.Name] = locate(declaration)
				}
			case *ast.GenDecl:
				for _, spec := range declaration.Specs {
					typeSpec, isType := spec.(*ast.TypeSpec)
					if !isType {
						continue
					}
					structType, isStruct := typeSpec.Type.(*ast.StructType)
					if !isStruct {
						continue
					}
					source.structs[typeSpec.Name.Name] = upstreamStruct{
						fields:   upstreamJSONFields(structType),
						location: locate(typeSpec),
					}
				}
			}
		}
	}
	return source
}

// upstreamJSONFields returns the JSON names of an upstream struct's fields.
func upstreamJSONFields(structType *ast.StructType) map[string]bool {
	names := map[string]bool{}
	for _, field := range structType.Fields.List {
		if field.Tag == nil {
			continue
		}
		tag, err := strconv.Unquote(field.Tag.Value)
		if err != nil {
			continue
		}
		if name := jsonName(reflect.StructTag(tag)); name != "" {
			names[name] = true
		}
	}
	return names
}
