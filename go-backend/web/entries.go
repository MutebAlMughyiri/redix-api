// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"errors"
	"net/http"
	"net/url"
	"slices"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/a-h/templ"
	"github.com/google/uuid"
)

// entryKinds and entryStatuses are the kinds and statuses the list's filters offer, each by ledger's own name for it, the kinds with their words,
// as the app's chips name them (redix-app #104), a payout and a sale by their sides' (redix-api #229); a kind's word is also how an account's history names an entry of it.
var (
	entryKinds = [...]string{ledger.Purchase: translations.EntriesPurchases, ledger.ContractorPayment: translations.EntriesContractorPayments, ledger.Revenue: translations.CategoriesSideRevenue,
		ledger.PartnersEquity: translations.CategoriesSidePartnersEquity, ledger.Distribution: translations.CategoriesSidePartnersEquity,
		ledger.Sale: translations.CategoriesSideRevenue}
	entryStatuses = []ledger.Status{ledger.PendingApproval, ledger.Approved, ledger.Rejected, ledger.Draft}
)

// entriesTab is the project's entries as the app lists them (UC-028, redix-api #166): searched and filtered by the query, as the app's list asks
// the API, a page at a time; the project list while the caller chooses a project. The error is the database's.
func (s site) entriesTab(r *http.Request, p page) (templ.Component, error) {
	shown, next, err := s.entriesPageOf(r, p)
	if err != nil {
		return nil, err
	}
	return entriesList(p, r.URL.Query(), shown, next), nil
}

// entriesPageOf is the page of the entries r's query asks, as many as paging.Paging.TakeOf says (redix-api #212 R4, R7, #235 R4), and the mark
// that asks the next. The error is errListChanged for a before the project does not hold (redix-api #235 D6), or the database's.
func (s site) entriesPageOf(r *http.Request, p page) ([]entries.Row, nextMark, error) {
	query := r.URL.Query()
	rows, err := entries.Listed(r.Context(), s.Database.Queries(), p.project.ID, p.caller, query, p.caller.Paging.TakeOf(query))
	if refused := (changes.Refusal{}); errors.As(err, &refused) && refused.Code == "listChanged" {
		return nil, nextMark{}, errListChanged
	}
	return rows, markAfter(p.caller.Paging, rows, "entries", query), err
}

// entriesNext is Entries' page after the entry the request's before names, as the list's filters keep them (findings row 383, redix-api #235
// R5).
func (s site) entriesNext(r *http.Request, p page) (templ.Component, error) {
	shown, next, err := s.entriesPageOf(r, p)
	return templ.Join(entriesPage(p, shown), nextPageMark(next, true)), err
}

// entriesCount is the line under Entries' filters, «عدد القيود: 12 من 48»: the entries the search keeps of those the person sees, asked on its
// own once the list is drawn, so the list never waits for the count (the owner, 24 Nov 2026, findings row 337); 404 outside a project.
func (s site) entriesCount(w http.ResponseWriter, r *http.Request, p page) {
	if !p.inProject() {
		http.NotFound(w, r)
		return
	}
	counted, err := entries.Counted(r.Context(), s.Database.Queries(), p.project.ID, p.caller, r.URL.Query())
	if err != nil {
		failed(w, r, err)
		return
	}
	draw(w, r, http.StatusOK, entriesCountLine(p, counted))
}

// kindFilter is Entries' kind filter as the approved design draws it (redix-api #183): the kinds by their names, each chosen when query holds it.
func kindFilter(p page, query url.Values) filter {
	kinds := filter{id: "entries.kindChoice", label: translations.EntriesKind, several: true}
	for kind, word := range entryKinds[:ledger.Distribution] {
		name := ledger.Kind(kind).Name()
		kinds.choices = append(kinds.choices, filterChoice{id: "entries.kind." + name, name: "kinds", value: name, word: p.words.Of(word),
			chosen: slices.Contains(query["kinds"], name)})
	}
	return kinds
}

