// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/contracts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// lineAction is one of a category's or an item's forms and actions, on a route of its own: the permission it asks (redix-api #208 R3); the rule
// the app's route runs on the one the path names; whether it is a category's; and whether a popup's
// form posts it, a refusal drawing that form again, rather than a row's ⋮ (findings row 776).
type lineAction struct {
	path                            string
	needs                           access.Permission
	act                             func(c changes.Change, id uuid.UUID, r *http.Request) error
	ofCategory, adds, deletes, form bool
}

// newCategory and newItem are what New main category and New item post, on the path of one still new.
var (
	newCategory = lineAction{path: "add", needs: access.AddCategories, ofCategory: true, adds: true, form: true,
		act: func(c changes.Change, _ uuid.UUID, r *http.Request) error {
			typed := typedItem(r.PostForm)
			_, err := structure.CreateCategory(c, typed.Name, typed.Side)
			return err
		}}
	newItem = lineAction{path: "add", needs: access.AddItems, adds: true, form: true, act: func(c changes.Change, _ uuid.UUID, r *http.Request) error {
		_, err := contracts.CreateSheet(c, contracts.NewSheet{NewItem: typedItem(r.PostForm)})
		return err
	}}
)

// categoryActions are what a category's forms and its row's ⋮ do to the category the path names, each through the rule the app's route runs.
var categoryActions = []lineAction{
	{path: "rename", needs: access.EditCategories, ofCategory: true, form: true, act: func(c changes.Change, id uuid.UUID, r *http.Request) error {
		return structure.RenameCategory(c, id, r.PostFormValue("name"))
	}},
	{path: "disable", needs: access.DisableCategories, ofCategory: true, act: func(c changes.Change, id uuid.UUID, _ *http.Request) error {
		return structure.ActivateCategory(c, id, false)
	}},
	{path: "enable", needs: access.DisableCategories, ofCategory: true, act: func(c changes.Change, id uuid.UUID, _ *http.Request) error {
		return structure.ActivateCategory(c, id, true)
	}},
	{path: "delete", needs: access.DeleteCategories, ofCategory: true, deletes: true, form: true, act: func(c changes.Change, id uuid.UUID, _ *http.Request) error {
		return structure.DeleteCategory(c, id)
	}},
}

// itemActions are what an item's forms and its row's ⋮ do to the item the path names, each through the rule the app's route runs.
var itemActions = []lineAction{
	{path: "rename", needs: access.EditItems, form: true, act: func(c changes.Change, id uuid.UUID, r *http.Request) error {
		return structure.RenameItem(c, id, r.PostFormValue("name"))
	}},
	{path: "side", needs: access.EditItems, form: true, act: func(c changes.Change, id uuid.UUID, r *http.Request) error {
		return structure.ChangeItemSide(c, id, typedItem(r.PostForm).Side)
	}},
	{path: "category", needs: access.EditItems, form: true, act: func(c changes.Change, id uuid.UUID, r *http.Request) error {
		return structure.MoveItem(c, id, typedItem(r.PostForm).CategoryID)
	}},
	{path: "disable", needs: access.DisableItems, act: func(c changes.Change, id uuid.UUID, _ *http.Request) error {
		return structure.ActivateItem(c, id, false)
	}},
	{path: "enable", needs: access.DisableItems, act: func(c changes.Change, id uuid.UUID, _ *http.Request) error {
		return structure.ActivateItem(c, id, true)
	}},
	{path: "delete", needs: access.DeleteItems, deletes: true, form: true, act: func(c changes.Change, id uuid.UUID, _ *http.Request) error {
		return structure.DeleteItem(c, id)
	}},
}

// keepStructure keeps what a category's or an item's form or action asks, through the rule the app's route runs, in one change, and answers as
// drawItems says. Refused, the popup's form says why in the app's words, or Items above its lines for an action of a row's ⋮. A new category is POST
// /structure/category/new/add, a new item POST /structure/item/new/add. 404 for one the project does not hold.
func (s site) keepStructure(action lineAction) func(http.ResponseWriter, *http.Request, shell.Page) {
	return func(w http.ResponseWriter, r *http.Request, p shell.Page) {
		if !s.Shapes(w, r, p, action.needs) {
			return
		}
		shown, err := s.structureOf(r.Context(), p, "")
		if err != nil {
			shell.Failed(w, r, err)
			return
		}
		id, _ := uuid.Parse(r.PathValue("id"))
		category, categoryFound := shown.categoryOf(id)
		item, line, itemFound := shown.itemOf(id)
		if !action.adds && (action.ofCategory && !categoryFound || !action.ofCategory && !itemFound) {
			http.NotFound(w, r)
			return
		}
		answer, err := s.Shape(r, p, "categories", func(c changes.Change) error { return action.act(c, id, r) })
		switch {
		case err != nil:
			shell.Failed(w, r, err)
		case answer.Refusal != "" && action.form:
			shell.Draw(w, r, http.StatusOK, refusedForm(p, r, action, shown, category, item, line, answer))
		default:
			s.drawItems(w, r, p, answer.Refusal, action.form)
		}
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
