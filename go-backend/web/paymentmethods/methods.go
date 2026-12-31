// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package paymentmethods

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/accounts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/paymentmethods"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// methodsShown is Payment methods as the app's screen shows them (AC-40.1): every method in order, with the accounts it pays from, and the
// project's accounts to tick.
type methodsShown struct {
	all      []paymentmethods.PaymentMethod
	accounts []accounts.View
}

// methodOf is the method with methodID.
func (s methodsShown) methodOf(methodID uuid.UUID) (paymentmethods.PaymentMethod, bool) {
	return shell.Found(s.all, methodID, func(method paymentmethods.PaymentMethod) uuid.UUID { return method.ID })
}

// activeAccounts are the accounts a method's dialog ticks: the active ones, as the app's AccountTicks lists them.
func (s methodsShown) activeAccounts() []accounts.View {
	return slices.DeleteFunc(slices.Clone(s.accounts), func(account accounts.View) bool { return !account.IsActive })
}

// paysFromLine is what a method's row says it pays from, as the app's row does: the accounts' names, apart by the Arabic comma.
func (s methodsShown) paysFromLine(p shell.Page, method paymentmethods.PaymentMethod) string {
	var names []string
	for _, account := range s.accounts {
		if slices.Contains(method.AccountIDs, account.ID) {
			names = append(names, account.Name)
		}
	}
	return shell.Labelled(p.Words.Of(translations.PaymentMethodsPaysFrom), strings.Join(names, p.Words.Of(translations.CommonListSeparator)))
}

// methodsOf is Payment methods, read through the rules the app's routes answer (paymentmethods.MethodsOf, accounts.ListOf). The error is the
// database's.
func (s site) methodsOf(ctx context.Context, p shell.Page) (methodsShown, error) {
	read := s.Database.Queries()
	methods, err := paymentmethods.MethodsOf(ctx, read, p.Project.ID, false)
	listed, accountsErr := accounts.ListOf(ctx, read, p.Project.ID, p.Caller, accounts.EveryAccount)
	return methodsShown{all: methods, accounts: listed}, errors.Join(err, accountsErr)
}

// paymentMethodsTab is Payment methods in its tab (AC-40.1, redix-api #174), for whoever sees the payment methods.
func (s site) paymentMethodsTab(r *http.Request, p shell.Page) (templ.Component, error) {
	shown, err := s.methodsOf(r.Context(), p)
	return methodsList(p, shown), err
}

// methodDetails is a payment method in the details panel, or its form as the app's dialog asks it: New payment method (id new), Rename
// (asking=rename) and Delete asked first (asking=delete). 403 without SeePaymentMethods; 404 for a form without its own permission
// (methodActionNamed), or for a method the project does not hold.
func (s site) methodDetails(w http.ResponseWriter, r *http.Request, p shell.Page) {
	asking := r.URL.Query().Get("asking")
	if r.PathValue("id") == "new" {
		asking = "add"
	}
	if action, asks := methodActionNamed(asking); !p.InProject() || asks && p.Refusal(action.needs) != "" {
		http.NotFound(w, r)
		return
	}
	shown, err := s.methodsOf(r.Context(), p)
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	if r.PathValue("id") == "new" {
		every := paymentmethods.PaymentMethod{}
		for _, account := range shown.activeAccounts() {
			every.AccountIDs = append(every.AccountIDs, account.ID)
		}
		shell.Draw(w, r, http.StatusOK, methodForm(p, shown, every, "", ""))
		return
	}
	methodID, _ := uuid.Parse(r.PathValue("id"))
	method, found := shown.methodOf(methodID)
	switch {
	case !found:
		http.NotFound(w, r)
	case asking == "rename":
		shell.Draw(w, r, http.StatusOK, methodForm(p, shown, method, method.Name, ""))
	default:
		shell.Draw(w, r, http.StatusOK, methodPanel(p, shown, method, shell.Said{Asking: asking}))
	}
}

// tickedAccounts is the accounts a method's form ticked.
func tickedAccounts(r *http.Request) []uuid.UUID {
	var ids []uuid.UUID
	for _, id := range r.PostForm["account"] {
		if parsed, err := uuid.Parse(id); err == nil {
			ids = append(ids, parsed)
		}
	}
	return ids
}

