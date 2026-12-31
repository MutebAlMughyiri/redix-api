// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package suppliers

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/spelling"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/suppliers"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// suppliersShown is Suppliers as the app's screen shows it (UC-017): the register, disabled suppliers included, by name, the search typed, and
// the page of what it keeps that is drawn, with the mark that asks the next (redix-api #235).
type suppliersShown struct {
	all  []suppliers.View
	text string
	page []suppliers.View
	next shell.NextMark
}

// supplierOf is the supplier supplierID of the register, and whether it holds one.
func (s suppliersShown) supplierOf(supplierID uuid.UUID) (suppliers.View, bool) {
	return shell.Found(s.all, supplierID, func(supplier suppliers.View) uuid.UUID { return supplier.ID })
}

// supplierDetails is what the register says about supplier, as the app's row says it (Supplier.detailsIn): that it is disabled or waits for
// approval, and its VAT number.
func supplierDetails(p shell.Page, supplier suppliers.View) string {
	standing := ""
	switch {
	case !supplier.IsActive:
		standing = p.Words.Of(translations.SuppliersDisabled)
	case supplier.Pending():
		standing = p.Words.Of(translations.SuppliersPendingApproval)
	}
	return shell.PartsLine(standing, supplier.VatNumber)
}

// suppliersOf is the register as Suppliers shows it to p's caller with the search query typed, and the page it asks, through the rules the
// app's route answers (suppliers.ListOf, suppliers.Searched). The error is shell.ErrListChanged, or the database's.
func (s site) suppliersOf(ctx context.Context, p shell.Page, query url.Values) (suppliersShown, error) {
	all, err := suppliers.ListOf(ctx, s.Database.Queries(), p.Project.ID)
	if err != nil {
		return suppliersShown{}, err
	}
	shown := suppliersShown{all: all, text: strings.TrimSpace(query.Get("text"))}
	shown.page, shown.next, err = shell.PageIn(p.Caller.Paging, suppliers.Searched(all, shown.text), "suppliers", query)
	return shown, err
}

// suppliersTab is Suppliers in its tab (UC-017, redix-api #170): whoever sees the suppliers reads the register; adding, changing, disabling
// and enabling a supplier each asks its own permission (supplierActions).
func (s site) suppliersTab(r *http.Request, p shell.Page) (templ.Component, error) {
	shown, err := s.suppliersOf(r.Context(), p, r.URL.Query())
	return suppliersList(p, shown), err
}

// suppliersNext is Suppliers' page after the supplier the request's before names, with the search typed (redix-api #235 R5).
func (s site) suppliersNext(r *http.Request, p shell.Page) (templ.Component, error) {
	shown, err := s.suppliersOf(r.Context(), p, r.URL.Query())
	return templ.Join(supplierRows(p, shown.page), shell.NextPageMark(shown.next, true)), err
}

// supplierDetailsPanel is a supplier in the details panel, or Edit's form for ?asking=edit; 404 for one the register does not hold.
func (s site) supplierDetailsPanel(w http.ResponseWriter, r *http.Request, p shell.Page) {
	shown, err := s.suppliersOf(r.Context(), p, nil)
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	supplierID, _ := uuid.Parse(r.PathValue("id"))
	supplier, found := shown.supplierOf(supplierID)
	if !found || !p.InProject() {
		http.NotFound(w, r)
		return
	}
	if r.URL.Query().Get("asking") == "edit" && p.Refusal(access.EditSuppliers) == "" {
		supplierFormOf(w, r, p, supplier, supplierTypedOf(supplier), "")
		return
	}
	shell.Draw(w, r, http.StatusOK, supplierPanel(p, supplier, ""))
}

// supplierTyped is a supplier as its form types it.
type supplierTyped struct {
	name, vatNumber, mobile string
}

// supplierTypedOf is supplier as its form starts, to change it.
func supplierTypedOf(supplier suppliers.View) supplierTyped {
	return supplierTyped{name: supplier.Name, vatNumber: supplier.VatNumber, mobile: supplier.Mobile}
}

// request is what typed asks of the register.
func (typed supplierTyped) request() suppliers.Request {
	return suppliers.Request{Name: typed.name, VatNumber: typed.vatNumber, Mobile: typed.mobile}
}

// supplierFormOf answers the details panel with New supplier's form - or Edit's, for editing - as typed, and why it could not be kept.
func supplierFormOf(w http.ResponseWriter, r *http.Request, p shell.Page, editing suppliers.View, typed supplierTyped, refusal string) {
	shell.Draw(w, r, http.StatusOK, supplierForm(p, editing, typed, refusal))
}

