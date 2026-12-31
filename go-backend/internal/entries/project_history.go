// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/spelling"
	"github.com/google/uuid"
)

// «سجل المشروع» and «سجلي» (UC-069, redix-api #86): every action in a project, one line per request, each shown only to whoever may see its
// record; and every line of one's own login.

// requestOf is the request that wrote row: its trace id; for a line written before History kept one (D3), the moment and the person, which one
// request's lines share and the next request's never do, a moment being kept to the ten-millionth of a second.
func requestOf(row store.History) string {
	if row.TraceID == "" {
		return row.At.String() + " " + row.UserID.String()
	}
	return row.TraceID
}

// shown keeps of rows the lines that stand for an action (R2): a line goes when the request that wrote it also wrote a line of one of its
// owners, which stands for it, or added the record of its table it was only moved for, as a set's amount is for a new column (redix-api #193 R54).
// wrote holds what the requests wrote beyond rows.
func shown(rows []store.History, wrote requests) []store.History {
	for _, row := range rows {
		wrote.note(requestOf(row), row.TableName, history.Action(row.Action) == history.Create)
	}
	var kept []store.History
	for _, row := range rows {
		kind, isThing := things[row.TableName]
		madeRoom := wrote[requestOf(row)][row.TableName+added] && isMoved(row)
		if isThing && !madeRoom && !slices.ContainsFunc(kind.owners, func(owner string) bool { return wrote[requestOf(row)][owner] }) {
			kept = append(kept, row)
		}
	}
	return kept
}

// requests is what each request wrote: the tables, and beside each whether it added a record of it (R2).
type requests map[string]map[string]bool

// note records that request wrote a line of table, and added a record of it when isAdded.
func (r requests) note(request, table string, isAdded bool) {
	if r[request] == nil {
		r[request] = map[string]bool{"": true}
	}
	r[request][table] = true
	r[request][table+added] = r[request][table+added] || isAdded
}

// added marks, beside a table's name, that a request added a record of it.
const added = " added"

// isMoved says whether row changed the place of its record and nothing else.
func isMoved(row store.History) bool {
	changed := valuesIn(row.After)
	return history.Action(row.Action) == history.Update && len(changed) == 1 && changed["SortOrder"] != nil
}

// ProjectLine is a line of «سجل المشروع», as the app's and the web's project history say it (UC-069, redix-api #172).
type ProjectLine struct {
	ID      int64         `json:"id"`
	At      moment.Moment `json:"at"`
	By      string        `json:"by"`
	Area    HistoryArea   `json:"area"`
	Action  HistoryAction `json:"action"`
	Thing   HistoryThing  `json:"thing"`
	Name    string        `json:"name"`
	About   string        `json:"about"`
	NameWas string        `json:"nameWas"`
	From    string        `json:"from"`
	To      string        `json:"to"`
	Amount  fixed.Number  `json:"amount"`
}

func (l ProjectLine) holds(text string) bool {
	return spelling.Holds(text, l.Amount, l.By, l.Name, l.About, l.NameWas, l.From, l.To)
}

// ProjectHistoryOf is a page of projectID's «سجل المشروع» as caller may see it, as projectHistory answers it, paged and narrowed by query's area,
// by, before and text, caller's number of rows of lines: the rule both doors call, the app's route and the web's (redix-api #172, #212). The error is the database's.
func ProjectHistoryOf(ctx context.Context, read *store.Queries, projectID uuid.UUID, caller access.Caller, query url.Values) ([]ProjectLine, error) {
	c := changes.Change{Ctx: ctx, Q: read, ProjectID: projectID, Language: caller.Language}
	area, areaErr := areas.Parse(query.Get("area"))
	known, err := namesOf(c)
	if err != nil {
		return nil, err
	}
	return page(caller.Paging.Size, query, projectLines(c), func(batch []store.History) ([]ProjectLine, error) {
		rows, err := shownOf(c, batch)
		if err != nil {
			return nil, err
		}
		records, err := knownAbout(c, rows, known)
		if err != nil {
			return nil, err
		}
		owns := make([]values, len(rows))
		for i, row := range rows {
			owns[i] = records.ownValues(row)
		}
		sees, decisions, err := sightOf(c, caller, known, rows, owns)
		if err != nil {
			return nil, err
		}
		var made []ProjectLine
		for i, row := range rows {
			kind := things[row.TableName]
			if kind.seen(sees, owns[i]) && (areaErr != nil || kind.area == HistoryArea(area)) {
				made = append(made, projectLineOf(row, owns[i], records, decisions))
			}
		}
		return made, nil
	})
}

