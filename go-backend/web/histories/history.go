// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package histories

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/accounts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history/histories"

	"github.com/a-h/templ"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/statement"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// historyRow is one line of a history as the web shows it, as the app's HistoryLine says it: what was done, who did it and when, and its kind,
// which marks it.
type historyRow struct {
	id              int64
	kind, what, who string
}

// history is a page of one of the project's histories as the app's history screens show it (redix-api #167, #168): its name - its tab's and the
// prefix of its ids -, its rows, the query that chose them, the people to narrow it by, where its next page is asked, how many rows a full page
// holds, the person's number of rows (redix-api #212 R7, #235 R9), and the project's time zone its times are told in. Every history page is drawn from it.
type history struct {
	name         string
	rows         []historyRow
	query        url.Values
	members      []store.MembersRow
	next         string
	numberOfRows int
	location     *time.Location
}

// historyOf is a history page named name, its next page asked at next, for query: the project's members, its page size and time zone, its rows
// to come. The error is the database's.
func (s site) historyOf(ctx context.Context, p shell.Page, name, next string, query url.Values) (history, error) {
	read := s.Database.Queries()
	members, err := read.Members(ctx, p.Project.ID)
	return history{name: name, query: query, members: members, next: next, numberOfRows: p.Caller.Paging.Size, location: p.Location()}, err
}

// more is the mark under this page, asking the page after it as the person scrolls while this one is full - the same filters, after its last
// line - (redix-api #235 R5).
func (h history) more() shell.NextMark {
	mark := shell.NextMark{List: h.name, Rows: h.name + ".lines"}
	if len(h.rows) != h.numberOfRows {
		return mark
	}
	next := url.Values{}
	for key, values := range h.query {
		if key != "before" {
			next[key] = values
		}
	}
	next.Set("before", strconv.FormatInt(h.rows[len(h.rows)-1].id, 10))
	mark.Address = h.next + "?" + next.Encode()
	return mark
}

// personFilter is a history's person filter as the approved design draws it (redix-api #183): everyone, then each member, the one query holds
// chosen.
func (h history) personFilter(p shell.Page) shell.Filter {
	people := shell.Filter{Id: h.name + ".personChoice", Label: translations.HistoryPerson, Choices: []shell.FilterChoice{{Id: h.name + ".personChoice.option.none", Name: "by",
		Word: p.Words.Of(translations.HistoryAll), Chosen: h.query.Get("by") == ""}}}
	for _, member := range h.members {
		people.Choices = append(people.Choices, shell.FilterChoice{Id: h.name + ".person." + member.ID.String(), Name: "by", Value: member.ID.String(), Word: member.DisplayName,
			Chosen: member.ID.String() == h.query.Get("by")})
	}
	return people
}

// kindFilter is a history's kind filter as the approved design draws it (redix-api #183): every kind, then each of kinds, the one query holds
// chosen.
func (h history) kindFilter(p shell.Page, kinds []histories.HistoryArea) shell.Filter {
	areas := shell.Filter{Id: h.name + ".kindChoice", Label: translations.HistoryKind, Choices: []shell.FilterChoice{{Id: h.name + ".all", Name: "area", Word: p.Words.Of(translations.HistoryAll),
		Chosen: h.query.Get("area") == ""}}}
	for _, area := range kinds {
		kind := area.Name()
		areas.Choices = append(areas.Choices, shell.FilterChoice{Id: h.name + ".kind." + kind, Name: "area", Value: kind, Word: p.Words.Of("history.area." + kind),
			Chosen: kind == h.query.Get("area")})
	}
	return areas
}

// when is who did a line and when, in the project's time, as the app's line says it: an approval says who approved it.
func (h history) when(p shell.Page, by string, approved bool, at moment.Moment) string {
	if approved {
		by = p.Words.Of(translations.HistoryApprovedBy, by)
	}
	return shell.PartsLine(by, shell.MomentText(at, h.location))
}

// historyMore is the route answering the next page of the history its tab names, which of reads, added after the last line, with the mark
// again while there is more; 404 for a history the caller may not read.
func (s site) historyMore(name string, of func(context.Context, shell.Page, url.Values) (history, error)) http.HandlerFunc {
	return s.Working(func(w http.ResponseWriter, r *http.Request, p shell.Page) {
		if (!p.InProject() && name != "myHistory") || p.TabRefusal(name) != "" {
			http.NotFound(w, r)
			return
		}
		shown, err := of(r.Context(), p, r.URL.Query())
		if err != nil {
			shell.Failed(w, r, err)
			return
		}
		shell.Draw(w, r, http.StatusOK, historyRows(shown), shell.NextPageMark(shown.more(), true))
	})
}

