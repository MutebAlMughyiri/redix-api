// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// entryStatuses are the statuses the list's filters offer, each by ledger's own name for it, as the app's chips name them (redix-app #104); the
// kinds it offers are shell.EntryKinds, with their words.
var entryStatuses = []ledger.Status{ledger.PendingApproval, ledger.Approved, ledger.Rejected, ledger.Draft}

// entriesTab is the project's entries as the app lists them (UC-028, redix-api #166): searched and filtered by the query, as the app's list asks
// the API, a page at a time; the project list while the caller chooses a project. The error is the database's.
func (s site) entriesTab(r *http.Request, p shell.Page) (templ.Component, error) {
	shown, next, err := s.entriesPageOf(r, p)
	if err != nil {
		return nil, err
	}
	return entriesList(p, r.URL.Query(), shown, next), nil
}

// entriesPageOf is the page of the entries r's query asks, as many as paging.Paging.TakeOf says (redix-api #212 R4, R7, #235 R4), and the mark
// that asks the next. The error is shell.ErrListChanged for a before the project does not hold (redix-api #235 D6), or the database's.
func (s site) entriesPageOf(r *http.Request, p shell.Page) ([]entries.Row, shell.NextMark, error) {
	query := r.URL.Query()
	rows, err := entries.Listed(r.Context(), s.Database.Queries(), p.Project.ID, p.Caller, query, p.Caller.Paging.TakeOf(query))
	if refused := (changes.Refusal{}); errors.As(err, &refused) && refused.Code == "listChanged" {
		return nil, shell.NextMark{}, shell.ErrListChanged
	}
	return rows, shell.MarkAfter(p.Caller.Paging, rows, "entries", query), err
}

// entriesNext is Entries' page after the entry the request's before names, as the list's filters keep them (findings row 383, redix-api #235
// R5).
func (s site) entriesNext(r *http.Request, p shell.Page) (templ.Component, error) {
	shown, next, err := s.entriesPageOf(r, p)
	return templ.Join(entriesPage(p, shown), shell.NextPageMark(next, true)), err
}

// entriesCount is the line under Entries' filters, «عدد القيود: 12 من 48»: the entries the search keeps of those the person sees, asked on its
// own once the list is drawn, so the list never waits for the count (the owner, 24 Nov 2026, findings row 337); 404 outside a project.
func (s site) entriesCount(w http.ResponseWriter, r *http.Request, p shell.Page) {
	if !p.InProject() {
		http.NotFound(w, r)
		return
	}
	counted, err := entries.Counted(r.Context(), s.Database.Queries(), p.Project.ID, p.Caller, r.URL.Query())
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	shell.Draw(w, r, http.StatusOK, entriesCountLine(p, counted))
}

// kindFilter is Entries' kind filter as the approved design draws it (redix-api #183): the kinds by their names, each chosen when query holds it.
func kindFilter(p shell.Page, query url.Values) shell.Filter {
	kinds := shell.Filter{Id: "entries.kindChoice", Label: translations.EntriesKind, Several: true}
	for kind, word := range shell.EntryKinds[:ledger.Distribution] {
		name := ledger.Kind(kind).Name()
		kinds.Choices = append(kinds.Choices, shell.FilterChoice{Id: "entries.kind." + name, Name: "kinds", Value: name, Word: p.Words.Of(word),
			Chosen: slices.Contains(query["kinds"], name)})
	}
	return kinds
}

