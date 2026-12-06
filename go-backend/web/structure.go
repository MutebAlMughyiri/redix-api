// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/contracts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
)

// structureShown is the project's lines as Main categories and Items show them (UC-012, redix-api #196 R1, R4, G12): every line - a main category
// with its items, or an item standing alone - in the order of the periodic report, and the search Items typed.
type structureShown struct {
	all  []structure.LineView
	text string
}

// sides are the two sides of the report, revenue or not, in the order the pages show them.
var sides = []bool{false, true}

// sideName is a side's name as ids and forms write it, and sideWord its word.
func sideName(isRevenue bool) string {
	if isRevenue {
		return "revenue"
	}
	return "expenses"
}

func sideWord(isRevenue bool) string { return wordOf("categories.side", sideName(isRevenue)) }

// lines is a side's lines, each with all its items.
func (s structureShown) lines(isRevenue bool) []structure.LineView {
	return slices.DeleteFunc(slices.Clone(s.all), func(line structure.LineView) bool { return line.IsRevenue != isRevenue })
}

// items is a side's lines as Items groups them: each main category with the items whose name holds the search, all of them while nothing is
// searched; then the items standing alone that hold it, together under «بلا تصنيف رئيسي» (R4).
func (s structureShown) items(isRevenue bool) (categories []structure.LineView, alone structure.LineView) {
	alone = structure.LineView{StandsAlone: true, IsRevenue: isRevenue, IsActive: true}
	for _, line := range s.lines(isRevenue) {
		found := slices.DeleteFunc(slices.Clone(line.Items), func(item structure.ItemView) bool { return !searchHolds(s.text, line.Name, item.Name) })
		switch {
		case line.StandsAlone:
			alone.Items = append(alone.Items, found...)
		case len(found) > 0 || s.text == "":
			line.Items = found
			categories = append(categories, line)
		}
	}
	return categories, alone
}

// mayMove says whether the rows move: for whoever may shape the structure, while the whole list shows, since an order names every row of its list.
func (s structureShown) mayMove(p page) bool { return p.mayShape() && s.text == "" }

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
func (s structureShown) categoriesFor(isRevenue bool) []structure.LineView {
	return slices.DeleteFunc(s.lines(isRevenue), func(line structure.LineView) bool { return line.StandsAlone })
}

// wordOf is the word key prefix names name by, its first letter capitalized: "columns.type" and "text", columns.typeText (findings row 386).
func wordOf(prefix, name string) string { return prefix + strings.ToUpper(name[:1]) + name[1:] }

// categoryLine is what a category's row says under its name, as the app's card does: how many items it holds, or that it is disabled.
func categoryLine(p page, category structure.LineView) string {
	if !category.IsActive {
		return p.words.Of("categories.disabled")
	}
	return p.words.Of("categories.items") + ": " + strconv.Itoa(len(category.Items))
}

// itemLine is what an item's row says under its name, as the app's row does: how many tables it has, or that it is disabled.
func itemLine(p page, item structure.ItemView) string {
	if !item.IsActive {
		return p.words.Of("categories.disabled")
	}
	return p.words.Of("reports.tablesCount", strconv.Itoa(len(item.Tables)))
}

// structureOf is the project's lines with the search text, read through structure.ListOf, the rule the app's route answers. The error is the
// database's.
func (s site) structureOf(ctx context.Context, p page, text string) (structureShown, error) {
	all, err := structure.ListOf(ctx, s.Database.Queries(), p.project.ID)
	return structureShown{all: all, text: strings.TrimSpace(text)}, err
}

// categoriesTab is Main categories in its tab (UC-012, redix-api #196 R4), for whoever shapes the project's structure.
func (s site) categoriesTab(r *http.Request, p page) (templ.Component, error) {
	shown, err := s.structureOf(r.Context(), p, "")
	return categoriesList(p, shown, ""), err
}

// itemsTab is Items in its tab (UC-012, redix-api #196 R1, R3), for whoever shapes the project's structure.
func (s site) itemsTab(r *http.Request, p page) (templ.Component, error) {
	shown, err := s.structureOf(r.Context(), p, r.URL.Query().Get("text"))
	return itemsList(p, shown, ""), err
}

// setupList is the setup page in front drawn again, Items or Main categories, once a category, an item or a table changed, and why its change was
// refused.
func setupList(p page, shown structureShown, refusal string) templ.Component {
	if p.view.Active == "items" {
		return itemsList(p, shown, refusal)
	}
	return categoriesList(p, shown, refusal)
}

