// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package main

import (
	"cmp"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"log"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strconv"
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
	given := func(expression ast.Expr) bound {
		if ident, isIdent := ast.Unparen(expression).(*ast.Ident); isIdent {
			if variable, isVariable := p.TypesInfo.Uses[ident].(*types.Var); isVariable {
				if known, isBound := bindings[variable]; isBound {
					return known
				}
			}
		}
		literal, _ := ast.Unparen(expression).(*ast.FuncLit)
		found := bound{t: p.TypesInfo.TypeOf(expression), value: p.TypesInfo.Types[expression].Value, literal: literal, in: p}
		if text, isBasic := found.t.(*types.Basic); found.value == nil && isBasic && text.Info()&types.IsString != 0 {
			found.codes = g.assigned(body, p, bindings, expression, 0)
		}
		return found
	}
	clauses := clausesIn(body, p.TypesInfo)
	handedOn := handedOnIn(body, p, g.functions)
	refuse := func(call *ast.CallExpr, status bound, statusExpression, expression ast.Expr) {
		if from, statusAt, codeAt := sameCall(body, p, statusExpression, expression); status.value == nil && from != nil {
			for _, pair := range g.paired(p, from, statusAt, codeAt, 0) {
				r.refuse(bound{value: constant.MakeInt64(int64(pair.status))}, pair.codes)
			}
			return
		}
		code := given(expression)
		if code.value != nil {
			r.refuse(status, []constant.Value{code.value})
			return
		}
		codes := code.codes
		if clause, inSwitch := clauses[call]; inSwitch && clause.variable == p.TypesInfo.Uses[identOf(expression)] {
			if codes = clause.of(codes); len(codes) == 0 {
				return
			}
		}
		r.refuse(status, codes)
	}
	ast.Inspect(body, func(node ast.Node) bool {
		if notFound(node, p.TypesInfo) {
			r.refuse(bound{value: constant.MakeInt64(404)}, nil)
		}
		switch n := node.(type) {
		case *ast.IndexExpr:
			if isQuery(p.TypesInfo.TypeOf(n.X)) {
				r.lists = appendText(r.lists, given(n.Index).value)
			}
		case *ast.CompositeLit:
			r.reasons = appendText(r.reasons, reasonIn(n, p.TypesInfo))
		}
		call, isCall := node.(*ast.CallExpr)
		if !isCall {
			return true
		}
		arguments := call.Args
		function, _ := typeutil.Callee(p.TypesInfo, call).(*types.Func)
		switch nameOf(function) {
		case "web.Read":
			r.request = dereference(given(arguments[2]).t)
		case "web.JSON":
			r.answer(statusOf(given(arguments[2])), given(arguments[3]).t)
		case "web.Reply":
			r.answer(200, given(arguments[2]).t)
		case "http.ResponseWriter.WriteHeader":
			if status := statusOf(given(arguments[0])); status > 0 {
				if _, known := r.answers[status]; !known {
					r.answers[status] = nil
				}
			}
		case "http.Header.Set":
			if name := given(arguments[0]).value; name != nil && constant.StringVal(name) == "Content-Type" {
				r.serves(given(arguments[1]).value)
			}
		case "web.Served":
			r.serves(given(arguments[0]).value)
		case "url.Values.Get":
			r.query = appendText(r.query, given(arguments[0]).value)
		case "access.Access.Holds":
			r.checks = appendText(r.checks, given(arguments[1]).value)
		case "http.Request.FormValue", "http.Request.FormFile":
			r.form = appendText(r.form, given(arguments[0]).value)
		case "problem.Status":
			r.refuse(given(arguments[2]), nil)
		case "problem.Refuse", "problem.RefuseOver":
			refuse(call, given(arguments[2]), arguments[2], arguments[3])
		case "changes.Refuse", "changes.RefuseOver":
			refuse(call, given(arguments[0]), arguments[0], arguments[1])
		case "changes.Unknown":
			refuse(call, bound{value: constant.MakeInt64(400)}, nil, arguments[1])
		default:
			if handedOn[call] {
				return false
			}
			if function == nil || function.Pkg() == nil || platform[function.Pkg().Name()] && !readsTheFile[nameOf(function)] || reading[function.FullName()] {
				return true
			}
			if code, declared := g.functions[function.FullName()]; declared && !gathers(code.declaration) {
				reading[function.FullName()] = true
				g.body(code.declaration.Body, code.pkg, r, parametersBound(code, arguments, given), reading)
				delete(reading, function.FullName())
			}
		}
		return true
	})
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

// assigned is the constants a function assigns to the variable an expression names - refusal = "custodianRequired" - or that what it was
// assigned from returns in its place: refusal, left := attempt(...) takes each code attempt returns first, and refusal = decide(...) each code the
// function literal given as decide returns. It follows returned variables and calls six functions deep.
func (g *generator) assigned(body *ast.BlockStmt, p *packages.Package, bindings map[*types.Var]bound, expression ast.Expr, depth int) []constant.Value {
	variable := p.TypesInfo.Uses[identOf(expression)]
	if variable == nil || depth > 6 {
		return nil
	}
	var values []constant.Value
	ast.Inspect(body, func(node ast.Node) bool {
		assignment, isAssignment := node.(*ast.AssignStmt)
		if !isAssignment {
			return true
		}
		for i, left := range assignment.Lhs {
			if name, isName := left.(*ast.Ident); !isName || p.TypesInfo.ObjectOf(name) != variable {
				continue
			}
			from, place := assignment.Rhs[min(i, len(assignment.Rhs)-1)], max(0, i-len(assignment.Rhs)+1)
			values = append(values, g.valuesOf(body, p, bindings, from, place, depth)...)
		}
		return true
	})
	return values
}

// valuesOf is the constants an expression can be: a constant, the one a parameter was given, what a variable is assigned, what a call returns at
// place, any of cmp.Or's.
func (g *generator) valuesOf(body *ast.BlockStmt, p *packages.Package, bindings map[*types.Var]bound, expression ast.Expr, place, depth int) []constant.Value {
	if value := p.TypesInfo.Types[expression].Value; value != nil {
		return []constant.Value{value}
	}
	if parameter, isVariable := p.TypesInfo.Uses[identOf(expression)].(*types.Var); isVariable && bindings[parameter].value != nil {
		return []constant.Value{bindings[parameter].value}
	}
	call, isCall := ast.Unparen(expression).(*ast.CallExpr)
	if isCall && nameOf(typeutil.StaticCallee(p.TypesInfo, call)) == "cmp.Or" {
		var values []constant.Value
		for _, argument := range call.Args {
			values = append(values, g.valuesOf(body, p, bindings, argument, 0, depth+1)...)
		}
		return values
	}
	if isCall {
		return g.returned(p, bindings, call, place, depth+1)
	}
	return g.assigned(body, p, bindings, expression, depth+1)
}

// pair is a status a function answers a refusal with, and the codes it answers with it.
type pair struct {
	status int
	codes  []constant.Value
}

// paired is each status a call returns at statusAt with the codes it returns beside it at codeAt: a constant status with the codes its code can
// be, or both passed on from one call - assigned first or returned as it is, return decide(...) - followed six calls deep, so a refusal whose
// status was chosen further down is told with that status.
func (g *generator) paired(p *packages.Package, call *ast.CallExpr, statusAt, codeAt, depth int) []pair {
	code, declared := g.functions[fullName(typeutil.StaticCallee(p.TypesInfo, call))]
	if !declared || depth > 6 {
		return nil
	}
	body, in := code.declaration.Body, code.pkg
	var pairs []pair
	ast.Inspect(body, func(node ast.Node) bool {
		if _, isLiteral := node.(*ast.FuncLit); isLiteral {
			return false
		}
		returned, isReturn := node.(*ast.ReturnStmt)
		if !isReturn {
			return true
		}
		if handedOn, isCall := returnedCall(returned); isCall {
			pairs = append(pairs, g.paired(in, handedOn, statusAt, codeAt, depth+1)...)
			return true
		}
		if len(returned.Results) <= max(statusAt, codeAt) {
			return true
		}
		status, codes := returned.Results[statusAt], returned.Results[codeAt]
		if value := in.TypesInfo.Types[status].Value; value != nil {
			at, _ := constant.Int64Val(value)
			pairs = append(pairs, pair{status: int(at), codes: g.valuesOf(body, in, nil, codes, 0, depth)})
		} else if from, fromStatus, fromCode := sameCall(body, in, status, codes); from != nil {
			pairs = append(pairs, g.paired(in, from, fromStatus, fromCode, depth+1)...)
		}
		return true
	})
	return pairs
}

// returnedCall is the one call a return hands on as all its results, return decide(...), the way a function passes on another's status and code.
func returnedCall(returned *ast.ReturnStmt) (*ast.CallExpr, bool) {
	if len(returned.Results) != 1 {
		return nil, false
	}
	call, isCall := ast.Unparen(returned.Results[0]).(*ast.CallExpr)
	return call, isCall
}

// sameCall is the call two variables are assigned from in one statement - status, refusal := decide(...) - with their places among its results.
func sameCall(body *ast.BlockStmt, p *packages.Package, first, second ast.Expr) (*ast.CallExpr, int, int) {
	a, b := p.TypesInfo.ObjectOf(identOf(first)), p.TypesInfo.ObjectOf(identOf(second))
	if identOf(first) == nil || identOf(second) == nil || a == nil || b == nil {
		return nil, 0, 0
	}
	var found *ast.CallExpr
	firstAt, secondAt := -1, -1
	ast.Inspect(body, func(node ast.Node) bool {
		assignment, isAssignment := node.(*ast.AssignStmt)
		if found != nil || !isAssignment || len(assignment.Rhs) != 1 {
			return found == nil
		}
		call, isCall := ast.Unparen(assignment.Rhs[0]).(*ast.CallExpr)
		if !isCall {
			return true
		}
		firstAt, secondAt = -1, -1
		for i, left := range assignment.Lhs {
			if name, isName := left.(*ast.Ident); isName {
				switch p.TypesInfo.ObjectOf(name) {
				case a:
					firstAt = i
				case b:
					secondAt = i
				}
			}
		}
		if firstAt >= 0 && secondAt >= 0 {
			found = call
		}
		return found == nil
	})
	return found, firstAt, secondAt
}

// returned is the constants a call returns as its result at place: a function of the API's own, or a function literal a parameter was given.
func (g *generator) returned(p *packages.Package, bindings map[*types.Var]bound, call *ast.CallExpr, place, depth int) []constant.Value {
	body, in, called := (*ast.BlockStmt)(nil), p, map[*types.Var]bound{}
	if code, declared := g.functions[fullName(typeutil.StaticCallee(p.TypesInfo, call))]; declared {
		body, in = code.declaration.Body, code.pkg
		called = parametersBound(code, call.Args, func(argument ast.Expr) bound { return bound{value: p.TypesInfo.Types[argument].Value} })
	} else if parameter, isVariable := typeutil.Callee(p.TypesInfo, call).(*types.Var); isVariable && bindings[parameter].literal != nil {
		body, in = bindings[parameter].literal.Body, bindings[parameter].in
	}
	if body == nil || depth > 6 {
		return nil
	}
	var values []constant.Value
	ast.Inspect(body, func(node ast.Node) bool {
		if _, isLiteral := node.(*ast.FuncLit); isLiteral {
			return false
		}
		returned, isReturn := node.(*ast.ReturnStmt)
		switch {
		case !isReturn:
		case place < len(returned.Results) && len(returned.Results) > 1 || place == 0 && len(returned.Results) == 1:
			values = append(values, g.valuesOf(body, in, called, returned.Results[place], 0, depth)...)
		case len(returned.Results) == 1:
			values = append(values, g.valuesOf(body, in, called, returned.Results[0], place, depth)...)
		}
		return true
	})
	return values
}

func fullName(function *types.Func) string {
	if function == nil {
		return ""
	}
	return function.FullName()
}

func identOf(expression ast.Expr) *ast.Ident {
	ident, _ := ast.Unparen(expression).(*ast.Ident)
	return ident
}

// clause is the case of a switch on a variable that a call sits in: case invalidName, invalidDescription takes those of the codes the variable can
// hold; default every other one. A route whose variable can hold none of a case's codes never answers that case.
type clause struct {
	variable     types.Object
	names, other []constant.Value
	isDefault    bool
}

// of is the codes this case takes of every code the variable can hold.
func (c clause) of(codes []constant.Value) []constant.Value {
	var taken []constant.Value
	for _, code := range codes {
		named := slices.ContainsFunc(c.names, func(name constant.Value) bool { return constant.Compare(name, token.EQL, code) })
		other := slices.ContainsFunc(c.other, func(name constant.Value) bool { return constant.Compare(name, token.EQL, code) })
		if named || c.isDefault && !other {
			taken = append(taken, code)
		}
	}
	return taken
}

// clausesIn is, for every call inside a case of a switch on a variable, that case.
func clausesIn(body *ast.BlockStmt, info *types.Info) map[*ast.CallExpr]clause {
	clauses := map[*ast.CallExpr]clause{}
	ast.Inspect(body, func(node ast.Node) bool {
		switchStatement, isSwitch := node.(*ast.SwitchStmt)
		if !isSwitch || identOf(switchStatement.Tag) == nil || info.Uses[identOf(switchStatement.Tag)] == nil {
			return true
		}
		var every []constant.Value
		for _, statement := range switchStatement.Body.List {
			for _, name := range statement.(*ast.CaseClause).List {
				every = appendValue(every, info.Types[name].Value)
			}
		}
		for _, statement := range switchStatement.Body.List {
			c := clause{variable: info.Uses[identOf(switchStatement.Tag)], other: every, isDefault: statement.(*ast.CaseClause).List == nil}
			for _, name := range statement.(*ast.CaseClause).List {
				c.names = appendValue(c.names, info.Types[name].Value)
			}
			ast.Inspect(statement, func(inner ast.Node) bool {
				if call, isCall := inner.(*ast.CallExpr); isCall {
					clauses[call] = c
				}
				return true
			})
		}
		return true
	})
	return clauses
}

func appendValue(values []constant.Value, value constant.Value) []constant.Value {
	if value == nil {
		return values
	}
	return append(values, value)
}

func (r *route) operation(g *generator) map[string]any {
	summary, description := firstSentence(r.description), strings.Join(strings.Fields(r.description), " ")
	if r.access != "" {
		description += "\n\nAccess: " + r.access + r.alsoChecked() + "."
	}
	operation := map[string]any{"tags": []string{r.tag}, "summary": summary, "description": description, "responses": r.responses(g)}
	if r.access == "" {
		operation["security"] = []any{}
	}
	var parameters []any
	for _, value := range routeValue.FindAllStringSubmatch(r.path, -1) {
		parameters = append(parameters, map[string]any{"name": value[1], "in": "path", "required": true, "schema": pathSchemas[value[2]]})
	}
	for _, name := range r.query {
		parameters = append(parameters, map[string]any{"name": name, "in": "query", "schema": map[string]any{"type": "string"}})
	}
	for _, name := range r.lists {
		parameters = append(parameters, map[string]any{"name": name, "in": "query", "schema": map[string]any{"type": "array", "items": map[string]any{"type": "string"}}})
	}
	if len(parameters) > 0 {
		operation["parameters"] = parameters
	}
	switch {
	case r.request != nil:
		operation["requestBody"] = map[string]any{"required": true, "content": map[string]any{"application/json": map[string]any{"schema": g.schema(r.request)}}}
	case len(r.form) > 0:
		fields := map[string]any{}
		for _, name := range r.form {
			fields[name] = map[string]any{"type": "string"}
		}
		if _, file := fields["file"]; file {
			fields["file"] = map[string]any{"type": "string", "format": "binary"}
		}
		operation["requestBody"] = map[string]any{"required": true, "content": map[string]any{"multipart/form-data": map[string]any{"schema": map[string]any{"type": "object", "properties": fields}}}}
	}
	return operation
}

// alsoChecked is the permissions the route's rule checks beyond its gate's, as its access line names them: a route gated by ReadProject that
// records a purchase checks RecordEntries too (redix-api #76 row 482).
func (r *route) alsoChecked() string {
	checks := slices.DeleteFunc(slices.Clone(r.checks), func(name string) bool { return name == r.gate })
	if len(checks) == 0 {
		return ""
	}
	sort.Strings(checks)
	return "; its rule also checks " + strings.Join(checks, ", ")
}

// path is the route's path as OpenAPI writes it, its values without their constraints: "/projects/{projectId}".
func (r *route) openPath() string { return routeValue.ReplaceAllString(r.path, "{$1}") }

var routeValue = regexp.MustCompile(`\{(\w+)(?::(guid|int))?}`)

// pathSchemas is a path value's schema by the type its route gives it, each one routeValue reads: any text, a GUID or a whole number.
var pathSchemas = map[string]map[string]any{"": {"type": "string"}, "guid": {"type": "string", "format": "uuid"}, "int": {"type": "integer"}}

func (r *route) responses(g *generator) map[string]any {
	responses := map[string]any{}
	for status, answer := range r.answers {
		response := map[string]any{"description": statusText(status)}
		if status == 200 && len(r.reasons) > 0 {
			sort.Strings(r.reasons)
			response["description"] = "OK. Refused per row: " + strings.Join(r.reasons, ", ") + "."
		}
		if answer != nil {
			response["content"] = map[string]any{"application/json": map[string]any{"schema": g.schema(answer)}}
		}
		responses[strconv.Itoa(status)] = response
	}
	if _, answered := r.answers[200]; len(r.contentTypes) > 0 && !answered {
		content := map[string]any{}
		for _, contentType := range r.contentTypes {
			schema := map[string]any{"type": "string", "format": "binary"}
			switch {
			case strings.HasPrefix(contentType, "text/"):
				schema = map[string]any{"type": "string"}
			case contentType == "application/json":
				schema = map[string]any{}
			}
			content[contentType] = map[string]any{"schema": schema}
		}
		responses["200"] = map[string]any{"description": statusText(200), "content": content}
	}
	if len(responses) == 0 {
		responses["200"] = map[string]any{"description": statusText(200)}
	}
	for status, codes := range r.refusals {
		sort.Strings(codes)
		description := "Refused, with problem details."
		if len(codes) > 0 {
			description = "Refused: " + strings.Join(codes, ", ") + "."
		}
		responses[strconv.Itoa(status)] = map[string]any{"description": description, "content": problemContent}
	}
	responses["default"] = map[string]any{"description": "Problem details, with the failure's code and trace id (redix-api #150).", "content": problemContent}
	return responses
}

var problemContent = map[string]any{"application/problem+json": map[string]any{"schema": map[string]any{"$ref": "#/components/schemas/problem"}}}

// statusTexts says what an answer's status means where its number alone does not.
var statusTexts = map[int]string{200: "OK.", 201: "Created.", 202: "Accepted; the work goes on after the answer.", 204: "Done; nothing to answer."}

func statusText(status int) string { return cmp.Or(statusTexts[status], strconv.Itoa(status)+".") }

// firstSentence is a doc comment's first sentence, which says what the route does.
func firstSentence(doc string) string {
	doc = strings.Join(strings.Fields(doc), " ")
	if end := strings.Index(doc, ". "); end >= 0 {
		return doc[:end+1]
	}
	return doc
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
