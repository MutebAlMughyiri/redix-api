// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
)

// structureShown is Categories and items as the app's screen shows them (UC-012, redix-api #193 R18, R19): every line of the project - a main
// category with its items, or an item standing alone - in the order of the periodic report, the column sets an item may point at, and the search
// typed.
type structureShown struct {
	all  []structure.LineView
	sets []structure.Set
	text string
}

// sides are the two sides of the report, revenue or not, in the order the screen shows them.
var sides = []bool{false, true}

// sideName is a side's name as ids and forms write it, and sideWord its word.
func sideName(isRevenue bool) string {
	if isRevenue {
		return "revenue"
	}
	return "expenses"
}

func sideWord(isRevenue bool) string { return wordOf("categories.side", sideName(isRevenue)) }

// shown is the lines of a side whose name or an item's name holds the search, each with all its items, as the app's ListSearch keeps them.
func (s structureShown) shown(isRevenue bool) []structure.LineView {
	return slices.DeleteFunc(slices.Clone(s.all), func(line structure.LineView) bool {
		fields := []string{line.Name}
		for _, item := range line.Items {
			fields = append(fields, item.Name)
		}
		return line.IsRevenue != isRevenue || !searchHolds(s.text, fields...)
	})
}

// mayMove says whether the rows move: for whoever may shape the structure, while the whole list shows, since an order names every line of a side.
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

// setName is the name of the set with setID, "" for none.
func (s structureShown) setName(setID uuid.UUID) string {
	for _, set := range s.sets {
		if set.ID == setID {
			return set.Name
		}
	}
	return ""
}

// firstSets is the sets a new item of itemType is offered first, for its tables and for its contracts: those the newest item of its type uses, else
// the project's first (G11).
func (s structureShown) firstSets(itemType structure.ItemType) (setID, contractsSetID uuid.UUID) {
	for _, set := range s.sets {
		if setID == uuid.Nil || slices.Contains(set.ForTables, itemType) {
			setID = set.ID
		}
		if contractsSetID == uuid.Nil || slices.Contains(set.ForContracts, itemType) {
			contractsSetID = set.ID
		}
	}
	return setID, contractsSetID
}

// firstSetsOf is firstSets of itemType as the choice of it carries them, for sideChoice.
func (s structureShown) firstSetsOf(itemType structure.ItemType) templ.Attributes {
	setID, contractsSetID := s.firstSets(itemType)
	return templ.Attributes{"data-set": setID.String(), "data-contracts-set": contractsSetID.String()}
}

// mayShape says whether p's caller may change the project's structure: ManageStructure, in a project not finished, as the app's
// mayChangeStructure (AC-04.1).
func (p page) mayShape() bool { return !p.finished() && p.may(access.ManageStructure) }

