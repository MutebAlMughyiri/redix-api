// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"cmp"
	"net/http"
	"net/url"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// itemAsking is a form of an item's, as the app's dialogs ask it: its title, and which of its parts it asks.
type itemAsking struct {
	title, save          string
	name, side, category bool
}

// itemAskings are an item's forms by what they ask: a new item - its name, its side and its main category, its tables added afterward, one popup each
// (redix-api #196 R1) -, its Rename, its Change side, and the main category it is in.
var itemAskings = map[string]itemAsking{
	"add":      {title: translations.ItemsNew, save: translations.ItemsNew, name: true, side: true, category: true},
	"rename":   {title: translations.CategoriesRename, save: translations.CategoriesSave, name: true},
	"side":     {title: translations.CategoriesChangeSide, save: translations.CategoriesSave, side: true},
	"category": {title: translations.CategoriesMainCategory, save: translations.CategoriesSave, category: true},
}

// categoryPopup is a category's popup (GET /popup/structure/category/{id}, R10): New main category (new), its Rename (asking=rename) and its
// deletion asked first (asking=delete). 404 without SeeStructure, or for one the project does not hold.
func (s site) categoryPopup(w http.ResponseWriter, r *http.Request, p shell.Page) {
	shown, err := s.structureOf(r.Context(), p, "")
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	id, _ := uuid.Parse(r.PathValue("id"))
	category, found := shown.categoryOf(id)
	switch asking := r.Form.Get("asking"); {
	case r.PathValue("id") == "new" || found && asking == "rename":
		shell.Draw(w, r, http.StatusOK, categoryForm(p, category, shell.Said{}))
	case found && asking == "delete":
		shell.Draw(w, r, http.StatusOK, categoryDeletion(p, category, shell.Said{}))
	default:
		http.NotFound(w, r)
	}
}

// itemPopup is an item's popup (GET /popup/structure/item/{id}, R10): New item (new), in a category when one is named, drawn again as its side
// changes; an item's Rename, Change side and Main category (asking); and its deletion asked first. 404 without SeeStructure, or for one the
// project does not hold.
func (s site) itemPopup(w http.ResponseWriter, r *http.Request, p shell.Page) {
	shown, err := s.structureOf(r.Context(), p, "")
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	id, _ := uuid.Parse(r.PathValue("id"))
	item, line, found := shown.itemOf(id)
	switch asking := r.Form.Get("asking"); {
	case r.PathValue("id") == "new":
		shell.Draw(w, r, http.StatusOK, newItemForm(p, shown, r.Form, shell.Said{}))
	case found && asking == "delete":
		shell.Draw(w, r, http.StatusOK, itemDeletion(p, item, shell.Said{}))
	case found && itemAskings[asking].save == translations.CategoriesSave:
		shell.Draw(w, r, http.StatusOK, itemForm(p, shown, line, item, asking, shell.Said{}))
	default:
		http.NotFound(w, r)
	}
}

// newItemForm is New item as form typed it: its side, the side of the category it was opened in (R19), and the category among those of its side.
func newItemForm(p shell.Page, shown structureShown, form url.Values, answer shell.Said) templ.Component {
	typed := typedItem(form)
	category, found := shown.categoryOf(typed.CategoryID)
	if found && !form.Has("side") {
		typed.Side = category.Side
	}
	if category.Side != typed.Side {
		category = structure.LineView{}
	}
	return itemForm(p, shown, category, structure.ItemView{Name: typed.Name, Side: typed.Side}, "add", answer)
}

// typedItem is the item a form typed: its name, its side and the main category it goes into.
func typedItem(form url.Values) structure.NewItem {
	typed := structure.NewItem{Name: form.Get("name")}
	typed.Side, _ = structure.SideNamed(form.Get("side"))
	typed.CategoryID, _ = uuid.Parse(form.Get("category"))
	return typed
}

// refusedForm is a refused popup's form as typed, saying why: the one action posted.
func refusedForm(p shell.Page, r *http.Request, action lineAction, shown structureShown, category structure.LineView, item structure.ItemView, line structure.LineView, answer shell.Said) templ.Component {
	typed := typedItem(r.PostForm)
	switch {
	case action.deletes && action.ofCategory:
		return categoryDeletion(p, category, answer)
	case action.deletes:
		return itemDeletion(p, item, answer)
	case action.ofCategory:
		category.Name = typed.Name
		if side, named := structure.SideNamed(r.PostFormValue("side")); named {
			category.Side = side
		}
		return categoryForm(p, category, answer)
	case action.adds:
		return newItemForm(p, shown, r.PostForm, answer)
	}
	item.Name = cmp.Or(typed.Name, item.Name)
	return itemForm(p, shown, line, item, action.path, answer)
}
