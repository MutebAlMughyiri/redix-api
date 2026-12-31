// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package main

import (
	"go/ast"
	"go/constant"
	"go/types"
	"reflect"
	"slices"

	"golang.org/x/tools/go/packages"
	"golang.org/x/tools/go/types/typeutil"
)

// bound is what a helper's parameter was given by the call that is being read: the type of the value passed as any, a constant passed as a string,
// the constants a variable passed as a string can be, read where it was assigned - a refusal handed to a helper that answers it (redix-api #161) -
// and a function literal passed as a function, read in the package it is written in.
type bound struct {
	t       types.Type
	value   constant.Value
	codes   []constant.Value
	literal *ast.FuncLit
	in      *packages.Package
}

// body reads a function's code for what the route reads, answers and refuses, and the API's own functions it calls however deep, each once on a
// path, with what each was given: s.answer(w, r, views, err) answers the type of views. No depth stops it: a refusal raised a few helpers down is
// still the route's (findings row 299).
func (g *generator) body(body *ast.BlockStmt, p *packages.Package, r *route, bindings map[*types.Var]bound, reading map[string]bool) {
	read := handlerBody{g: g, body: body, p: p, r: r, bindings: bindings, reading: reading, clauses: clausesIn(body, p.TypesInfo),
		handedOn: handedOnIn(body, p, g.functions)}
	ast.Inspect(body, read.node)
}

// handlerBody is one function's code as body reads it for its route: what its parameters were given, the switch clauses its refusals sit in,
// and the calls it hands on to a function it was given.
type handlerBody struct {
	g        *generator
	body     *ast.BlockStmt
	p        *packages.Package
	r        *route
	bindings map[*types.Var]bound
	reading  map[string]bool
	clauses  map[*ast.CallExpr]clause
	handedOn map[*ast.CallExpr]bool
}

// given is what expression holds: what its parameter was given, or else its type and constant, and the constants a string variable can be.
func (h handlerBody) given(expression ast.Expr) bound {
	if ident, isIdent := ast.Unparen(expression).(*ast.Ident); isIdent {
		if variable, isVariable := h.p.TypesInfo.Uses[ident].(*types.Var); isVariable {
			if known, isBound := h.bindings[variable]; isBound {
				return known
			}
		}
	}
	literal, _ := ast.Unparen(expression).(*ast.FuncLit)
	found := bound{t: h.p.TypesInfo.TypeOf(expression), value: h.p.TypesInfo.Types[expression].Value, literal: literal, in: h.p}
	if text, isBasic := found.t.(*types.Basic); found.value == nil && isBasic && text.Info()&types.IsString != 0 {
		found.codes = h.g.assigned(h.body, h.p, h.bindings, expression, 0)
	}
	return found
}

// refuse records the refusal call makes with status and the code expression gives: the status and code pairs of one call that gives both, or
// the codes the code can be, narrowed to the switch clause the call sits in.
func (h handlerBody) refuse(call *ast.CallExpr, status bound, statusExpression, expression ast.Expr) {
	if from, statusAt, codeAt := sameCall(h.body, h.p, statusExpression, expression); status.value == nil && from != nil {
		for _, pair := range h.g.paired(h.p, from, statusAt, codeAt, 0) {
			h.r.refuse(bound{value: constant.MakeInt64(int64(pair.status))}, pair.codes)
		}
		return
	}
	code := h.given(expression)
	if code.value != nil {
		h.r.refuse(status, []constant.Value{code.value})
		return
	}
	codes := code.codes
	if clause, inSwitch := h.clauses[call]; inSwitch && clause.variable == h.p.TypesInfo.Uses[identOf(expression)] {
		if codes = clause.of(codes); len(codes) == 0 {
			return
		}
	}
	h.r.refuse(status, codes)
}

