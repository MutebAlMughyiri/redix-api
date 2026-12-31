// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// This command writes internal/apidoc/openapi.json, the OpenAPI document of every route, read from the code by Go's own type checker
// (redix-api #142 R1): run by go generate in internal/apidoc.
package main

import (
	"fmt"
	"go/ast"
	"go/types"
	"log"
	"os"
	"strings"

	"golang.org/x/tools/go/packages"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/encode"
)

const module = "github.com/MutebAlMughyiri/redix-api/go-backend"

func main() {
	document, err := Generate()
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile("openapi.json", document, 0o644); err != nil {
		log.Fatal(err)
	}
}

// Generate is the OpenAPI document of every route the API's packages register with web.Router.Handle: the method and path the call names; the
// permission of the gate around its handler; the doc comment over the call, or else the handler's, as its description; and from the handler's
// code and the helpers it calls, what web.Read reads, what web.JSON and web.Reply answer with each status, the content type web.Served or a
// Content-Type header gives, and the codes that problem.Refuse and changes.Refuse answer with.
func Generate() ([]byte, error) {
	loaded, err := packages.Load(&packages.Config{Mode: packages.NeedName | packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo}, module+"/internal/...")
	if err != nil {
		return nil, err
	}
	if packages.PrintErrors(loaded) > 0 {
		return nil, fmt.Errorf("the packages did not load")
	}
	g := newGenerator(loaded)
	routes := g.routes()
	if len(routes) == 0 {
		return nil, fmt.Errorf("no route found: run it inside the module, as go generate ./internal/apidoc does")
	}
	paths := map[string]map[string]any{}
	for _, route := range routes {
		path := route.openPath()
		if paths[path] == nil {
			paths[path] = map[string]any{}
		}
		paths[path][strings.ToLower(route.method)] = route.operation(g)
	}
	document := map[string]any{
		"openapi": "3.1.0",
		"info": map[string]any{"title": "REDIX API", "version": "1", "description": "Every route of the REDIX API, generated from its Go code by cmd/openapi " +
			"(redix-api #142). Every route answers under /api/v1 too. Every failure answers problem details with a code and a trace id (redix-api #150)."},
		"security": []any{map[string]any{"bearer": []any{}}},
		"paths":    paths,
		"components": map[string]any{
			"securitySchemes": map[string]any{"bearer": map[string]any{"type": "http", "scheme": "bearer", "bearerFormat": "JWT"}},
			"schemas":         g.schemas,
		},
	}
	g.schemas["problem"] = map[string]any{"type": "object", "required": []string{"type", "title", "status", "code", "traceId"}, "properties": map[string]any{
		"type": map[string]any{"type": "string"}, "title": map[string]any{"type": "string"}, "status": map[string]any{"type": "integer"},
		"code": map[string]any{"type": "string"}, "traceId": map[string]any{"type": "string"}}}
	text, err := encode.Indented(document, "  ")
	return append(text, '\n'), err
}

// source is a function's declaration and the package it is in.
type source struct {
	declaration *ast.FuncDecl
	pkg         *packages.Package
}

type generator struct {
	packages  []*packages.Package
	functions map[string]source
	literals  map[*types.Var]*ast.FuncLit
	values    map[*types.Var]ast.Expr
	schemas   map[string]any
}

func newGenerator(loaded []*packages.Package) *generator {
	g := &generator{packages: loaded, functions: map[string]source{}, literals: map[*types.Var]*ast.FuncLit{}, values: map[*types.Var]ast.Expr{}, schemas: map[string]any{}}
	for _, p := range loaded {
		for _, file := range p.Syntax {
			ast.Inspect(file, func(node ast.Node) bool {
				switch n := node.(type) {
				case *ast.FuncDecl:
					g.functions[p.TypesInfo.Defs[n.Name].(*types.Func).FullName()] = source{n, p}
				case *ast.AssignStmt:
					for i, left := range n.Lhs {
						name, isName := left.(*ast.Ident)
						literal, isLiteral := n.Rhs[min(i, len(n.Rhs)-1)].(*ast.FuncLit)
						if variable, isVariable := p.TypesInfo.ObjectOf(name).(*types.Var); isName && isLiteral && isVariable {
							g.literals[variable] = literal
						}
					}
				case *ast.ValueSpec:
					for i, name := range n.Names {
						if variable, isVariable := p.TypesInfo.Defs[name].(*types.Var); isVariable && i < len(n.Values) {
							g.values[variable] = n.Values[i]
						}
					}
				}
				return true
			})
		}
	}
	return g
}