// statusFilter is Entries' status filter as the approved design draws it (redix-api #183): the statuses, each chosen when query holds it.
func statusFilter(p page, query url.Values) filter {
	statuses := filter{id: "entries.statusChoice", label: translations.EntriesStatus, several: true}
	for _, status := range entryStatuses {
		name := status.Name()
		statuses.choices = append(statuses.choices, filterChoice{id: "entries.status." + name, name: "statuses", value: name, word: p.words.Of(status.Word()),
			chosen: slices.Contains(query["statuses"], name)})
	}
	return statuses
}

// narrows says whether query narrows the list at all, so Clear has something to clear.
func narrows(query url.Values) bool {
	for _, name := range []string{"text", "mine", "kinds", "statuses", "from", "to", "number"} {
		if query.Get(name) != "" {
			return true
		}
	}
	return false
}

// entryDetails is an entry of the project in the details panel, as the lists show it (redix-api #166): 404 for one the caller does not see, and
// the sign-in form in the whole shell for a session that ended.
func (s site) entryDetails(w http.ResponseWriter, r *http.Request, p page) {
	entryID, _ := uuid.Parse(r.PathValue("id"))
	row, found, err := entries.RowOf(r.Context(), s.Database.Queries(), p.project.ID, p.caller, entryID)
	if err != nil {
		failed(w, r, err)
		return
	}
	if !found || !p.inProject() {
		http.NotFound(w, r)
		return
	}
	draw(w, r, http.StatusOK, entryPanel(p, row, said{asking: r.URL.Query().Get("asking")}))
}

// said is what the details panel says beside an entry: what an action just did, why it could not, or what an action asks first - "remove" its
// question, "reject" its reason.
type said struct {
	notice, refusal, asking string
	// values fill the notice's or the refusal's places, such as the name of the set it is over.
	values []string
	// undo offers «تراجع» for an approved entry just removed softly, as the app's bar does (findings row 608).
	undo bool
}

// entryAction runs an action on the entry the path names - approve, reject, send, describe, remove or restore - through the rule the app's route runs, behind the
// same gate, in one change, and answers the panel again saying what it did or why it could not, the entry's row in the list beside it; a removed entry
// leaves the list, an approved one offering «تراجع» to bring it back (redix-api #166, findings row 608). 404 for an action there is none of, or with no project; 403 without the permission the action needs; in a
// finished project the panel says it cannot change (AC-04.1).
func (s site) entryAction(w http.ResponseWriter, r *http.Request, p page) {
	action := r.PathValue("action")
	needs, known := actionNeeds[action]
	if !p.inProject() || !known {
		http.NotFound(w, r)
		return
	}
	if !p.may(needs) {
		s.forbidden(w, r, p, needs)
		return
	}
	entryID, _ := uuid.Parse(r.PathValue("id"))
	if p.finished() {
		s.answerEntry(w, r, p, entryID, said{refusal: projectFinished})
		return
	}
	shown := said{notice: map[string]string{"send": translations.ExpensesSent, "remove": translations.SwipeRemoved}[action]}
	err := s.change(r, p, func(c changes.Change) error {
		switch action {
		case "approve":
			_, notApproved, err := entries.ApproveEach(c, p.caller, []uuid.UUID{entryID})
			if err == nil && len(notApproved) > 0 {
				shown = said{refusal: refusalKey("approvals", notApproved[0].Code)}
			}
			return err
		case "send":
			return entries.Submit(c, p.caller, entryID)
		case "reject":
			return entries.Reject(c, p.caller, entryID, rejectionReason(r))
		case "describe":
			return entries.Describe(c, p.caller, entryID, r.FormValue("description"))
		case "restore":
			return entries.Restore(c, p.caller, entryID)
		default:
			restorable, err := entries.Remove(c, p.caller, entryID)
			shown.undo = restorable
			return err
		}
	})
	if refused, isRefusal := errors.AsType[changes.Refusal](err); isRefusal {
		shown, err = said{refusal: refusalWord(refused, action)}, nil
	}
	if action == "reject" && shown.refusal == translations.ApprovalsReasonRequired {
		shown.asking = "reject"
	}
	if err != nil {
		failed(w, r, err)
		return
	}
	s.answerEntry(w, r, p, entryID, shown)
}

