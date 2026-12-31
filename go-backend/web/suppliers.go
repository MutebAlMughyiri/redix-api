// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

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
)

// suppliersShown is Suppliers as the app's screen shows it (UC-017): the register, disabled suppliers included, by name, the search typed, and
// the page of what it keeps that is drawn, with the mark that asks the next (redix-api #235).
type suppliersShown struct {
	all  []suppliers.View
	text string
	page []suppliers.View
	next nextMark
}

// supplierOf is the supplier supplierID of the register, and whether it holds one.
func (s suppliersShown) supplierOf(supplierID uuid.UUID) (suppliers.View, bool) {
	return found(s.all, supplierID, func(supplier suppliers.View) uuid.UUID { return supplier.ID })
}

// supplierDetails is what the register says about supplier, as the app's row says it (Supplier.detailsIn): that it is disabled or waits for
// approval, and its VAT number.
func supplierDetails(p page, supplier suppliers.View) string {
	standing := ""
	switch {
	case !supplier.IsActive:
		standing = p.words.Of(translations.SuppliersDisabled)
	case supplier.Pending():
		standing = p.words.Of(translations.SuppliersPendingApproval)
	}
	return parts(standing, supplier.VatNumber)
}

// suppliersOf is the register as Suppliers shows it to p's caller with the search query typed, and the page it asks, through the rules the
// app's route answers (suppliers.ListOf, suppliers.Searched). The error is errListChanged, or the database's.
func (s site) suppliersOf(ctx context.Context, p page, query url.Values) (suppliersShown, error) {
	all, err := suppliers.ListOf(ctx, s.Database.Queries(), p.project.ID)
	if err != nil {
		return suppliersShown{}, err
	}
	shown := suppliersShown{all: all, text: strings.TrimSpace(query.Get("text"))}
	shown.page, shown.next, err = pageIn(p.caller.Paging, suppliers.Searched(all, shown.text), "suppliers", query)
	return shown, err
}

// suppliersTab is Suppliers in its tab (UC-017, redix-api #170): whoever sees the suppliers reads the register; adding, changing, disabling
// and enabling a supplier each asks its own permission (supplierNeeds).
func (s site) suppliersTab(r *http.Request, p page) (templ.Component, error) {
	shown, err := s.suppliersOf(r.Context(), p, r.URL.Query())
	return suppliersList(p, shown), err
}

// suppliersNext is Suppliers' page after the supplier the request's before names, with the search typed (redix-api #235 R5).
func (s site) suppliersNext(r *http.Request, p page) (templ.Component, error) {
	shown, err := s.suppliersOf(r.Context(), p, r.URL.Query())
	return templ.Join(supplierRows(p, shown.page), nextPageMark(shown.next, true)), err
}

// supplierNeeds is the permission each of a supplier's actions asks, "" naming New supplier, as the app's routes gate them (redix-api #208
// R3).
var supplierNeeds = map[string]access.Permission{"": access.AddSupplier, "edit": access.EditSuppliers, "disable": access.DisableSuppliers,
	"enable": access.DisableSuppliers}

// supplierDetailsPanel is a supplier in the details panel, or Edit's form for ?asking=edit; 404 for one the register does not hold.
func (s site) supplierDetailsPanel(w http.ResponseWriter, r *http.Request, p page) {
	shown, err := s.suppliersOf(r.Context(), p, nil)
	if err != nil {
		failed(w, r, err)
		return
	}
	supplierID, _ := uuid.Parse(r.PathValue("id"))
	supplier, found := shown.supplierOf(supplierID)
	if !found || !p.inProject() {
		http.NotFound(w, r)
		return
	}
	if r.URL.Query().Get("asking") == "edit" && p.refusal(access.EditSuppliers) == "" {
		supplierFormOf(w, r, p, supplier, supplierTypedOf(supplier), "")
		return
	}
	draw(w, r, http.StatusOK, supplierPanel(p, supplier, ""))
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
func supplierFormOf(w http.ResponseWriter, r *http.Request, p page, editing suppliers.View, typed supplierTyped, refusal string) {
	draw(w, r, http.StatusOK, supplierForm(p, editing, typed, refusal))
}

// newSupplierForm is New supplier in the details panel, for whoever adds suppliers (UC-017, redix-api #170, #208 R3).
func (s site) newSupplierForm(w http.ResponseWriter, r *http.Request, p page) {
	if !p.inProject() || p.refusal(access.AddSupplier) != "" {
		http.NotFound(w, r)
		return
	}
	supplierFormOf(w, r, p, suppliers.View{}, supplierTyped{}, "")
}

// supplierChanges are what the details panel does to a supplier the path names, each the rule the app's route runs.
var supplierChanges = map[string]func(c changes.Change, supplierID uuid.UUID, typed supplierTyped) error{
	"edit": func(c changes.Change, supplierID uuid.UUID, typed supplierTyped) error {
		return suppliers.Edit(c, supplierID, typed.request())
	},
	"disable": func(c changes.Change, supplierID uuid.UUID, _ supplierTyped) error {
		return suppliers.Activate(c, supplierID, false)
	},
	"enable": func(c changes.Change, supplierID uuid.UUID, _ supplierTyped) error {
		return suppliers.Activate(c, supplierID, true)
	},
}

// keepSupplier keeps the form posted, a new supplier through suppliers.Add or the supplier the path names through suppliers.Edit, or disables
// or enables that supplier through suppliers.Activate - the rules the app's routes run -, in one change: the panel shows the supplier and
// Suppliers beside it follows; refused, the panel says why in the app's words. 403 without the action's own permission (supplierNeeds); a
// finished project changes nothing (AC-04.1).
func (s site) keepSupplier(w http.ResponseWriter, r *http.Request, p page) {
	action := r.PathValue("action")
	act, known := supplierChanges[action]
	if !p.inProject() || r.ParseForm() != nil || (action != "" && !known) {
		http.NotFound(w, r)
		return
	}
	if !p.may(supplierNeeds[action]) {
		s.forbidden(w, r, p, supplierNeeds[action])
		return
	}
	shown, err := s.suppliersOf(r.Context(), p, nil)
	if err != nil {
		failed(w, r, err)
		return
	}
	typed := supplierTyped{name: r.PostFormValue("name"), vatNumber: spelling.WesternDigits(r.PostFormValue("vatNumber")), mobile: spelling.WesternDigits(r.PostFormValue("mobile"))}
	supplier := suppliers.View{}
	if action != "" {
		supplierID, _ := uuid.Parse(r.PathValue("id"))
		var found bool
		if supplier, found = shown.supplierOf(supplierID); !found {
			http.NotFound(w, r)
			return
		}
	}
	supplierID := supplier.ID
	err = s.change(r, p, func(c changes.Change) error {
		if known {
			return act(c, supplierID, typed)
		}
		added, err := suppliers.Add(c, typed.request())
		supplierID = added.ID
		return err
	})
	refusal, err := refusalOf("suppliers", err)
	if err != nil {
		failed(w, r, err)
		return
	}
	supplier.ID = supplierID
	if refusal != "" && (action == "" || action == "edit") {
		supplierFormOf(w, r, p, supplier, typed, refusal)
		return
	}
	if shown, err = s.suppliersOf(r.Context(), p, nil); err != nil {
		failed(w, r, err)
		return
	}
	supplier, _ = shown.supplierOf(supplier.ID)
	draw(w, r, http.StatusOK, supplierPanel(p, supplier, refusal), contentBeside(p, "suppliers", suppliersList(p, shown)))
}
