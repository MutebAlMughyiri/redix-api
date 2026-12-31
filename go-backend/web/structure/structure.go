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
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/contracts"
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

// categoryActs are what a category's forms and actions keep, each through the rule the app's route runs.
var categoryActs = map[string]func(c changes.Change, categoryID uuid.UUID, r *http.Request) error{
	"rename": func(c changes.Change, categoryID uuid.UUID, r *http.Request) error {
		return structure.RenameCategory(c, categoryID, r.PostFormValue("name"))
	},
	"disable": func(c changes.Change, categoryID uuid.UUID, _ *http.Request) error {
		return structure.ActivateCategory(c, categoryID, false)
	},
	"enable": func(c changes.Change, categoryID uuid.UUID, _ *http.Request) error {
		return structure.ActivateCategory(c, categoryID, true)
	},
	"delete": func(c changes.Change, categoryID uuid.UUID, _ *http.Request) error {
		return structure.DeleteCategory(c, categoryID)
	},
}

// itemActs are what an item's forms and actions keep, each through the rule the app's route runs.
var itemActs = map[string]func(c changes.Change, itemID uuid.UUID, r *http.Request) error{
	"rename": func(c changes.Change, itemID uuid.UUID, r *http.Request) error {
		return structure.RenameItem(c, itemID, r.PostFormValue("name"))
	},
	"side": func(c changes.Change, itemID uuid.UUID, r *http.Request) error {
		return structure.ChangeItemSide(c, itemID, typedItem(r.PostForm).Side)
	},
	"category": func(c changes.Change, itemID uuid.UUID, r *http.Request) error {
		return structure.MoveItem(c, itemID, typedItem(r.PostForm).CategoryID)
	},
	"disable": func(c changes.Change, itemID uuid.UUID, _ *http.Request) error {
		return structure.ActivateItem(c, itemID, false)
	},
	"enable": func(c changes.Change, itemID uuid.UUID, _ *http.Request) error {
		return structure.ActivateItem(c, itemID, true)
	},
	"delete": func(c changes.Change, itemID uuid.UUID, _ *http.Request) error {
		return structure.DeleteItem(c, itemID)
	},
}

// structureNeeds is the permission each of a category's and an item's actions asks, by kind and action (redix-api #208 R3).
var structureNeeds = map[string]access.Permission{
	"category.add": access.AddCategories, "category.rename": access.EditCategories, "category.disable": access.DisableCategories,
	"category.enable": access.DisableCategories, "category.delete": access.DeleteCategories, "item.add": access.AddItems,
	"item.rename": access.EditItems, "item.side": access.EditItems, "item.category": access.EditItems,
	"item.disable": access.DisableItems, "item.enable": access.DisableItems, "item.delete": access.DeleteItems,
}

// popupForms are the actions a popup's form posts; the others are pressed in a row's ⋮.
var popupForms = []string{"add", "rename", "side", "category", "delete"}

// keepStructure keeps what a category's or an item's form or action asks, through the rule the app's route runs, in one change, and answers as
// drawItems says. Refused, the popup's form says why in the app's words, or Items above its lines for an action of a row's ⋮. A new category is POST
// /structure/category/new/add, a new item POST /structure/item/new/add. 404 for an action there is none of, or for one the project does not hold.
func (s site) keepStructure(w http.ResponseWriter, r *http.Request, p shell.Page) {
	if !s.Shapes(w, r, p, structureNeeds[r.PathValue("kind")+"."+r.PathValue("action")]) {
		return
	}
	shown, err := s.structureOf(r.Context(), p, "")
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	kind, action := r.PathValue("kind"), r.PathValue("action")
	id, _ := uuid.Parse(r.PathValue("id"))
	category, categoryFound := shown.categoryOf(id)
	item, line, itemFound := shown.itemOf(id)
	categoryAct, itemAct := categoryActs[action], itemActs[action]
	adding := action == "add" && r.PathValue("id") == "new" && (kind == "category" || kind == "item")
	if !adding && (kind != "category" || !categoryFound || categoryAct == nil) && (kind != "item" || !itemFound || itemAct == nil) {
		http.NotFound(w, r)
		return
	}
	typed := typedItem(r.PostForm)
	answer, err := s.Shape(r, p, "categories", func(c changes.Change) error {
		switch {
		case adding && kind == "category":
			added, err := structure.CreateCategory(c, typed.Name, typed.Side)
			id = added.ID
			return err
		case adding:
			added, err := contracts.CreateSheet(c, contracts.NewSheet{NewItem: typed})
			id = added.ID
			return err
		case kind == "category":
			return categoryAct(c, id, r)
		}
		return itemAct(c, id, r)
	})
	inPopup := slices.Contains(popupForms, action)
	switch {
	case err != nil:
		shell.Failed(w, r, err)
	case answer.Refusal != "" && inPopup:
		shell.Draw(w, r, http.StatusOK, refusedForm(p, r, shown, category, item, line, answer))
	default:
		s.drawItems(w, r, p, answer.Refusal, inPopup)
	}
}