// node reads one node of the code: a lookup that answers 404, a list read from the query, a refusal's reason, and each call.
func (h handlerBody) node(node ast.Node) bool {
	if notFound(node, h.p.TypesInfo) {
		h.r.refuse(bound{value: constant.MakeInt64(404)}, nil)
	}
	switch n := node.(type) {
	case *ast.IndexExpr:
		if isQuery(h.p.TypesInfo.TypeOf(n.X)) {
			h.r.lists = appendText(h.r.lists, h.given(n.Index).value)
		}
	case *ast.CompositeLit:
		h.r.reasons = appendText(h.r.reasons, reasonIn(n, h.p.TypesInfo))
	}
	call, isCall := node.(*ast.CallExpr)
	return !isCall || h.call(call)
}

// call reads what the route reads, answers or refuses through call, or else follows it into the API's own function it calls.
func (h handlerBody) call(call *ast.CallExpr) bool {
	arguments := call.Args
	function, _ := typeutil.Callee(h.p.TypesInfo, call).(*types.Func)
	switch nameOf(function) {
	case "web.Read":
		h.r.request = dereference(h.given(arguments[2]).t)
	case "web.JSON":
		h.r.answer(statusOf(h.given(arguments[2])), h.given(arguments[3]).t)
	case "web.Reply":
		h.r.answer(200, h.given(arguments[2]).t)
	case "http.ResponseWriter.WriteHeader":
		if status := statusOf(h.given(arguments[0])); status > 0 {
			if _, known := h.r.answers[status]; !known {
				h.r.answers[status] = nil
			}
		}
	case "http.Header.Set":
		if name := h.given(arguments[0]).value; name != nil && constant.StringVal(name) == "Content-Type" {
			h.r.serves(h.given(arguments[1]).value)
		}
	case "web.Served":
		h.r.serves(h.given(arguments[0]).value)
	case "url.Values.Get":
		h.r.query = appendText(h.r.query, h.given(arguments[0]).value)
	case "access.Access.Holds":
		h.r.checks = appendText(h.r.checks, h.given(arguments[1]).value)
	case "http.Request.FormValue", "http.Request.FormFile":
		h.r.form = appendText(h.r.form, h.given(arguments[0]).value)
	case "problem.Status":
		h.r.refuse(h.given(arguments[2]), nil)
	case "problem.Refuse", "problem.RefuseOver":
		h.refuse(call, h.given(arguments[2]), arguments[2], arguments[3])
	case "changes.Refuse", "changes.RefuseOver":
		h.refuse(call, h.given(arguments[0]), arguments[0], arguments[1])
	case "changes.Unknown":
		h.refuse(call, bound{value: constant.MakeInt64(400)}, nil, arguments[1])
	default:
		return h.follow(call, function)
	}
	return true
}

// follow reads the API's own function that call calls, once on a path, with what call gives its parameters; a call handed on to a function the
// code was given is not read, and a platform's function only when it reads the request's file.
func (h handlerBody) follow(call *ast.CallExpr, function *types.Func) bool {
	if h.handedOn[call] {
		return false
	}
	if function == nil || function.Pkg() == nil || platform[function.Pkg().Name()] && !readsTheFile[nameOf(function)] || h.reading[function.FullName()] {
		return true
	}
	if code, declared := h.g.functions[function.FullName()]; declared && !gathers(code.declaration) {
		h.reading[function.FullName()] = true
		h.g.body(code.declaration.Body, code.pkg, h.r, parametersBound(code, call.Args, h.given), h.reading)
		delete(h.reading, function.FullName())
	}
	return true
}

// isQuery says whether t is url.Values, which a handler reads a list from by its name, as query["kinds"] (redix-api #76 row 485).
func isQuery(t types.Type) bool {
	named, isNamed := types.Unalias(t).(*types.Named)
	return isNamed && named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == "net/url" && named.Obj().Name() == "Values"
}