// itemTypeWord is the word of an item type, as the app's ItemType.wordKey names it: purchases is categories.typePurchases.
func itemTypeWord(itemType structure.ItemType) string {
	return wordOf("categories.type", itemType.Name())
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

// itemLine is what an item's row says under its name, as the app's row does: its type, or that it is disabled.
func itemLine(p page, item structure.ItemView) string {
	if !item.IsActive {
		return p.words.Of("categories.disabled")
	}
	return p.words.Of(itemTypeWord(item.Type))
}

// categoryFormPath is where a category's form keeps it: New category adds one, Rename names the one it has.
func categoryFormPath(category structure.LineView) string {
	if category.ID == uuid.Nil {
		return "/structure/category/new/add"
	}
	return "/structure/category/" + category.ID.String() + "/rename"
}

// itemAsking is a form of an item's, as the app's dialogs ask it: its title, and which of its parts it asks.
type itemAsking struct {
	title, save             string
	name, itemType, setting bool
	category                bool
}

// itemAskings are an item's forms by what they ask: a new item, its Rename, Change type, the main category it is in, and the sets it points at.
var itemAskings = map[string]itemAsking{
	"add":      {title: "categories.addItem", save: "categories.addItem", name: true, itemType: true, setting: true},
	"rename":   {title: "categories.rename", save: "categories.save", name: true},
	"type":     {title: "categories.changeType", save: "categories.save", itemType: true, setting: true},
	"category": {title: "categories.mainCategory", save: "categories.save", category: true},
	"sets":     {title: "columnSets.title", save: "categories.save", setting: true},
}

// itemFormPath is where an item's form keeps it: a new one, in its category or alone, or the item the form changes.
func itemFormPath(item structure.ItemView, asking string) string {
	if item.ID == uuid.Nil {
		return "/structure/item/new/add"
	}
	return "/structure/item/" + item.ID.String() + "/" + asking
}

// categoriesFor are the main categories of a side, which an item of it may be in (D19).
func (s structureShown) categoriesFor(isRevenue bool) []structure.LineView {
	return slices.DeleteFunc(slices.Clone(s.all), func(line structure.LineView) bool { return line.StandsAlone || line.IsRevenue != isRevenue })
}

// structureOf is Categories and items with the search text, read through structure.ListOf, the rule the app's route answers. The error is the
// database's.
func (s site) structureOf(ctx context.Context, p page, text string) (structureShown, error) {
	all, err := structure.ListOf(ctx, s.Database.Queries(), p.project.ID)
	sets, setsErr := structure.SetsOf(ctx, s.Database.Queries(), p.project.ID)
	return structureShown{all: all, sets: sets, text: strings.TrimSpace(text)}, errors.Join(err, setsErr)
}

// categoriesTab is Categories and items in its tab (UC-012, redix-api #174), for whoever shapes the project's structure.
func (s site) categoriesTab(r *http.Request, p page) (templ.Component, error) {
	shown, err := s.structureOf(r.Context(), p, r.URL.Query().Get("text"))
	return categoriesList(p, shown, ""), err
}

// structureDetails is a category or an item in the details panel, or a form of theirs as the app's dialogs ask it: New category; a category's
// Rename, Delete asked first and Add item; a new item standing alone; an item's Rename, Change type, main category and column sets. 404 without
// ManageStructure, or for one the project does not hold.
func (s site) structureDetails(w http.ResponseWriter, r *http.Request) {
	p, ok := s.shaper(w, r)
	if !ok {
		return
	}
	kind, asking := r.PathValue("kind"), r.URL.Query().Get("asking")
	shown, err := s.structureOf(r.Context(), p, "")
	if err != nil {
		failed(w)
		return
	}
	id, _ := uuid.Parse(r.PathValue("id"))
	category, categoryFound := shown.categoryOf(id)
	item, line, itemFound := shown.itemOf(id)
	isNew := r.PathValue("id") == "new"
	switch {
	case kind == "category" && isNew:
		draw(w, r, http.StatusOK, categoryForm(p, structure.LineView{}, said{}))
	case kind == "category" && categoryFound && asking == "rename":
		draw(w, r, http.StatusOK, categoryForm(p, category, said{}))
	case kind == "category" && categoryFound && asking == "item":
		draw(w, r, http.StatusOK, itemForm(p, shown, category, shown.newItem(category), "add", said{}))
	case kind == "category" && categoryFound:
		draw(w, r, http.StatusOK, categoryPanel(p, category, said{asking: asking}))
	case kind == "item" && isNew:
		draw(w, r, http.StatusOK, itemForm(p, shown, structure.LineView{}, shown.newItem(structure.LineView{}), "add", said{}))
	case kind == "item" && itemFound && itemAskings[asking].save == "categories.save":
		draw(w, r, http.StatusOK, itemForm(p, shown, line, item, asking, said{}))
	case kind == "item" && itemFound:
		draw(w, r, http.StatusOK, itemPanel(p, shown, item, line, said{}))
	default:
		http.NotFound(w, r)
	}
}

// newItem is the item Add item starts from: of the category's side, the sets it is offered first chosen.
func (s structureShown) newItem(category structure.LineView) structure.ItemView {
	item := structure.ItemView{Type: structure.Both}
	if category.IsRevenue {
		item.Type = structure.Sale
	}
	item.SetID, item.ContractsSetID = s.firstSets(item.Type)
	return item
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
	"type": func(c changes.Change, itemID uuid.UUID, r *http.Request) error {
		typed := typedItem(r)
		return structure.ChangeItemType(c, itemID, structure.NewType{Type: typed.Type, SetID: typed.SetID, ContractsSetID: typed.ContractsSetID})
	},
	"category": func(c changes.Change, itemID uuid.UUID, r *http.Request) error {
		return structure.MoveItem(c, itemID, typedItem(r).CategoryID)
	},
	"sets": func(c changes.Change, itemID uuid.UUID, r *http.Request) error {
		typed := typedItem(r)
		return structure.ChooseSets(c, itemID, typed.SetID, typed.ContractsSetID)
	},
	"ownColumns": func(c changes.Change, itemID uuid.UUID, r *http.Request) error {
		return structure.GiveOwnColumns(c, itemID, r.PostFormValue("of") == "contracts")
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

// typedItem is the item a form typed: its name, its type, the main category it goes into and the sets it points at.
func typedItem(r *http.Request) structure.NewItem {
	typed := structure.NewItem{Name: r.PostFormValue("name")}
	typed.Type, _ = structure.ItemTypeNamed(r.PostFormValue("type"))
	typed.CategoryID, _ = uuid.Parse(r.PostFormValue("category"))
	typed.SetID, _ = uuid.Parse(r.PostFormValue("set"))
	typed.ContractsSetID, _ = uuid.Parse(r.PostFormValue("contractsSet"))
	return typed
}

// keepStructure keeps what a category's or an item's form or action asks, through the rule the app's route runs, in one change, and answers the
// one it changed in the details panel, Categories and items beside it, or that list alone once a category is deleted; refused, the form or the
// panel says why in the app's words. A new category is POST /structure/category/new/add, a new item POST /structure/item/new/add. 404 for an
// action there is none of, or for one the project does not hold.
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
	typed := typedItem(r)
	answer, err := s.shape(r, p, "categories", func(c changes.Change) error {
		switch {
		case adding && kind == "category":
			added, err := structure.CreateCategory(c, typed.Name, r.PostFormValue("side") == sideName(true))
			id = added.ID
			return err
		case adding:
			added, _, err := structure.CreateItem(c, typed)
			id = added.ID
			return err
		case kind == "category":
			return categoryAct(c, id, r)
		}
		return itemAct(c, id, r)
	})
	if err != nil {
		failed(w)
		return
	}
	if answer.refusal != "" {
		draw(w, r, http.StatusOK, s.refusedStructure(p, r, shown, category, item, line, answer))
		return
	}
	if shown, err = s.structureOf(r.Context(), p, ""); err != nil {
		failed(w)
		return
	}
	if category, found := shown.categoryOf(id); found {
		draw(w, r, http.StatusOK, categoryPanel(p, category, said{}), categoriesBeside(p, shown))
		return
	}
	if item, line, found := shown.itemOf(id); found {
		draw(w, r, http.StatusOK, itemPanel(p, shown, item, line, said{}), categoriesBeside(p, shown))
		return
	}
	draw(w, r, http.StatusOK, categoriesBeside(p, shown))
}

// refusedStructure is what a refused change of a category's or an item's answers: its form as typed, or its panel, saying why.
func (s site) refusedStructure(p page, r *http.Request, shown structureShown, category structure.LineView, item structure.ItemView, line structure.LineView, answer said) templ.Component {
	action, typed := r.PathValue("action"), typedItem(r)
	_, asked := itemAskings[action]
	switch {
	case r.PathValue("kind") == "category" && (action == "add" || action == "rename"):
		category.Name, category.IsRevenue = typed.Name, r.PostFormValue("side") == sideName(true)
		return categoryForm(p, category, answer)
	case r.PathValue("kind") == "category":
		return categoryPanel(p, category, answer)
	case action == "add":
		category, _ = shown.categoryOf(typed.CategoryID)
		return itemForm(p, shown, category, structure.ItemView{Name: typed.Name, Type: typed.Type, SetID: typed.SetID, ContractsSetID: typed.ContractsSetID}, action, answer)
	case asked:
		item.Name = cmp.Or(typed.Name, item.Name)
		return itemForm(p, shown, line, item, action, answer)
	}
	return itemPanel(p, shown, item, line, answer)
}

// reorderStructure keeps the order a drag or Alt+Up and Alt+Down left a side's lines in (POST /structure/reorder), or a category's items (POST
// /structure/category/{id}/reorder), through structure.ReorderLines and structure.ReorderItems (redix-api #174 D1), and draws Categories and
// items again; refused, it says why above the list.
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
	if errors.Join(err, readErr) != nil {
		failed(w)
		return
	}
	draw(w, r, http.StatusOK, categoriesList(p, shown, answer.refusal))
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

// sideChoice shows an item type form's types of the side chosen, as the app's choice does, and chooses the first of them when the side changes;
// the sets the type chosen is offered first are chosen with it (G11). A constant of our own, holding no person's data.
const sideChoice = `const box = event.target; if (box.name === 'side') { const first = this.querySelector('input[name=type][data-side=' + box.value + ']'); if (first) first.checked = true } ` +
	`const type = this.querySelector('input[name=type]:checked'); for (const field of ['set', 'contractsSet']) { const choice = this.form.elements[field]; if (choice && type) choice.value = type.dataset[field] }`