// drawItems answers a change to the structure with Items drawn again, why it was refused at its top: a popup's change kept closes its popup, Items
// beside it.
func (s site) drawItems(w http.ResponseWriter, r *http.Request, p shell.Page, refusal string, fromPopup bool) {
	shown, err := s.structureOf(r.Context(), p, "")
	switch {
	case err != nil:
		shell.Failed(w, r, err)
	case fromPopup:
		shell.Draw(w, r, http.StatusOK, shell.PopupClosed(), shell.ContentBeside(p, "items", itemsList(p, shown, "")))
	default:
		shell.Draw(w, r, http.StatusOK, itemsList(p, shown, refusal))
	}
}

// reorderStructure keeps the order a drag or Alt+Up and Alt+Down left a side's lines in on Items (POST /structure/reorder), or a category's items
// (POST /structure/category/{id}/reorder), through structure.ReorderLines and structure.ReorderItems (redix-api #174 D1), and draws Items again;
// refused, it says why above the lines.
func (s site) reorderStructure(w http.ResponseWriter, r *http.Request, p shell.Page) {
	needs := access.EditCategories
	if r.PathValue("id") != "" {
		needs = access.EditItems
	}
	if !s.Shapes(w, r, p, needs) {
		return
	}
	categoryID, err := uuid.Parse(r.PathValue("id"))
	ofItems := r.PathValue("id") != ""
	if ofItems && err != nil {
		http.NotFound(w, r)
		return
	}
	answer, err := s.Shape(r, p, "categories", func(c changes.Change) error {
		if ofItems {
			return structure.ReorderItems(c, categoryID, shell.PostedIDs(r))
		}
		return structure.ReorderLines(c, shell.PostedIDs(r))
	})
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	s.drawItems(w, r, p, answer.Refusal, false)
}

// reorderRows moves a row of a list among its own, dragged or with Alt+Up and Alt+Down, as the app's ReorderableListView does (redix-api #174
// D1), and keeps the new order through the page its list names in data-reorder; a row that moves is draggable and has an id, data-id; a list's
// other rows stay. A row naming in data-move where it is kept may also be dropped into another list naming its owner in data-item, last among
// its rows, and is kept there through that page, its answer in the popup (redix-api #200 R5). Other keys go on to the list's own. A constant of
// our own, holding no person's data.
const reorderRows = `const movable = event.target.closest ? event.target.closest('[draggable=true]') : null; ` +
	`const keep = (list, focus) => htmx.ajax('POST', list.dataset.reorder, {target: '[id=\'web.content\']', values: {ids: [...list.children].filter(row => row.dataset.id).map(row => row.dataset.id).join(',')}}).then(() => { const again = focus && document.getElementById(focus); if (again) again.focus() }); ` +
	`if (event.type === 'keydown' && event.altKey && movable && (event.key === 'ArrowUp' || event.key === 'ArrowDown')) { event.preventDefault(); ` +
	`const beside = event.key === 'ArrowUp' ? movable.previousElementSibling : movable.nextElementSibling; if (!beside || !beside.dataset.id) return; ` +
	`movable.parentElement.insertBefore(movable, event.key === 'ArrowUp' ? beside : beside.nextElementSibling); keep(movable.parentElement, event.target.id); return } ` +
	`if (event.type.startsWith('drag') || event.type === 'drop') { ` +
	`if (event.type === 'dragstart') { this.dragged = movable; this.from = movable && movable.parentElement; if (movable) event.dataTransfer.effectAllowed = 'move'; return } ` +
	`const dragged = this.dragged; if (!dragged) return; ` +
	`if (event.type === 'dragend') { this.dragged = null; if (dragged.parentElement === this.from) keep(dragged.parentElement, ''); ` +
	`else htmx.ajax('POST', dragged.dataset.move, {target: '[id=\'web.popup\']', values: {item: dragged.parentElement.dataset.item}}); return } ` +
	`event.preventDefault(); let over = event.target.closest('[data-id]'); while (over && over.parentElement !== dragged.parentElement) over = over.parentElement.closest('[data-id]'); ` +
	`if (over && over !== dragged) { const box = over.getBoundingClientRect(); dragged.parentElement.insertBefore(dragged, event.clientY < box.top + box.height / 2 ? over : over.nextElementSibling) } ` +
	`const into = !over && dragged.dataset.move ? event.target.closest('[data-item]') : null; ` +
	`if (into && into !== dragged.parentElement) into.insertBefore(dragged, [...into.children].find(row => !row.dataset.id) || null); return } `