// approvalHistoryOf is the page of the approval history query asks, through the rule the app's route answers (histories.ApprovalHistoryOf): each
// decision as the app's line says it - the entry's item, supplier and amount, and a rejection's reason. The error is the database's.
func (s site) approvalHistoryOf(ctx context.Context, p shell.Page, query url.Values) (history, error) {
	shown, err := s.historyOf(ctx, p, "approvalHistory", "/approval-history", query)
	if err != nil {
		return history{}, err
	}
	lines, err := histories.ApprovalHistoryOf(ctx, s.Database.Queries(), p.Project.ID, p.Caller, query)
	if err != nil {
		return history{}, err
	}
	for _, line := range lines {
		key := translations.HistoryEntryApproved
		if !line.IsApproved() {
			key = translations.HistoryEntryRejected
		}
		shown.rows = append(shown.rows, historyRow{id: line.ID, kind: line.Kind.Name(), what: p.Words.Of(key, shell.PartsLine(line.Table, line.Party, statement.Money(line.Amount)), line.Reason),
			who: shown.when(p, line.By, line.IsApproved(), line.At)})
	}
	return shown, nil
}

// accountHistoryOf is the page of the account history query asks, through the rule the app's route answers (histories.AccountHistoryOf): each line
// as the app's says it, an approved entry's saying who approved it. An account no longer in the project lists nothing. The error is the
// database's.
func (s site) accountHistoryOf(ctx context.Context, p shell.Page, query url.Values) (history, error) {
	shown, err := s.historyOf(ctx, p, "accountHistory", "/account-history", query)
	if err != nil {
		return history{}, err
	}
	lines, err := histories.AccountHistoryOf(ctx, s.Database.Queries(), p.Project.ID, p.Caller, query)
	if _, isRefusal := errors.AsType[changes.Refusal](err); !isRefusal && err != nil {
		return history{}, err
	}
	for _, line := range lines {
		kind := line.Kind.Name()
		shown.rows = append(shown.rows, historyRow{id: line.ID, kind: kind, what: p.Words.Of("history."+kind, accountLineValues(p, line)...),
			who: shown.when(p, line.By, line.IsEntry(), line.At)})
	}
	return shown, nil
}

// accountLineValues are what fills an account history line's word, as the app's AccountHistoryKind fills it.
func accountLineValues(p shell.Page, line histories.AccountLine) []string {
	money := statement.Money(line.Amount)
	switch line.Kind {
	case histories.AccountChanged:
		return []string{line.Account, p.Words.Of(translations.HistoryNameWas, line.NameWas)}
	case histories.AccountCustodianChanged:
		if line.Custodian == "" {
			return []string{line.Account, p.Words.Of(translations.AccountsNoCustodian)}
		}
		return []string{line.Account, line.Custodian}
	case histories.AccountTransfer:
		return []string{money, line.Account, line.OtherAccount}
	case histories.AccountEntryIn, histories.AccountEntryOut:
		return []string{p.Words.Of(shell.EntryKinds[line.EntryKind]), money, line.Account}
	case histories.AccountCheck:
		return []string{money}
	}
	return []string{line.Account}
}

// projectAreas and loginAreas are the kinds of line the project history and My history narrow to, in the app's order (HistoryArea.inAProject,
// HistoryArea.ofALogin).
var (
	projectAreas = []histories.HistoryArea{histories.AreaEntries, histories.AreaAccounts, histories.AreaSuppliers, histories.AreaStructure, histories.AreaProject,
		histories.AreaPeople}
	loginAreas = []histories.HistoryArea{histories.AreaSignIn, histories.AreaBiometrics, histories.AreaDetails}
)

// projectHistoryOf is the page of «سجل المشروع» query asks, through the rule the app's route answers (histories.ProjectHistoryOf): each line as
// the app's says it, only for whoever may see its record (UC-069). The error is the database's.
func (s site) projectHistoryOf(ctx context.Context, p shell.Page, query url.Values) (history, error) {
	shown, err := s.historyOf(ctx, p, "projectHistory", "/project-history", query)
	if err != nil {
		return history{}, err
	}
	lines, err := histories.ProjectHistoryOf(ctx, s.Database.Queries(), p.Project.ID, p.Caller, query)
	if err != nil {
		return history{}, err
	}
	for _, line := range lines {
		shown.rows = append(shown.rows, historyRow{id: line.ID, kind: line.Action.Name(), what: projectLineText(p, line, shown.location),
			who: shown.when(p, line.By, false, line.At)})
	}
	return shown, nil
}

