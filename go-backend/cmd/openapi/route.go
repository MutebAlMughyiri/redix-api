// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package main

import (
	"go/ast"
	"go/constant"
	"go/types"
	"log"
	"sort"
	"strings"

	"golang.org/x/tools/go/packages"
	"golang.org/x/tools/go/types/typeutil"
)

// Reading a route from the code: its handler, the body it reads, what it answers with each status, and the codes it refuses with
// (redix-api #148).

// route is one Handle call, and what its handler's code was found to read, answer and refuse: lists are the query's names read as lists, checks
// the permissions its rule asks of the caller, and reasons the codes a row gives inside a 200.
type route struct {
	tag, method, path, description, access, gate            string
	request                                                 types.Type
	answers                                                 map[int]types.Type
	contentTypes, query, lists, form, docs, checks, reasons []string
	refusals                                                map[int][]string
}

func (g *generator) routes() []*route {
	var routes []*route
	for _, p := range g.packages {
		for _, file := range p.Syntax {
			comments := ast.NewCommentMap(p.Fset, file, file.Comments)
			ast.Inspect(file, func(node ast.Node) bool {
				statement, isStatement := node.(*ast.ExprStmt)
				if !isStatement {
					return true
				}
				call, isCall := statement.X.(*ast.CallExpr)
				if !isCall || nameOf(typeutil.StaticCallee(p.TypesInfo, call)) != "web.Router.Handle" {
					return true
				}
				arguments := call.Args
				r := &route{tag: p.Name, method: textOf(p, arguments[0]), path: textOf(p, arguments[1]), answers: map[int]types.Type{}, refusals: map[int][]string{}}
				for _, group := range comments[statement] {
					r.description += group.Text()
				}
				g.handler(arguments[2], p, r, map[string]bool{})
				if r.description == "" && len(r.docs) > 0 {
					r.description = r.docs[len(r.docs)-1]
				}
				routes = append(routes, r)
				return false
			})
		}
	}
	sort.Slice(routes, func(i, j int) bool { return routes[i].path+" "+routes[i].method < routes[j].path+" "+routes[j].method })
	return routes
}

// textOf is a constant string expression's value: a literal, a constant, or constants added together.
func textOf(p *packages.Package, expression ast.Expr) string {
	value := p.TypesInfo.Types[expression].Value
	if value == nil || value.Kind() != constant.String {
		log.Fatalf("%s: a route's method and path are constants, so the document can name them", p.Fset.Position(expression.Pos()))
	}
	return constant.StringVal(value)
}

// nameOf is a function as package.Function or package.Type.Method: "web.JSON", "web.Router.Handle", "http.ResponseWriter.WriteHeader".
func nameOf(function *types.Func) string {
	if function == nil || function.Pkg() == nil {
		return ""
	}
	name := function.Pkg().Name() + "."
	if receiver := function.Signature().Recv(); receiver != nil {
		if named, isNamed := types.Unalias(dereference(receiver.Type())).(*types.Named); isNamed {
			name += named.Obj().Name() + "."
		}
	}
	return name + function.Name()
}

// platform are the packages whose code a route runs but does not describe: the gate, the router, problem details, the database.
var platform = map[string]bool{"access": true, "web": true, "problem": true, "store": true, "db": true}

// readsTheFile are the router's functions read as the route's own code all the same, since the file they read and the refusal for none are what
// the route asks (redix-api #107 R4).
var readsTheFile = map[string]bool{"web.Sent": true, "web.FormFile": true}

// handler reads the expression a route is registered with: the gate wrapping it says the access it needs, a Holding inside it a permission its rule
// also checks (findings rows 498, 527), and every function of the API's own it names - the handler, a local wrapper such as keeps, a method that
// makes the handler - is read for what it does. The innermost function with a doc comment, the handler itself rather than a limit around it,
// describes the route when the call has none over it.
func (g *generator) handler(expression ast.Node, p *packages.Package, r *route, reading map[string]bool) {
	ast.Inspect(expression, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.FuncLit:
			g.body(n.Body, p, r, map[*types.Var]bound{}, reading)
			return false
		case *ast.CallExpr:
			switch called := nameOf(typeutil.StaticCallee(p.TypesInfo, n)); called {
			case "access.Gate.Needs", "access.Gate.Changes":
				r.gate = constant.StringVal(p.TypesInfo.Types[n.Args[0]].Value)
				r.access = "needs the " + r.gate + " permission"
			case "access.Gate.Holding":
				r.checks = appendText(r.checks, p.TypesInfo.Types[n.Args[0]].Value)
			case "access.Gate.SignedIn":
				r.access = "any session"
			case "web.Served":
				r.serves(p.TypesInfo.Types[n.Args[0]].Value)
			}
			if variable, isVariable := typeutil.Callee(p.TypesInfo, n).(*types.Var); isVariable && g.literals[variable] != nil {
				g.handler(g.literals[variable].Body, p, r, reading)
			}
		case *ast.Ident:
			if function, isFunction := p.TypesInfo.Uses[n].(*types.Func); isFunction && function.Pkg() != nil && !platform[function.Pkg().Name()] {
				if code, declared := g.functions[function.FullName()]; declared && !reading[function.FullName()] {
					r.docs = appendDoc(r.docs, code.declaration.Doc.Text())
					reading[function.FullName()] = true
					g.body(code.declaration.Body, code.pkg, r, map[*types.Var]bound{}, reading)
				}
			}
		}
		return true
	})
}

func appendDoc(docs []string, doc string) []string {
	if doc == "" {
		return docs
	}
	return append(docs, doc)
}

// answer notes what the route answers with status: the first concrete type found, an interface only until one is.
func (r *route) answer(status int, t types.Type) {
	if r.answers[status] == nil || types.IsInterface(r.answers[status]) {
		r.answers[status] = t
	}
}

// serves notes a content type the route answers with, without its parameters: text/html of "text/html; charset=utf-8"; a type that is no
// constant is any bytes.
func (r *route) serves(contentType constant.Value) {
	text := "application/octet-stream"
	if contentType != nil {
		text = strings.Split(constant.StringVal(contentType), ";")[0]
	}
	r.contentTypes = appendText(r.contentTypes, constant.MakeString(text))
}

// refuse notes a refusal the code answers with a constant status from 400 to 499, with its codes; a status passed on is answered by whoever chose
// it, and every failure is in the default answer.
func (r *route) refuse(status bound, codes []constant.Value) {
	at := statusOf(status)
	if at < 400 || at >= 500 {
		return
	}
	r.refusals[at] = appendText(r.refusals[at], nil)
	for _, code := range codes {
		r.refusals[at] = appendText(r.refusals[at], code)
	}
}