// reasonIn is the code a literal gives its field written "code", as the ApprovalFailure{id, "unknownEntry"} in approve gives a row it could not
// approve (redix-api #76 row 483); nil for any other literal.
func reasonIn(literal *ast.CompositeLit, info *types.Info) constant.Value {
	t := info.TypeOf(literal)
	if t == nil {
		return nil
	}
	fields, isStruct := t.Underlying().(*types.Struct)
	if !isStruct {
		return nil
	}
	for at, element := range literal.Elts {
		value, name := element, ""
		if pair, isPair := element.(*ast.KeyValueExpr); isPair {
			value, name = pair.Value, identOf(pair.Key).Name
		} else if at < fields.NumFields() {
			name = fields.Field(at).Name()
		}
		for i := range fields.NumFields() {
			if fields.Field(i).Name() == name && reflect.StructTag(fields.Tag(i)).Get("json") == "code" {
				return info.Types[value].Value
			}
		}
	}
	return nil
}

// parametersBound is what each parameter of code is given by the call's arguments, as given reads each.
func parametersBound(code source, arguments []ast.Expr, given func(ast.Expr) bound) map[*types.Var]bound {
	bindings := map[*types.Var]bound{}
	place := 0
	for _, field := range code.declaration.Type.Params.List {
		for _, name := range field.Names {
			if parameter, isVariable := code.pkg.TypesInfo.Defs[name].(*types.Var); isVariable && place < len(arguments) {
				bindings[parameter] = given(arguments[place])
			}
			place++
		}
	}
	return bindings
}

func statusOf(given bound) int {
	if given.value == nil {
		return 0
	}
	status, _ := constant.Int64Val(given.value)
	return int(status)
}

func appendText(texts []string, value constant.Value) []string {
	if value == nil || value.Kind() != constant.String || constant.StringVal(value) == "" {
		return texts
	}
	for _, known := range texts {
		if known == constant.StringVal(value) {
			return texts
		}
	}
	return append(texts, constant.StringVal(value))
}

// handedOnIn is every call of body handed as an argument to a function marked //apidoc:gathers: what it answers is that function's to judge -
// codeOf turns an owner's refusal into a row of a project file's rowsRefused -, so the route does not answer its refusals itself, and they are not
// read as the route's (findings row 292). A call handed to any other function, changes.Answered among them, is the route's own (findings row 299).
func handedOnIn(body *ast.BlockStmt, p *packages.Package, functions map[string]source) map[*ast.CallExpr]bool {
	handed := map[*ast.CallExpr]bool{}
	ast.Inspect(body, func(node ast.Node) bool {
		outer, isCall := node.(*ast.CallExpr)
		if !isCall {
			return true
		}
		function, _ := typeutil.Callee(p.TypesInfo, outer).(*types.Func)
		if function == nil {
			return true
		}
		if code, ours := functions[function.FullName()]; !ours || !gathers(code.declaration) {
			return true
		}
		for _, argument := range outer.Args {
			if inner, isCall := ast.Unparen(argument).(*ast.CallExpr); isCall {
				handed[inner] = true
			}
		}
		return true
	})
	return handed
}

// gathers says whether declaration is marked //apidoc:gathers: it collects the refusals it meets into rows its caller answers together - a project
// file's load answers every row's under rowsRefused -, so none of them is read as the route's own answer (findings row 292).
func gathers(declaration *ast.FuncDecl) bool {
	return declaration.Doc != nil && slices.ContainsFunc(declaration.Doc.List, func(line *ast.Comment) bool { return line.Text == "//apidoc:gathers" })
}

// notFound says whether node names the refusal of a row not found - changes.NotFound, or changes.Found, which answers it - so the route it is
// read in answers 404 (redix-api #173: a rule lifted out of a route keeps the 404 the route wrote itself).
func notFound(node ast.Node, info *types.Info) bool {
	ident, isIdent := node.(*ast.Ident)
	if !isIdent {
		return false
	}
	used := info.Uses[ident]
	return used != nil && used.Pkg() != nil && used.Pkg().Name() == "changes" && (used.Name() == "NotFound" || used.Name() == "Found")
}
