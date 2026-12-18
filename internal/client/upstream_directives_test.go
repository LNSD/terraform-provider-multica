package client

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// This file reads the //upstream: directives in the client's own source.
//
// The directives record where each piece of the client comes from upstream.
// They are the single source of traceability: the contract test checks them
// against the upstream source, and UPSTREAM.md is generated from them.
//
//	//upstream:type <Struct>      on a struct type: its JSON fields are copied
//	                              from the upstream handler struct <Struct>.
//	                              May appear more than once.
//	//upstream:since <release>    on a field of such a struct: <release> is
//	                              the upstream release that added the field,
//	                              kept when it drops out of support.
//	//upstream:handler <Method>   on a method or type: it calls the upstream
//	                              handler method <Method>.
//	//upstream:func <Function>    on any declaration: it relies on the
//	                              upstream function <Function>.
//
// A directive has no space after "//", so godoc does not show it.

// upstreamReference is one directive found in the client source.
type upstreamReference struct {
	// kind is "type", "handler" or "func".
	kind string
	// upstreamName is the upstream struct, method or function name.
	upstreamName string
	// clientName is the client declaration carrying the directive.
	clientName string
	// clientFile is the client file, relative to this package.
	clientFile string
	// fields are the JSON fields of a "type" reference, in source order.
	fields []clientField
}

// clientField is one JSON field of a client struct.
type clientField struct {
	jsonName string
	// since is the release from //upstream:since, or "".
	since string
}

// readUpstreamDirectives returns every //upstream: directive in the
// package's non-test Go files, sorted by client file and name.
func readUpstreamDirectives(t *testing.T) []upstreamReference {
	t.Helper()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}

	var references []upstreamReference
	fileSet := token.NewFileSet()
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(fileSet, file, nil, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("parse %s: %v", file, err)
		}
		for _, declaration := range parsed.Decls {
			references = append(references, directivesOf(t, file, declaration)...)
		}
	}

	sort.SliceStable(references, func(i, j int) bool {
		if references[i].clientFile != references[j].clientFile {
			return references[i].clientFile < references[j].clientFile
		}
		return references[i].clientName < references[j].clientName
	})
	return references
}

// directivesOf returns the directives on one top-level declaration.
func directivesOf(t *testing.T, file string, declaration ast.Decl) []upstreamReference {
	t.Helper()
	var doc *ast.CommentGroup
	var clientName string
	var structType *ast.StructType

	switch declaration := declaration.(type) {
	case *ast.FuncDecl:
		doc = declaration.Doc
		clientName = declaration.Name.Name
		if declaration.Recv != nil && len(declaration.Recv.List) == 1 {
			clientName = receiverName(declaration.Recv.List[0].Type) + "." + clientName
		}
	case *ast.GenDecl:
		doc = declaration.Doc
		if len(declaration.Specs) != 1 {
			return nil
		}
		typeSpec, isType := declaration.Specs[0].(*ast.TypeSpec)
		if !isType {
			return nil
		}
		clientName = typeSpec.Name.Name
		structType, _ = typeSpec.Type.(*ast.StructType)
	}

	var references []upstreamReference
	for _, directive := range directiveLines(doc) {
		kind, upstreamName, _ := strings.Cut(directive, " ")
		reference := upstreamReference{kind: kind, upstreamName: upstreamName, clientName: clientName, clientFile: file}
		switch kind {
		case "type":
			if structType == nil {
				t.Errorf("%s: //upstream:type is only allowed on a struct type", clientName)
				continue
			}
			reference.fields = structFields(structType)
		case "handler", "func":
		default:
			t.Errorf("%s: unknown directive //upstream:%s", clientName, directive)
			continue
		}
		references = append(references, reference)
	}
	return references
}

// structFields returns the JSON fields of a client struct with their
// //upstream:since releases.
func structFields(structType *ast.StructType) []clientField {
	var fields []clientField
	for _, field := range structType.Fields.List {
		if field.Tag == nil {
			continue
		}
		tag, err := strconv.Unquote(field.Tag.Value)
		if err != nil {
			continue
		}
		name := jsonName(reflect.StructTag(tag))
		if name == "" {
			continue
		}
		since := ""
		for _, directive := range directiveLines(field.Doc) {
			if release, found := strings.CutPrefix(directive, "since "); found {
				since = release
			}
		}
		fields = append(fields, clientField{jsonName: name, since: since})
	}
	return fields
}

// directiveLines returns the text after "//upstream:" of each directive in a
// comment group.
func directiveLines(doc *ast.CommentGroup) []string {
	if doc == nil {
		return nil
	}
	var lines []string
	for _, comment := range doc.List {
		if directive, found := strings.CutPrefix(comment.Text, "//upstream:"); found {
			lines = append(lines, strings.TrimSpace(directive))
		}
	}
	return lines
}

// receiverName returns "AgentsService" for a receiver of type *AgentsService.
func receiverName(expression ast.Expr) string {
	if star, isPointer := expression.(*ast.StarExpr); isPointer {
		expression = star.X
	}
	if identifier, isIdentifier := expression.(*ast.Ident); isIdentifier {
		return identifier.Name
	}
	return ""
}

// jsonName returns the name in a `json:"name,omitempty"` tag, or "" for an
// untagged or ignored field.
func jsonName(tag reflect.StructTag) string {
	name, _, _ := strings.Cut(tag.Get("json"), ",")
	if name == "-" {
		return ""
	}
	return name
}
