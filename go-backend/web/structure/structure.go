// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// structureShown is the project's lines as Items shows them (UC-012, redix-api #196 R1, R4, G12): every line - a main category with its items, or
// an item standing alone - in the order of the periodic report, and the search typed.
type structureShown struct {
	all  []structure.LineView
	text string
}

// itemsSides are the sides Items shows, in the order of the periodic report: the partners' equity last, holding the built-in items alone (redix-api
// #226 D0).
var itemsSides = []structure.Side{structure.Expenses, structure.Revenue, structure.PartnersEquity}

// lines is a side's lines, each with all its items.
func (s structureShown) lines(side structure.Side) []structure.LineView {
	return slices.DeleteFunc(slices.Clone(s.all), func(line structure.LineView) bool { return line.Side != side })
}

// shownLines is a side's lines as Items shows them, in the order of the periodic report: each main category as shell.SearchGroup keeps a group, every
// item while its own name holds the search, an empty one too, otherwise the items whose name holds it (R4, G12, redix-api #225 row 596).
func (s structureShown) shownLines(side structure.Side) []structure.LineView {
	var shown []structure.LineView
	for _, line := range s.lines(side) {
		var shows bool
		if line.Items, shows = shell.SearchGroup(s.text, line.Name, line.Items, func(item structure.ItemView) string { return item.Name }); shows {
			shown = append(shown, line)
		}
	}
	return shown
}

// mayMove says whether the rows move: for whoever holds needs, the permission their order asks (redix-api #208 R3), while the whole list shows, since
// an order names every row of its list.
func (s structureShown) mayMove(p shell.Page, needs access.Permission) bool {
	return p.Refusal(needs) == "" && s.text == ""
}

// movesOn says whether side's lines, its categories and the items standing alone, move, as mayMove says under EditCategories, which their order
// asks (findings row 675), but the partners' equity's: the built-in items keep their places (redix-api #226 G2).
func (s structureShown) movesOn(p shell.Page, side structure.Side) bool {
	return s.mayMove(p, access.EditCategories) && side != structure.PartnersEquity
}

// itemMoves says whether an item's row moves: one standing alone as its side's lines do, one in a category among its items under EditItems,
// which their order asks.
func (s structureShown) itemMoves(p shell.Page, item structure.ItemView, standsAlone bool) bool {
	if standsAlone {
		return s.movesOn(p, item.Side)
	}
	return s.mayMove(p, access.EditItems) && item.Side != structure.PartnersEquity
}

// itemRefusal is why p's caller may not change item as needs allows, "" while they may: a built-in item changes only by its tables (redix-api #226
// G2), as the rule refuses it, then the permission, as p.refusal says it.
func itemRefusal(p shell.Page, item structure.ItemView, needs access.Permission) string {
	if item.BuiltIn != structure.NotBuiltIn {
		return p.Words.Of(translations.CategoriesBuiltInItem)
	}
	return p.Refusal(needs)
}

// itemDeletionRefusal is why p's caller may not delete item, "" while they may: as itemRefusal says, then while it holds a table, which is deleted
// first (the owner, 26 Dec 2026).
func itemDeletionRefusal(p shell.Page, item structure.ItemView) string {
	if refusal := itemRefusal(p, item, access.DeleteItems); refusal != "" || len(item.Tables) == 0 {
		return refusal
	}
	return p.Words.Of(translations.CategoriesItemHasTables)
}

// categoryOf is the main category with categoryID.
func (s structureShown) categoryOf(categoryID uuid.UUID) (structure.LineView, bool) {
	at := slices.IndexFunc(s.all, func(line structure.LineView) bool { return line.ID == categoryID && !line.StandsAlone })
	if at < 0 {
		return structure.LineView{}, false
	}
	return s.all[at], true
}

// itemOf is the item with itemID and the line holding it.
func (s structureShown) itemOf(itemID uuid.UUID) (structure.ItemView, structure.LineView, bool) {
	for _, line := range s.all {
		if at := slices.IndexFunc(line.Items, func(item structure.ItemView) bool { return item.ID == itemID }); at >= 0 {
			return line.Items[at], line, true
		}
	}
	return structure.ItemView{}, structure.LineView{}, false
}

// categoriesFor are the main categories of a side, which an item of it may be in (D19).
func (s structureShown) categoriesFor(side structure.Side) []structure.LineView {
	return slices.DeleteFunc(s.lines(side), func(line structure.LineView) bool { return line.StandsAlone })
}

// itemLine is what an item's row says under its name: that it stands alone when it does, then how many tables it has, or that it is disabled.
func itemLine(p shell.Page, item structure.ItemView, standsAlone bool) string {
	alone, tables := "", p.Words.Of(translations.ReportsTablesCount, strconv.Itoa(len(item.Tables)))
	if standsAlone {
		alone = p.Words.Of(translations.CategoriesStandsAlone)
	}
	if !item.IsActive {
		tables = p.Words.Of(translations.CategoriesDisabled)
	}
	return shell.PartsLine(alone, tables)
}

// structureOf is the project's lines with the search text, read through structure.ListOf, the rule the app's route answers. The error is the
// database's.
func (s site) structureOf(ctx context.Context, p shell.Page, text string) (structureShown, error) {
	all, err := structure.ListOf(ctx, s.Database.Queries(), p.Project.ID, p.Caller.Language)
	return structureShown{all: all, text: strings.TrimSpace(text)}, err
}

// itemsTab is Items in its tab (UC-012, redix-api #196 R1, R3, R4), for whoever shapes the project's structure.
func (s site) itemsTab(r *http.Request, p shell.Page) (templ.Component, error) {
	shown, err := s.structureOf(r.Context(), p, r.URL.Query().Get("text"))
	return itemsList(p, shown, ""), err
}