// statusFilter is Entries' status filter as the approved design draws it (redix-api #183): the statuses, each chosen when query holds it.
func statusFilter(p shell.Page, query url.Values) shell.Filter {
	statuses := shell.Filter{Id: "entries.statusChoice", Label: translations.EntriesStatus, Several: true}
	for _, status := range entryStatuses {
		name := status.Name()
		statuses.Choices = append(statuses.Choices, shell.FilterChoice{Id: "entries.status." + name, Name: "statuses", Value: name, Word: p.Words.Of(status.Word()),
			Chosen: slices.Contains(query["statuses"], name)})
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
func (s site) entryDetails(w http.ResponseWriter, r *http.Request, p shell.Page) {
	entryID, _ := uuid.Parse(r.PathValue("id"))
	row, found, err := entries.RowOf(r.Context(), s.Database.Queries(), p.Project.ID, p.Caller, entryID)
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	if !found || !p.InProject() {
		http.NotFound(w, r)
		return
	}
	shell.Draw(w, r, http.StatusOK, entryPanel(p, row, shell.Said{Asking: r.URL.Query().Get("asking")}))
}

// PanelOf is the entry entryID in the details panel beside Entries, as an opened notification shows it (openNotification), read through the
// rule the app's route answers (entries.RowOf); false for an entry p's caller does not see. The error is the database's.
func PanelOf(ctx context.Context, read *store.Queries, p shell.Page, entryID uuid.UUID) (templ.Component, bool, error) {
	row, found, err := entries.RowOf(ctx, read, p.Project.ID, p.Caller, entryID)
	return entryPanel(p, row, shell.Said{}), found, err
}

// entryAction runs an action on the entry the path names - approve, reject, send, describe, remove or restore - through the rule the app's route runs, behind the
// same gate, in one change, and answers the panel again saying what it did or why it could not, the entry's row in the list beside it; a removed entry
// leaves the list, an approved one offering «تراجع» to bring it back (redix-api #166, findings row 608). 404 with no project; 403 without the
// permission the action needs; in a finished project the panel says it cannot change (AC-04.1).
func (s site) entryAction(action panelAction) func(http.ResponseWriter, *http.Request, shell.Page) {
	return func(w http.ResponseWriter, r *http.Request, p shell.Page) {
		if !p.InProject() {
			http.NotFound(w, r)
			return
		}
		if !p.May(action.needs) {
			s.Forbidden(w, r, p, action.needs)
			return
		}
		entryID, _ := uuid.Parse(r.PathValue("id"))
		if p.Finished() {
			s.answerEntry(w, r, p, entryID, shell.Said{Refusal: shell.ProjectFinished})
			return
		}
		shown := shell.Said{Notice: action.notice}
		err := s.Change(r, p, func(c changes.Change) error { return action.act(c, r, p.Caller, entryID, &shown) })
		if refused, isRefusal := errors.AsType[changes.Refusal](err); isRefusal {
			shown, err = shell.Said{Refusal: refusalWord(refused, action.refusals)}, nil
		}
		if shown.Refusal == translations.ApprovalsReasonRequired {
			shown.Asking = action.path
		}
		if err != nil {
			shell.Failed(w, r, err)
			return
		}
		s.answerEntry(w, r, p, entryID, shown)
	}
}

// approveEntry approves the entry entryID, writing into shown why an approval left it waiting.
func approveEntry(c changes.Change, _ *http.Request, caller access.Caller, entryID uuid.UUID, shown *shell.Said) error {
	_, notApproved, err := entries.ApproveEach(c, caller, []uuid.UUID{entryID})
	if err == nil && len(notApproved) > 0 {
		*shown = shell.Said{Refusal: shell.RefusalKey("approvals", notApproved[0].Code)}
	}
	return err
}

// removeEntry removes the entry entryID, writing into shown the «تراجع» its removal offers.
func removeEntry(c changes.Change, _ *http.Request, caller access.Caller, entryID uuid.UUID, shown *shell.Said) error {
	restorable, err := entries.Remove(c, caller, entryID)
	shown.Undo = restorable
	return err
}

// answerEntry answers the details panel with the entry entryID as it now stands and what shown says, its row in the list beside it; once the
// entry has left the list, the panel says so and the row leaves too.
func (s site) answerEntry(w http.ResponseWriter, r *http.Request, p shell.Page, entryID uuid.UUID, shown shell.Said) {
	row, found, err := entries.RowOf(r.Context(), s.Database.Queries(), p.Project.ID, p.Caller, entryID)
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	if !found {
		shell.Draw(w, r, http.StatusOK, entryGone(p, entryID, shown))
		return
	}
	shell.Draw(w, r, http.StatusOK, entryPanel(p, row, shown), rowBeside(p, row))
}

// panelAction is one of an entry's actions in the details panel, on a route of its own: the permission it needs before its own rule runs, as the
// app's route gate asks it (access.Gate.Changes), each its own (redix-api #208 R3) and removing only that the project is read, the entry deciding
// the rest; the rule the app's route runs; what the panel says once it is done; and whose words its refusal takes (findings row 776).
type panelAction struct {
	path     string
	needs    access.Permission
	act      func(c changes.Change, r *http.Request, caller access.Caller, entryID uuid.UUID, shown *shell.Said) error
	notice   string
	refusals string
}

// panelActions are an entry's actions in the details panel: a rejection's refusal in Approvals' words, as the app's reason sheet says it, and a
// description's in the form's.
var panelActions = []panelAction{
	{"approve", access.ApproveEntries, approveEntry, "", "entries"},
	{"send", access.SendEntries, func(c changes.Change, _ *http.Request, caller access.Caller, entryID uuid.UUID, _ *shell.Said) error {
		return entries.Submit(c, caller, entryID)
	}, translations.ExpensesSent, "entries"},
	{"reject", access.RejectEntries, func(c changes.Change, r *http.Request, caller access.Caller, entryID uuid.UUID, _ *shell.Said) error {
		return entries.Reject(c, caller, entryID, rejectionReason(r))
	}, "", "approvals"},
	{"describe", access.DescribeEntries, func(c changes.Change, r *http.Request, caller access.Caller, entryID uuid.UUID, _ *shell.Said) error {
		return entries.Describe(c, caller, entryID, r.FormValue("description"))
	}, "", "expenses"},
	{"remove", access.ReadProject, removeEntry, translations.SwipeRemoved, "entries"},
	{"restore", access.RestoreEntries, func(c changes.Change, _ *http.Request, caller access.Caller, entryID uuid.UUID, _ *shell.Said) error {
		return entries.Restore(c, caller, entryID)
	}, "", "entries"},
}

// refusalWord is the word of a refusal of an entry's action, as the app says it: an entry no longer there, one the caller may not take away, or
// the refusal's own code under the action's words.
func refusalWord(refused changes.Refusal, words string) string {
	switch {
	case refused.Status == http.StatusNotFound:
		return translations.ApprovalsUnknownEntry
	case refused.Code == "":
		return translations.EntriesNotYours
	default:
		return shell.RefusalKey(words, refused.Code)
	}
}

// rowID is the id of an entry's row in the list in front: Approvals' card, or the Entries' and the home's row, which an action's answer finds.
func rowID(p shell.Page, entryID uuid.UUID) string {
	if p.View.Active == "approvals" {
		return "approvals.card." + entryID.String()
	}
	return "entries.row." + entryID.String()
}

// changeRefusal is why p's caller may not change row, "" while they may, as the entry's own rule decides it (entries.Row.ChangeRefusal,
// findings row 398) and the app says it.
func changeRefusal(p shell.Page, row entries.Row) string {
	if row.ChangeRefusal == "" {
		return ""
	}
	return p.Words.Of(shell.RefusalKey("expenses", row.ChangeRefusal))
}

// describeRefusal is why p's caller may not change row's description, "" while they may, as entries.Describe decides it (AC-50.2).
func describeRefusal(p shell.Page, row entries.Row) string {
	return entryRefusal(p, access.DescribeEntries, row.DescribeRefusal)
}

// removeRefusal is why p's caller may not take row away, "" while they may, as entries.Remove decides it (findings row 376, redix-api #208 R1).
func removeRefusal(p shell.Page, row entries.Row) string {
	return entryRefusal(p, row.RemovedWith, row.RemoveRefusal)
}

// entryRefusal is why p's caller may not act on an entry with permission: the project finished or the permission missing, then code, the
// entry's own refusal its row carries, in the app's words (redix-api #225 row 595).
func entryRefusal(p shell.Page, permission access.Permission, code string) string {
	if reason := p.Refusal(permission); reason != "" || code == "" {
		return reason
	}
	return p.Words.Of(shell.RefusalKey("expenses", code))
}

// rejectionReason is the reason a rejection gives: what was typed, or the quick reason chosen when nothing was (the app's ReasonSheet).
func rejectionReason(r *http.Request) string {
	if typed := strings.TrimSpace(r.PostFormValue("reason")); typed != "" {
		return typed
	}
	return r.PostFormValue("quick")
}
