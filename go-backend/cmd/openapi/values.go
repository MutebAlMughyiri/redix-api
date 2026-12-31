// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package main

import (
	"go/ast"
	"go/constant"
	"go/types"

	"golang.org/x/tools/go/packages"
	"golang.org/x/tools/go/types/typeutil"
)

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

func appendValue(values []constant.Value, value constant.Value) []constant.Value {
	if value == nil {
		return values
	}
	return append(values, value)
}
