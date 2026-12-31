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

// structurePopup is a category's or an item's popup (GET /popup/structure/{kind}/{id}, R10): New main category (category/new), a category's Rename
// (asking=rename) and its deletion asked first (asking=delete); New item (item/new), in a category when one is named, drawn again as its side
// changes, an item's Rename, Change side and Main category (asking), and its deletion asked first. 404 without SeeStructure, or for one the
// project does not hold.
func (s site) structurePopup(w http.ResponseWriter, r *http.Request, p shell.Page) {
	shown, err := s.structureOf(r.Context(), p, "")
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	kind, asking, isNew := r.PathValue("kind"), r.Form.Get("asking"), r.PathValue("id") == "new"
	id, _ := uuid.Parse(r.PathValue("id"))
	category, categoryFound := shown.categoryOf(id)
	item, line, itemFound := shown.itemOf(id)
	switch {
	case kind == "category" && (isNew || (categoryFound && asking == "rename")):
		shell.Draw(w, r, http.StatusOK, categoryForm(p, category, shell.Said{}))
	case kind == "category" && categoryFound && asking == "delete":
		shell.Draw(w, r, http.StatusOK, categoryDeletion(p, category, shell.Said{}))
	case kind == "item" && isNew:
		shell.Draw(w, r, http.StatusOK, newItemForm(p, shown, r.Form, shell.Said{}))
	case kind == "item" && itemFound && asking == "delete":
		shell.Draw(w, r, http.StatusOK, itemDeletion(p, item, shell.Said{}))
	case kind == "item" && itemFound && itemAskings[asking].save == translations.CategoriesSave:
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

// refusedForm is a refused popup's form as typed, saying why.
func refusedForm(p shell.Page, r *http.Request, shown structureShown, category structure.LineView, item structure.ItemView, line structure.LineView, answer shell.Said) templ.Component {
	action, typed := r.PathValue("action"), typedItem(r.PostForm)
	switch {
	case action == "delete" && r.PathValue("kind") == "category":
		return categoryDeletion(p, category, answer)
	case action == "delete":
		return itemDeletion(p, item, answer)
	case r.PathValue("kind") == "category":
		category.Name = typed.Name
		if side, named := structure.SideNamed(r.PostFormValue("side")); named {
			category.Side = side
		}
		return categoryForm(p, category, answer)
	case action == "add":
		return newItemForm(p, shown, r.PostForm, answer)
	}
	item.Name = cmp.Or(typed.Name, item.Name)
	return itemForm(p, shown, line, item, action, answer)
}
