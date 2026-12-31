// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package paymentmethods keeps a project's payment methods (UC-014, FR-40): added, renamed, disabled and enabled, and deleted while no expense was paid
// with them (redix-api #140).
package paymentmethods

import (
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/clock"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// Routes keeps a project's payment methods.
type Routes struct {
	database db.DB
	writer   changes.Writer
}

// Map routes the payment methods: reading them for whoever reads the project, as Add entry's picker does, and each change for whoever holds its
// own permission (redix-api #208 R3), in a project not finished (AC-04.1).
func Map(router *web.Router, gate *access.Gate, database db.DB, clock clock.Clock) {
	s := Routes{database: database, writer: changes.Writer{Database: database, Clock: clock}}
	const methods = "/projects/{projectId:guid}/payment-methods"
	// Lists the project's payment methods in order.
	router.Handle("GET", methods, gate.Needs(access.ReadProject, s.list(false)))
	// Lists the active payment methods an entry may choose, in order.
	router.Handle("GET", methods+"/offered", gate.Needs(access.ReadProject, s.list(true)))
	// Adds a payment method, paying from the accounts given.
	router.Handle("POST", methods, gate.Changes(access.AddPaymentMethods, s.add))
	// Renames a payment method and, when they are sent, changes the accounts it pays from.
	router.Handle("PUT", methods+"/{paymentMethodId:guid}", gate.Changes(access.EditPaymentMethods, s.rename))
	// Disables a payment method: it leaves entry and stays on the entries that used it.
	router.Handle("POST", methods+"/{paymentMethodId:guid}/disable", gate.Changes(access.DisablePaymentMethods, s.activate(false)))
	// Enables a disabled payment method again.
	router.Handle("POST", methods+"/{paymentMethodId:guid}/enable", gate.Changes(access.DisablePaymentMethods, s.activate(true)))
	// Deletes a payment method no expense was paid with; one an expense keeps is refused, and can be disabled instead.
	router.Handle("DELETE", methods+"/{paymentMethodId:guid}", gate.Changes(access.DeletePaymentMethods, s.delete))
}

// methodRequest is a payment method as its dialog sends it: its name, and the accounts it pays from.
type methodRequest struct {
	Name     string   `json:"name"`
	PaysFrom PaysFrom `json:"accountIds,omitzero"`
}

// list is the project's payment methods in order: every one, or only the active ones an entry may choose from (AC-40.1).
func (s Routes) list(activeOnly bool) access.Handler {
	return func(w http.ResponseWriter, r *http.Request, _ access.Caller) {
		views, err := MethodsOf(r.Context(), s.database.Queries(), web.ID(r, "projectId"), activeOnly)
		if !changes.Answered(w, r, err) {
			web.JSON(w, r, http.StatusOK, views)
		}
	}
}

// add adds a payment method as CreatePaymentMethod does, paying from the accounts its dialog ticked.
func (s Routes) add(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request methodRequest
	if web.Read(w, r, &request) {
		s.writer.Done(w, r, caller, func(c changes.Change) error {
			_, err := CreatePaymentMethod(c, request.Name, request.PaysFrom)
			return err
		})
	}
}

// rename changes a payment method's name and, when its dialog sends them, the accounts it pays from, as RenamePaymentMethod does.
func (s Routes) rename(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request methodRequest
	if web.Read(w, r, &request) {
		s.writer.Done(w, r, caller, func(c changes.Change) error {
			return RenamePaymentMethod(c, web.ID(r, "paymentMethodId"), request.Name, request.PaysFrom)
		})
	}
}

// activate disables a payment method, so it leaves entry and stays on the entries that used it (AC-40.1), or brings it back, as
// ActivatePaymentMethod does.
func (s Routes) activate(active bool) access.Handler {
	return func(w http.ResponseWriter, r *http.Request, caller access.Caller) {
		s.writer.Done(w, r, caller, func(c changes.Change) error { return ActivatePaymentMethod(c, web.ID(r, "paymentMethodId"), active) })
	}
}

// delete deletes a payment method no expense was paid with: paymentMethodUsed (409) for one an expense keeps, which is disabled instead, as
// DeletePaymentMethod does.
func (s Routes) delete(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	s.writer.Done(w, r, caller, func(c changes.Change) error { return DeletePaymentMethod(c, web.ID(r, "paymentMethodId")) })
}