// itemTables is itemID's tables as its popup lists them, through entries.ItemTablesOf, the rule the app's route answers. The error is the
// database's.
func (s site) itemTables(ctx context.Context, p page, itemID uuid.UUID) ([]entries.ItemTableView, error) {
	tables, err := entries.ItemTablesOf(changes.Change{Ctx: ctx, Q: s.Database.Queries(), ProjectID: p.project.ID}, itemID, p.caller.Access)
	if errors.Is(err, changes.NotFound) {
		return nil, nil
	}
	return tables, err
}

// structureRecord is what shows the category or the item with id, as shown holds it: a category's details panel, an item's popup (the owner,
// 7 Dec 2026); found false for none of them. The error is the database's.
func (s site) structureRecord(ctx context.Context, p page, shown structureShown, id uuid.UUID, answer said) (templ.Component, bool, error) {
	if category, found := shown.categoryOf(id); found {
		return categoryPanel(p, category, answer), true, nil
	}
	item, line, found := shown.itemOf(id)
	if !found {
		return templ.NopComponent, false, nil
	}
	tables, err := s.itemTables(ctx, p, id)
	return itemPopup(p, item, line, tables, answer), true, err
}

// structureDetails is a category in the details panel (GET /details/structure/category/{id}): what it is, and, for whoever may shape the structure,
// what may be done to it, each form in the popup (R10). Delete is asked first in the panel (asking=delete). 404 without ManageStructure, or for one
// the project does not hold.
func (s site) structureDetails(w http.ResponseWriter, r *http.Request) {
	p, ok := s.shaper(w, r)
	if !ok {
		return
	}
	shown, err := s.structureOf(r.Context(), p, "")
	id, _ := uuid.Parse(r.PathValue("id"))
	category, found := shown.categoryOf(id)
	if answeredFound(w, r, found, err) {
		draw(w, r, http.StatusOK, categoryPanel(p, category, said{asking: r.URL.Query().Get("asking")}))
	}
}

// itemAsking is a form of an item's, as the app's dialogs ask it: its title, and which of its parts it asks.
type itemAsking struct {
	title, save          string
	name, side, category bool
}

// itemAskings are an item's forms by what they ask: a new item - its name, its side and its main category, its tables added afterwards, one popup each
// (redix-api #196 R1) -, its Rename, its Change side, and the main category it is in.
var itemAskings = map[string]itemAsking{
	"add":      {title: "items.new", save: "items.new", name: true, side: true, category: true},
	"rename":   {title: "categories.rename", save: "categories.save", name: true},
	"side":     {title: "categories.changeSide", save: "categories.save", side: true},
	"category": {title: "categories.mainCategory", save: "categories.save", category: true},
}

// structurePopup is a category's or an item's popup (GET /popup/structure/{kind}/{id}, R10): New main category (category/new) and a category's
// Rename (asking=rename); an item itself, as its row opens it (the owner, 7 Dec 2026), New item (item/new), in a category when one is named, drawn
// again as its side changes, and an item's Rename, Change side and Main category (asking). 404 without ManageStructure, or for one the project does
// not hold.
func (s site) structurePopup(w http.ResponseWriter, r *http.Request) {
	p, ok := s.shaper(w, r)
	if !ok {
		return
	}
	shown, err := s.structureOf(r.Context(), p, "")
	kind, asking, isNew := r.PathValue("kind"), r.Form.Get("asking"), r.PathValue("id") == "new"
	id, _ := uuid.Parse(r.PathValue("id"))
	category, categoryFound := shown.categoryOf(id)
	item, line, itemFound := shown.itemOf(id)
	switch {
	case err != nil:
		failed(w)
	case kind == "category" && (isNew || (categoryFound && asking == "rename")):
		draw(w, r, http.StatusOK, categoryForm(p, category, said{}))
	case kind == "item" && itemFound && asking == "":
		if record, _, err := s.structureRecord(r.Context(), p, shown, id, said{}); answeredFound(w, r, true, err) {
			draw(w, r, http.StatusOK, record)
		}
	case kind == "item" && isNew:
		draw(w, r, http.StatusOK, newItemForm(p, shown, r.Form, said{}))
	case kind == "item" && itemFound && itemAskings[asking].save == "categories.save":
		draw(w, r, http.StatusOK, itemForm(p, shown, line, item, asking, said{}))
	default:
		http.NotFound(w, r)
	}
}