// answerEntry answers the details panel with the entry entryID as it now stands and what shown says, its row in the list beside it; once the
// entry has left the list, the panel says so and the row leaves too.
func (s site) answerEntry(w http.ResponseWriter, r *http.Request, p page, entryID uuid.UUID, shown said) {
	row, found, err := entries.RowOf(r.Context(), s.Database.Queries(), p.project.ID, p.caller, entryID)
	if err != nil {
		failed(w, r, err)
		return
	}
	if !found {
		draw(w, r, http.StatusOK, entryGone(p, entryID, shown))
		return
	}
	draw(w, r, http.StatusOK, entryPanel(p, row, shown), rowBeside(p, row))
}

// actionNeeds is the permission each of an entry's actions needs before its own rule runs, as the app's route gate asks it (access.Gate.Changes):
// each its own (redix-api #208 R3), and removing only that the project is read, the entry deciding the rest.
var actionNeeds = map[string]access.Permission{"approve": access.ApproveEntries, "reject": access.RejectEntries, "send": access.SendEntries,
	"describe": access.DescribeEntries, "remove": access.ReadProject, "restore": access.RestoreEntries}

// refusalWord is the word of a refusal of an entry's action, as the app says it: an entry no longer there, one the caller may not take away, or
// the refusal's own code - under Approvals' words for a rejection, as the app's reason sheet says it, and the form's for a description.
func refusalWord(refused changes.Refusal, action string) string {
	switch {
	case refused.Status == http.StatusNotFound:
		return translations.ApprovalsUnknownEntry
	case refused.Code == "":
		return translations.EntriesNotYours
	case action == "reject":
		return refusalKey("approvals", refused.Code)
	case action == "describe":
		return refusalKey("expenses", refused.Code)
	default:
		return refusalKey("entries", refused.Code)
	}
}

// rowID is the id of an entry's row in the list in front: Approvals' card, or the Entries' and the home's row, which an action's answer finds.
func (p page) rowID(entryID uuid.UUID) string {
	if p.view.Active == "approvals" {
		return "approvals.card." + entryID.String()
	}
	return "entries.row." + entryID.String()
}

// changeRefusal is why p's caller may not change row, "" while they may, as the entry's own rule decides it (entries.Row.ChangeRefusal,
// findings row 398) and the app says it.
func (p page) changeRefusal(row entries.Row) string {
	if row.ChangeRefusal == "" {
		return ""
	}
	return p.words.Of(refusalKey("expenses", row.ChangeRefusal))
}

// describeRefusal is why p's caller may not change row's description, "" while they may, as entries.Describe decides it (AC-50.2).
func (p page) describeRefusal(row entries.Row) string {
	return p.entryRefusal(access.DescribeEntries, row.DescribeRefusal)
}

// removeRefusal is why p's caller may not take row away, "" while they may, as entries.Remove decides it (findings row 376, redix-api #208 R1).
func (p page) removeRefusal(row entries.Row) string {
	return p.entryRefusal(row.RemovedWith, row.RemoveRefusal)
}

// entryRefusal is why p's caller may not act on an entry with permission: the project finished or the permission missing, then code, the
// entry's own refusal its row carries, in the app's words (redix-api #225 row 595).
func (p page) entryRefusal(permission access.Permission, code string) string {
	if reason := p.refusal(permission); reason != "" || code == "" {
		return reason
	}
	return p.words.Of(refusalKey("expenses", code))
}