// newSupplierForm is New supplier in the details panel, for whoever adds suppliers (UC-017, redix-api #170, #208 R3).
func (s site) newSupplierForm(w http.ResponseWriter, r *http.Request, p shell.Page) {
	if !p.InProject() || p.Refusal(access.AddSupplier) != "" {
		http.NotFound(w, r)
		return
	}
	supplierFormOf(w, r, p, suppliers.View{}, supplierTyped{}, "")
}

// supplierAction is New supplier, Edit, Disable or Enable, on a route of its own: the permission it asks, as the app's routes gate them
// (redix-api #208 R3); the rule the app's route runs, answering the supplier's id, a new one's when it adds one; and whether a refusal shows
// the form again (findings row 776).
type supplierAction struct {
	path       string
	needs      access.Permission
	act        func(c changes.Change, supplierID uuid.UUID, typed supplierTyped) (uuid.UUID, error)
	adds, form bool
}

// newSupplier is what New supplier posts.
var newSupplier = supplierAction{needs: access.AddSupplier, adds: true, form: true, act: func(c changes.Change, _ uuid.UUID, typed supplierTyped) (uuid.UUID, error) {
	added, err := suppliers.Add(c, typed.request())
	return added.ID, err
}}

// supplierActions are what the details panel does to a supplier the path names, each the rule the app's route runs.
var supplierActions = []supplierAction{
	{path: "edit", needs: access.EditSuppliers, form: true, act: func(c changes.Change, supplierID uuid.UUID, typed supplierTyped) (uuid.UUID, error) {
		return supplierID, suppliers.Edit(c, supplierID, typed.request())
	}},
	{path: "disable", needs: access.DisableSuppliers, act: func(c changes.Change, supplierID uuid.UUID, _ supplierTyped) (uuid.UUID, error) {
		return supplierID, suppliers.Activate(c, supplierID, false)
	}},
	{path: "enable", needs: access.DisableSuppliers, act: func(c changes.Change, supplierID uuid.UUID, _ supplierTyped) (uuid.UUID, error) {
		return supplierID, suppliers.Activate(c, supplierID, true)
	}},
}

// supplierAsked is the supplier the route's id names, or an empty one when action adds one; false when the id names none of those shown.
func (s suppliersShown) supplierAsked(r *http.Request, action supplierAction) (suppliers.View, bool) {
	if action.adds {
		return suppliers.View{}, true
	}
	supplierID, _ := uuid.Parse(r.PathValue("id"))
	return s.supplierOf(supplierID)
}

// changeSupplier makes the change action asks of the supplier, or adds one, and answers the supplier's id and the refusal of a change the
// suppliers refuse.
func (s site) changeSupplier(r *http.Request, p shell.Page, action supplierAction, supplierID uuid.UUID, typed supplierTyped) (uuid.UUID, string, error) {
	err := s.Change(r, p, func(c changes.Change) (err error) {
		supplierID, err = action.act(c, supplierID, typed)
		return err
	})
	refusal, err := shell.RefusalOf("suppliers", err)
	return supplierID, refusal, err
}

// keepSupplier keeps the form posted, a new supplier through suppliers.Add or the supplier the path names through suppliers.Edit, or disables
// or enables that supplier through suppliers.Activate - the rules the app's routes run -, in one change: the panel shows the supplier and
// Suppliers beside it follows; refused, the panel says why in the app's words. 403 without the action's own permission; a
// finished project changes nothing (AC-04.1).
func (s site) keepSupplier(action supplierAction) func(http.ResponseWriter, *http.Request, shell.Page) {
	return func(w http.ResponseWriter, r *http.Request, p shell.Page) {
		if !p.InProject() || r.ParseForm() != nil {
			http.NotFound(w, r)
			return
		}
		if !p.May(action.needs) {
			s.Forbidden(w, r, p, action.needs)
			return
		}
		shown, err := s.suppliersOf(r.Context(), p, nil)
		if err != nil {
			shell.Failed(w, r, err)
			return
		}
		typed := supplierTyped{name: r.PostFormValue("name"), vatNumber: spelling.WesternDigits(r.PostFormValue("vatNumber")), mobile: spelling.WesternDigits(r.PostFormValue("mobile"))}
		supplier, found := shown.supplierAsked(r, action)
		if !found {
			http.NotFound(w, r)
			return
		}
		var refusal string
		if supplier.ID, refusal, err = s.changeSupplier(r, p, action, supplier.ID, typed); err != nil {
			shell.Failed(w, r, err)
			return
		}
		if refusal != "" && action.form {
			supplierFormOf(w, r, p, supplier, typed, refusal)
			return
		}
		if shown, err = s.suppliersOf(r.Context(), p, nil); err != nil {
			shell.Failed(w, r, err)
			return
		}
		supplier, _ = shown.supplierOf(supplier.ID)
		shell.Draw(w, r, http.StatusOK, supplierPanel(p, supplier, refusal), shell.ContentBeside(p, "suppliers", suppliersList(p, shown)))
	}
}