// newItemForm is New item as form typed it: its side, the side of the category it was opened in (R19), and the category among those of its side.
func newItemForm(p page, shown structureShown, form url.Values, answer said) templ.Component {
	typed := typedItem(form)
	category, found := shown.categoryOf(typed.CategoryID)
	if found && !form.Has("side") && category.IsRevenue {
		typed.Type = structure.Revenue
	}
	if category.IsRevenue != typed.Type.IsRevenue() {
		category = structure.LineView{}
	}
	return itemForm(p, shown, category, structure.ItemView{Name: typed.Name, Type: typed.Type}, "add", answer)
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
		return structure.ChangeItemSide(c, itemID, typedItem(r.PostForm).Type)
	},
	"category": func(c changes.Change, itemID uuid.UUID, r *http.Request) error {
		return structure.MoveItem(c, itemID, typedItem(r.PostForm).CategoryID)
	},
	"percentages": func(c changes.Change, itemID uuid.UUID, r *http.Request) error {
		return structure.SetTablePercentages(c, itemID, r.PostFormValue("held") == "on")
	},
	"disable": func(c changes.Change, itemID uuid.UUID, _ *http.Request) error {
		return structure.ActivateItem(c, itemID, false)
	},
	"enable": func(c changes.Change, itemID uuid.UUID, _ *http.Request) error {
		return structure.ActivateItem(c, itemID, true)
	},
}

// popupForms are the actions a popup's form posts; the others are pressed in a category's panel or an item's popup.
var popupForms = []string{"add", "rename", "side", "category"}

// typedItem is the item a form typed: its name, its side and the main category it goes into.
func typedItem(form url.Values) structure.NewItem {
	typed := structure.NewItem{Name: form.Get("name")}
	typed.Type, _ = structure.ItemTypeNamed(form.Get("side"))
	typed.CategoryID, _ = uuid.Parse(form.Get("category"))
	return typed
}

