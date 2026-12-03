// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure_test

import (
	"encoding/json/v2"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
)

// redix-api #193 R15, R20: nothing of a template is written in the code. No main category, item, column set, column or list is named by it, but what
// a new project starts with, in start.go alone (R12); a column's key is nobody's literal; and a database just made holds none of them.
func TestR193_R15_R20_NothingOfATemplateIsWrittenInTheCode(t *testing.T) {
	names := namesOfTheTables(t)
	for path, file := range sources(t) {
		ast.Inspect(file, func(node ast.Node) bool {
			switch node := node.(type) {
			case *ast.BasicLit:
				if text, _ := strconv.Unquote(node.Value); node.Kind == token.STRING && slices.Contains(names, text) && !strings.HasSuffix(path, "/structure/start.go") {
					t.Errorf("%s names %s", path, text)
				}
			case *ast.BinaryExpr:
				if _, isLiteral := node.Y.(*ast.BasicLit); isLiteral && (node.Op == token.EQL || node.Op == token.NEQ) && isKeyOfAColumn(node.X) {
					t.Errorf("%s compares a column's key to one written in the code", path)
				}
			}
			return true
		})
	}
	a := testapi.New(t)
	for _, table := range []string{"categories", "items", "item_tables", "column_sets", "set_columns", "lists", "list_choices"} {
		if got := a.Count("SELECT count(*) FROM " + table); got != 0 {
			t.Errorf("a new database holds %d %s", got, table)
		}
	}
}

// namesOfTheTables are the main categories, items, column sets, columns, lists and choices of a project's tables, but the names of the date and the
// amount, which are fixed (R7).
func namesOfTheTables(t *testing.T) []string {
	t.Helper()
	written, err := os.ReadFile("../testapi/tables.json")
	if err != nil {
		t.Fatal(err)
	}
	type named struct{ Name, Holds string }
	var tables struct {
		Categories []struct {
			Name  string
			Items []named
		}
		ColumnSets []struct {
			Name    string
			Columns []named
		}
		Lists []struct {
			Name    string
			Choices []named
		}
	}
	if err := json.Unmarshal(written, &tables, json.MatchCaseInsensitiveNames(true)); err != nil {
		t.Fatal(err)
	}
	var names []string
	keep := func(name string, rows []named) {
		names = append(names, name)
		for _, row := range rows {
			if row.Holds != "entryDate" && row.Holds != "entryAmount" {
				names = append(names, row.Name)
			}
		}
	}
	for _, category := range tables.Categories {
		keep(category.Name, category.Items)
	}
	for _, set := range tables.ColumnSets {
		keep(set.Name, set.Columns)
	}
	for _, list := range tables.Lists {
		keep(list.Name, list.Choices)
	}
	if len(names) < 40 {
		t.Fatalf("the tables' names: %q", names)
	}
	return names
}

// sources is every Go file the server is built from, by its path.
func sources(t *testing.T) map[string]*ast.File {
	t.Helper()
	files := map[string]*ast.File{}
	for _, root := range []string{"../../internal", "../../web", "../../cmd"} {
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			path = filepath.ToSlash(path)
			if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || strings.Contains(path, "/testapi/") {
				return err
			}
			files[path], err = parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(files) < 100 {
		t.Fatalf("%d files read", len(files))
	}
	return files
}

// isKeyOfAColumn says whether expression is the key of a column, or what an answer calls a columnKey.
func isKeyOfAColumn(expression ast.Expr) bool {
	selected, isSelector := expression.(*ast.SelectorExpr)
	if !isSelector {
		return false
	}
	owner, isNamed := selected.X.(*ast.Ident)
	return selected.Sel.Name == "ColumnKey" || isNamed && owner.Name == "column" && selected.Sel.Name == "Key"
}