// projectLineOf is the line of «سجل المشروع» row stands for, described from its own values and what History knows of its records (UC-069 R1-R4):
// a change says the name it had, the items a moved record went from and to, and a project's location is a kind of its own (findings row 523).
func projectLineOf(row store.History, own values, records knowledge, decisions []store.EntryDecision) ProjectLine {
	kind := things[row.TableName]
	action := actionOf[history.Action(row.Action)]
	if said, saidSo := kind.saidAs[history.Action(row.Action)]; saidSo {
		action = said
	}
	var said described
	kind.describe(&said, own, records)
	thing := kind.name
	if history.Action(row.Action) == history.Update {
		before, after := valuesIn(row.Before), valuesIn(row.After)
		if _, located := after["Location"]; located && row.TableName == "Projects" {
			thing = ThingProjectLocation
		}
		said.nameWas = before.text("Name")
		if movedFrom := before.id("ItemId"); movedFrom != uuid.Nil {
			said.from, said.to = records.itemNameOf(movedFrom), records.itemNameOf(after.id("ItemId"))
		}
	}
	if history.Action(row.Action) == history.Reject {
		said.about = reasonOf(decisions, row.RecordID, row.At)
	}
	if history.Action(row.Action) == history.Retrieve {
		said.about = valuesIn(row.After).text("ArchivedAt")
	}
	return ProjectLine{ID: row.ID, At: row.At, By: records.people[row.UserID], Area: kind.area, Action: action,
		Thing: thing, Name: said.name, About: said.about, NameWas: said.nameWas, From: said.from, To: said.to, Amount: said.amount}
}

// shownOf is shown over a batch, with what the requests it begins and ends inside wrote beyond it: a page that begins after a line can begin
// inside a request, and one can hold thousands of lines, as a project file's load writes, so their tables are read rather than their lines (#87,
// redix-api #232 point 7).
func shownOf(c changes.Change, batch []store.History) ([]store.History, error) {
	if len(batch) == 0 {
		return nil, nil
	}
	ends := []store.History{batch[0]}
	if last := batch[len(batch)-1]; requestOf(last) != requestOf(batch[0]) {
		ends = append(ends, last)
	}
	wrote := requests{}
	for _, row := range ends {
		tables, err := c.Q.RequestTables(c.Ctx, store.RequestTablesParams{ProjectID: c.ProjectID, TraceID: row.TraceID, At: row.At, UserID: row.UserID})
		if err != nil {
			return nil, err
		}
		for _, table := range tables {
			wrote.note(requestOf(row), table.TableName, table.Added == 1)
		}
	}
	return shown(batch, wrote), nil
}

// reasonOf is the reason entryID was rejected with at: the decision of that moment.
func reasonOf(decisions []store.EntryDecision, entryID uuid.UUID, at moment.Moment) string {
	for _, decision := range decisions {
		if decision.EntryID == entryID && decision.Action == ledger.RejectedBy && decision.At.Equal(at.Time) {
			return decision.Reason
		}
	}
	return ""
}

// LoginLine is a line of «سجلي», as the app's and the web's My history say it (UC-069 R6, redix-api #172).
type LoginLine struct {
	ID    int64            `json:"id"`
	At    moment.Moment    `json:"at"`
	By    string           `json:"by"`
	Area  HistoryArea      `json:"area"`
	Kind  LoginHistoryKind `json:"kind"`
	About string           `json:"about"`
}

func (l LoginLine) holds(text string) bool { return spelling.Holds(text, 0, l.By, l.About) }

// peopleNames is everyone's name by their id: an entry's author, and who did each line of «سجلي».
func peopleNames(ctx context.Context, q *store.Queries) (map[uuid.UUID]string, error) {
	people, err := q.UserNames(ctx)
	names := make(map[uuid.UUID]string, len(people))
	for _, person := range people {
		names[person.ID] = person.DisplayName
	}
	return names, err
}

// MyHistoryOf is a page of caller's «سجلي», as myHistory answers it, paged and narrowed by query's area, before and text, caller's number of rows of lines: the
// rule both doors call, the app's route and the web's (redix-api #172, #212). The error is the database's.
func MyHistoryOf(ctx context.Context, q *store.Queries, caller access.Caller, query url.Values) ([]LoginLine, error) {
	area, areaErr := areas.Parse(query.Get("area"))
	rows, err := q.HistoryOfLogin(ctx, caller.UserID)
	names, namesErr := peopleNames(ctx, q)
	if err := errors.Join(err, namesErr); err != nil {
		return nil, err
	}
	keep := func(row store.History) bool {
		kind, known := loginKindOf[history.Action(row.Action)]
		return known && (areaErr != nil || kind.area == HistoryArea(area))
	}
	// One login's lines are few, so they are read whole and handed to the pager as one batch.
	mine := func(before, _ int64) ([]store.History, error) {
		return slices.DeleteFunc(slices.Clone(rows), func(row store.History) bool { return row.ID >= before }), nil
	}
	return page(caller.Paging.Size, query, mine, each(keep, func(row store.History) LoginLine {
		kind, gave := loginKindOf[history.Action(row.Action)], valuesIn(row.After)
		var about []string
		for _, field := range []string{"DisplayName", "Mobile", "Email"} {
			if text := gave.text(field); text != "" && history.Action(row.Action) == history.Update {
				about = append(about, text)
			}
		}
		return LoginLine{ID: row.ID, At: row.At, By: names[row.UserID], Area: kind.area, Kind: kind.kind,
			About: strings.Join(about, " · ")}
	}))
}
