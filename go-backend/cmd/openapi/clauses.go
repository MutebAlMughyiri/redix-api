// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package main

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"slices"
)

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