// keepStructure keeps what a category's or an item's form or action asks, through the rule the app's route runs, in one change, and answers as
// drawKept says. Refused, the form, the panel or the item's popup says why in the app's words. A new category is POST
// /structure/category/new/add, a new item POST /structure/item/new/add. 404 for an action there is none of, or for one the project does not hold.
func (s site) keepStructure(w http.ResponseWriter, r *http.Request) {
	p, ok := s.shaper(w, r)
	if !ok {
		return
	}
	shown, err := s.structureOf(r.Context(), p, "")
	if err != nil {
		failed(w)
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
	answer, err := s.shape(r, p, "categories", func(c changes.Change) error {
		switch {
		case adding && kind == "category":
			added, err := structure.CreateCategory(c, typed.Name, r.PostFormValue("side") == sideName(true))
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
		failed(w)
	case answer.refusal != "" && inPopup:
		draw(w, r, http.StatusOK, refusedForm(p, r, shown, category, item, line, answer))
	case answer.refusal != "":
		if record, _, err := s.structureRecord(r.Context(), p, shown, id, answer); answeredFound(w, r, true, err) {
			draw(w, r, http.StatusOK, record)
		}
	default:
		s.drawKept(w, r, p, id, inPopup)
	}
}

// drawKept answers a change kept to id, a category, an item or an item's table, with the setup page in front beside it: an item, or the item a table
// is of, in the popup, the details panel emptied beside it so no category there shows its count from before (the owner, 7 Dec 2026); a category in
// the details panel, a popup's change closing its popup; the page alone once what was kept is gone.
func (s site) drawKept(w http.ResponseWriter, r *http.Request, p page, id uuid.UUID, fromPopup bool) {
	shown, err := s.structureOf(r.Context(), p, "")
	record, found, recordErr := s.structureRecord(r.Context(), p, shown, id, said{})
	_, _, isItem := shown.itemOf(id)
	switch {
	case errors.Join(err, recordErr) != nil:
		failed(w)
	case isItem:
		draw(w, r, http.StatusOK, record, setupBeside(p, shown), besidePanel(templ.NopComponent))
	case fromPopup && found:
		draw(w, r, http.StatusOK, popupClosed(), setupBeside(p, shown), besidePanel(record))
	case fromPopup:
		draw(w, r, http.StatusOK, popupClosed(), setupBeside(p, shown))
	case found:
		draw(w, r, http.StatusOK, record, setupBeside(p, shown))
	default:
		draw(w, r, http.StatusOK, setupBeside(p, shown))
	}
}

// refusedForm is a refused popup's form as typed, saying why.
func refusedForm(p page, r *http.Request, shown structureShown, category structure.LineView, item structure.ItemView, line structure.LineView, answer said) templ.Component {
	action, typed := r.PathValue("action"), typedItem(r.PostForm)
	switch {
	case r.PathValue("kind") == "category":
		category.Name, category.IsRevenue = typed.Name, cmp.Or(r.PostFormValue("side"), sideName(category.IsRevenue)) == sideName(true)
		return categoryForm(p, category, answer)
	case action == "add":
		return newItemForm(p, shown, r.PostForm, answer)
	}
	item.Name = cmp.Or(typed.Name, item.Name)
	return itemForm(p, shown, line, item, action, answer)
}

// reorderStructure keeps the order a drag or Alt+Up and Alt+Down left a side's lines in on Main categories (POST /structure/reorder), or a category's
// items on Items (POST /structure/category/{id}/reorder), through structure.ReorderLines and structure.ReorderItems (redix-api #174 D1), and draws the
// page again; refused, it says why above the rows.
func (s site) reorderStructure(w http.ResponseWriter, r *http.Request) {
	p, ok := s.shaper(w, r)
	if !ok {
		return
	}
	categoryID, err := uuid.Parse(r.PathValue("id"))
	ofItems := r.PathValue("id") != ""
	if ofItems && err != nil {
		http.NotFound(w, r)
		return
	}
	answer, err := s.shape(r, p, "categories", func(c changes.Change) error {
		if ofItems {
			return structure.ReorderItems(c, categoryID, postedIDs(r))
		}
		return structure.ReorderLines(c, postedIDs(r))
	})
	shown, readErr := s.structureOf(r.Context(), p, "")
	switch {
	case errors.Join(err, readErr) != nil:
		failed(w)
	case ofItems:
		draw(w, r, http.StatusOK, itemsList(p, shown, answer.refusal))
	default:
		draw(w, r, http.StatusOK, categoriesList(p, shown, answer.refusal))
	}
}

// reorderRows moves a row of a list among its own, dragged or with Alt+Up and Alt+Down, as the app's ReorderableListView does (redix-api #174
// D1), and keeps the new order through the page its list names in data-reorder; a row that moves is draggable and has an id, data-id; a list's
// other rows stay. Other keys go on to the list's own. A constant of our own, holding no person's data.
const reorderRows = `const movable = event.target.closest ? event.target.closest('[draggable=true]') : null; ` +
	`const keep = (list, focus) => htmx.ajax('POST', list.dataset.reorder, {target: '[id=\'web.content\']', values: {ids: [...list.children].filter(row => row.dataset.id).map(row => row.dataset.id).join(',')}}).then(() => { const again = focus && document.getElementById(focus); if (again) again.focus() }); ` +
	`if (event.type === 'keydown' && event.altKey && movable && (event.key === 'ArrowUp' || event.key === 'ArrowDown')) { event.preventDefault(); ` +
	`const beside = event.key === 'ArrowUp' ? movable.previousElementSibling : movable.nextElementSibling; if (!beside || !beside.dataset.id) return; ` +
	`movable.parentElement.insertBefore(movable, event.key === 'ArrowUp' ? beside : beside.nextElementSibling); keep(movable.parentElement, event.target.id); return } ` +
	`if (event.type.startsWith('drag') || event.type === 'drop') { ` +
	`if (event.type === 'dragstart') { this.dragged = movable; if (movable) event.dataTransfer.effectAllowed = 'move'; return } ` +
	`const dragged = this.dragged; if (!dragged) return; ` +
	`if (event.type === 'dragend') { this.dragged = null; keep(dragged.parentElement, ''); return } ` +
	`event.preventDefault(); let over = event.target.closest('[data-id]'); while (over && over.parentElement !== dragged.parentElement) over = over.parentElement.closest('[data-id]'); ` +
	`if (over && over !== dragged) { const box = over.getBoundingClientRect(); dragged.parentElement.insertBefore(dragged, event.clientY < box.top + box.height / 2 ? over : over.nextElementSibling) } return } `