// keepMethod keeps New payment method (POST /payment-method/new/add), Rename (…/{id}/rename), Disable, Enable or Delete (…/{id}/disable,
// …/enable, …/delete) through the rule the app's route runs, and answers the method's panel, Payment methods beside it, or Payment methods alone
// once deleted; refused, the form or the panel says why in the app's words. 403 without the action's own permission; 404 for a
// method the project does not hold; a finished project changes nothing (AC-04.1).
func (s site) keepMethod(action panelAction) func(http.ResponseWriter, *http.Request, shell.Page) {
	return func(w http.ResponseWriter, r *http.Request, p shell.Page) {
		if !p.InProject() || r.ParseForm() != nil {
			http.NotFound(w, r)
			return
		}
		if !p.May(action.needs) {
			s.Forbidden(w, r, p, action.needs)
			return
		}
		shown, err := s.methodsOf(r.Context(), p)
		if err != nil {
			shell.Failed(w, r, err)
			return
		}
		methodID, _ := uuid.Parse(r.PathValue("id"))
		method, found := shown.methodOf(methodID)
		if !action.adds && !found {
			http.NotFound(w, r)
			return
		}
		err = s.Change(r, p, func(c changes.Change) (err error) {
			methodID, err = action.act(c, r, methodID)
			return err
		})
		refusal, err := shell.RefusalOf("paymentMethods", err)
		if err != nil {
			shell.Failed(w, r, err)
			return
		}
		if refusal != "" {
			if action.form {
				method.AccountIDs = tickedAccounts(r)
				shell.Draw(w, r, http.StatusOK, methodForm(p, shown, method, r.PostFormValue("name"), refusal))
				return
			}
			shell.Draw(w, r, http.StatusOK, methodPanel(p, shown, method, shell.Said{Refusal: refusal}))
			return
		}
		s.drawKept(w, r, p, methodID, action.deletes)
	}
}

// panelAction is New payment method, Rename, Disable, Enable or Delete, on a route of its own: the rule the app's route runs, answering the
// method's id, the new one's when it adds one; whether a refusal shows the form again; and whether the method leaves the panel once it is done
// (findings row 776), and the permission it asks (redix-api #208 R3).
type panelAction struct {
	path                string
	needs               access.Permission
	act                 func(c changes.Change, r *http.Request, methodID uuid.UUID) (uuid.UUID, error)
	adds, form, deletes bool
}

// newMethod is what New payment method posts, on the path of a method still new.
var newMethod = panelAction{path: "add", needs: access.AddPaymentMethods, adds: true, form: true, act: func(c changes.Change, r *http.Request, _ uuid.UUID) (uuid.UUID, error) {
	return paymentmethods.CreatePaymentMethod(c, r.PostFormValue("name"), paymentmethods.PaysFromAccounts(tickedAccounts(r)))
}}

// panelActions are what the details panel does to a payment method the path names.
var panelActions = []panelAction{
	{path: "rename", needs: access.EditPaymentMethods, form: true, act: func(c changes.Change, r *http.Request, methodID uuid.UUID) (uuid.UUID, error) {
		return methodID, paymentmethods.RenamePaymentMethod(c, methodID, r.PostFormValue("name"), paymentmethods.PaysFromAccounts(tickedAccounts(r)))
	}},
	{path: "disable", needs: access.DisablePaymentMethods, act: func(c changes.Change, _ *http.Request, methodID uuid.UUID) (uuid.UUID, error) {
		return methodID, paymentmethods.ActivatePaymentMethod(c, methodID, false)
	}},
	{path: "enable", needs: access.DisablePaymentMethods, act: func(c changes.Change, _ *http.Request, methodID uuid.UUID) (uuid.UUID, error) {
		return methodID, paymentmethods.ActivatePaymentMethod(c, methodID, true)
	}},
	{path: "delete", needs: access.DeletePaymentMethods, deletes: true, act: func(c changes.Change, _ *http.Request, methodID uuid.UUID) (uuid.UUID, error) {
		return methodID, paymentmethods.DeletePaymentMethod(c, methodID)
	}},
}

// methodActionNamed is the action whose form the details panel's address asks for, New payment method's among them; false for an address that
// asks none.
func methodActionNamed(asking string) (panelAction, bool) {
	for _, action := range append([]panelAction{newMethod}, panelActions...) {
		if action.path == asking {
			return action, true
		}
	}
	return panelAction{}, false
}

// drawKept draws the payment methods as they now stand, with methodID's details panel beside them unless it was deleted.
func (s site) drawKept(w http.ResponseWriter, r *http.Request, p shell.Page, methodID uuid.UUID, deleted bool) {
	shown, err := s.methodsOf(r.Context(), p)
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	if deleted {
		shell.Draw(w, r, http.StatusOK, shell.ContentBeside(p, "paymentMethods", methodsList(p, shown)))
		return
	}
	method, _ := shown.methodOf(methodID)
	shell.Draw(w, r, http.StatusOK, methodPanel(p, shown, method, shell.Said{}), shell.ContentBeside(p, "paymentMethods", methodsList(p, shown)))
}

// methodFormPath is where a method's form keeps it: New payment method adds one, Rename names the one it has.
func methodFormPath(method paymentmethods.PaymentMethod) string {
	if method.ID == uuid.Nil {
		return "/payment-method/new/add"
	}
	return "/payment-method/" + method.ID.String() + "/rename"
}