// projectLineText is what a line of «سجل المشروع» says, as the app's ProjectHistoryLine.textIn: what was done to what, a permission by its own
// word; what it was about, a retrieval's archive time in the project's; the name it had, what it went from and to, and its amount.
func projectLineText(p shell.Page, line histories.ProjectLine, location *time.Location) string {
	name := line.Name
	if line.Thing == histories.ThingPermission {
		name = p.Words.Of(access.Permission(line.Name).Word())
	}
	about, nameWas, fromTo, amount := line.About, "", "", ""
	if at, err := time.Parse(time.RFC3339Nano, about); err == nil && line.Action == histories.ActionRetrieved {
		about = shell.MomentText(moment.Moment{Time: at}, location)
	}
	if line.NameWas != "" {
		nameWas = p.Words.Of(translations.HistoryNameWas, line.NameWas)
	}
	if line.From != "" {
		fromTo = p.Words.Of(translations.HistoryFromTo, line.From, line.To)
	}
	if line.Amount != 0 {
		amount = statement.Money(line.Amount)
	}
	done := strings.Join(slices.DeleteFunc([]string{p.Words.Of("history.action." + line.Action.Name()), p.Words.Of("history.thing." + line.Thing.Name()), name},
		func(part string) bool { return part == "" }), " ")
	return shell.PartsLine(done, about, nameWas, fromTo, amount)
}

// myHistoryOf is the page of «سجلي» query asks, through the rule the app's route answers (histories.MyHistoryOf): every line of the caller's own
// login, whoever wrote it, in the project's time when one is chosen, Riyadh's otherwise. The error is the database's.
func (s site) myHistoryOf(ctx context.Context, p shell.Page, query url.Values) (history, error) {
	read := s.Database.Queries()
	shown := history{name: "myHistory", query: query, next: "/my-history", numberOfRows: p.Caller.Paging.Size, location: p.Location()}
	lines, linesErr := histories.MyHistoryOf(ctx, read, p.Caller, query)
	for _, line := range lines {
		shown.rows = append(shown.rows, historyRow{id: line.ID, kind: line.Kind.Name(), what: shell.PartsLine(p.Words.Of("history.login."+line.Kind.Name()), line.About),
			who: shown.when(p, line.By, false, line.At)})
	}
	return shown, linesErr
}

// projectHistoryTab is «سجل المشروع» in its tab (UC-069, redix-api #172), for whoever may see the project's history.
func (s site) projectHistoryTab(r *http.Request, p shell.Page) (templ.Component, error) {
	shown, err := s.projectHistoryOf(r.Context(), p, r.URL.Query())
	return projectHistoryPage(p, shown), err
}

// myHistoryTab is «سجلي» in its tab (UC-069 R6, redix-api #172), opened from the top bar, for everyone signed in.
func (s site) myHistoryTab(r *http.Request, p shell.Page) (templ.Component, error) {
	shown, err := s.myHistoryOf(r.Context(), p, r.URL.Query())
	return myHistoryPage(p, shown), err
}

// approvalHistoryTab is the approval history in its tab (the owner, 12 Nov 2026; redix-api #167): what was approved and rejected, by whom and
// when, newest first, searched and narrowed by kind and person as the app's.
func (s site) approvalHistoryTab(r *http.Request, p shell.Page) (templ.Component, error) {
	history, err := s.approvalHistoryOf(r.Context(), p, r.URL.Query())
	return approvalHistoryPage(p, history), err
}

// approvalKindFilter is the approval history's kind filter as the approved design draws it (redix-api #183): everything, purchases and
// contractor payments, the one query holds chosen.
func approvalKindFilter(p shell.Page, shown history) shell.Filter {
	kinds := shell.Filter{Id: "approvalHistory.kindChoice", Label: translations.EntriesKind, Choices: []shell.FilterChoice{{Id: "approvalHistory.all", Name: "kind", Word: p.Words.Of(translations.HistoryAll),
		Chosen: shown.query.Get("kind") == ""}}}
	for _, filter := range entries.ApprovalsFilters[1:] {
		kind := filter.Kind().Name()
		kinds.Choices = append(kinds.Choices, shell.FilterChoice{Id: "approvalHistory.kind." + kind, Name: "kind", Value: kind, Word: p.Words.Of(filter.Word()),
			Chosen: shown.query.Get("kind") == kind})
	}
	return kinds
}

// accountFilter is the account history's account filter as the approved design draws it (redix-api #183): every account, then each, the one
// shown's query holds chosen.
func (shown history) accountFilter(p shell.Page, listed []accounts.View) shell.Filter {
	all := shell.Filter{Id: "accountHistory.accountChoice", Label: translations.ExpensesAccount, Choices: []shell.FilterChoice{{Id: "accountHistory.accountChoice.option.none", Name: "account",
		Word: p.Words.Of(translations.HistoryAll), Chosen: shown.query.Get("account") == ""}}}
	for _, account := range listed {
		all.Choices = append(all.Choices, shell.FilterChoice{Id: "accountHistory.account." + account.ID.String(), Name: "account", Value: account.ID.String(), Word: account.Name,
			Chosen: account.ID.String() == shown.query.Get("account")})
	}
	return all
}
