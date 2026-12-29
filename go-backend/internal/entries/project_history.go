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
func shown(rows []store.History) []store.History {
	wrote := map[string]map[string]bool{}
	for _, row := range rows {
		request := requestOf(row)
		if wrote[request] == nil {
			wrote[request] = map[string]bool{"": true}
		}
		wrote[request][row.TableName] = true
		wrote[request][row.TableName+added] = wrote[request][row.TableName+added] || row.Action == "Create"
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

// added marks, beside a table's name, that a request added a record of it.
const added = " added"

// isMoved says whether row changed the place of its record and nothing else.
func isMoved(row store.History) bool {
	changed := valuesIn(row.After)
	return row.Action == "Update" && len(changed) == 1 && changed["SortOrder"] != nil
}

// ProjectLine is a line of «سجل المشروع», as the app's and the web's project history say it (UC-069, redix-api #172).
type ProjectLine struct {
	ID      int64         `json:"id"`
	At      moment.Moment `json:"at"`
	By      string        `json:"by"`
	Area    named         `json:"area"`
	Action  named         `json:"action"`
	Thing   named         `json:"thing"`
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
// by, before and text, pageSize lines: the rule both doors call, the app's route and the web's (redix-api #172, #212). The error is the database's.
func ProjectHistoryOf(ctx context.Context, read *store.Queries, projectID uuid.UUID, caller access.Caller, query url.Values, pageSize int) ([]ProjectLine, error) {
	c := changes.Change{Ctx: ctx, Q: read, ProjectID: projectID, Language: caller.Language}
	area, areaErr := areas.Parse(query.Get("area"))
	known, err := namesOf(c)
	if err != nil {
		return nil, err
	}
	return page(pageSize, query, wholeRequests(c, projectLines(c)), func(batch []store.History) ([]ProjectLine, error) {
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
			if kind.seen(sees, owns[i]) && (areaErr != nil || kind.area == areas[area]) {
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
	action := actionOf[row.Action]
	if said, saidSo := kind.saidAs[row.Action]; saidSo {
		action = said
	}
	var said described
	kind.describe(&said, own, records)
	thing := kind.name
	if row.Action == "Update" {
		before, after := valuesIn(row.Before), valuesIn(row.After)
		if _, located := after["Location"]; located && row.TableName == "Projects" {
			thing = "projectLocation"
		}
		said.nameWas = before.text("Name")
		if movedFrom := before.id("ItemId"); movedFrom != uuid.Nil {
			said.from, said.to = records.itemNameOf(movedFrom), records.itemNameOf(after.id("ItemId"))
		}
	}
	if row.Action == "Reject" {
		said.about = reasonOf(decisions, row.RecordID, row.At)
	}
	if row.Action == "Retrieve" {
		said.about = valuesIn(row.After).text("ArchivedAt")
	}
	return ProjectLine{ID: row.ID, At: row.At, By: records.people[row.UserID], Area: one(areas, kind.area), Action: one(actions, action),
		Thing: one(thingNames, thing), Name: said.name, About: said.about, NameWas: said.nameWas, From: said.from, To: said.to, Amount: said.amount}
}

// wholeRequests reads as read does, each full batch read on to the end of its last request: a request's lines sit together, and one can hold
// thousands, as a project file's load writes, so no request is split between two batches (#87).
func wholeRequests(c changes.Change, read historyLines) historyLines {
	return func(before, take int64) ([]store.History, error) {
		batch, err := read(before, take)
		if err != nil || int64(len(batch)) < take {
			return batch, err
		}
		rest, err := restOfRequest(c, batch[len(batch)-1], false)
		return append(batch, rest...), err
	}
}

// shownOf is shown over a batch, the newer lines of its first request read first: a page that begins after a line can begin inside a request
// (#87). Only the batch's own rows come back.
func shownOf(c changes.Change, batch []store.History) ([]store.History, error) {
	if len(batch) == 0 {
		return nil, nil
	}
	newer, err := restOfRequest(c, batch[0], true)
	if err != nil {
		return nil, err
	}
	inBatch := map[int64]bool{}
	for _, row := range batch {
		inBatch[row.ID] = true
	}
	return slices.DeleteFunc(shown(append(newer, batch...)), func(row store.History) bool { return !inBatch[row.ID] }), nil
}

// requestBatch is how many lines restOfRequest reads first: most requests write a few.
const requestBatch = 50

// restOfRequest is the lines of row's request beyond it, the newer ones when newer and the older ones otherwise, read until the request ends:
// requestBatch first, then twice as many each time, as a page reads its batches (#87).
func restOfRequest(c changes.Change, row store.History, newer bool) ([]store.History, error) {
	request := requestOf(row)
	var rest []store.History
	for from, take := row.ID, int64(requestBatch); ; take = min(2*take, historyBatch) {
		var lines []store.History
		var err error
		if newer {
			lines, err = c.Q.HistoryAfter(c.Ctx, store.HistoryAfterParams{ProjectID: c.ProjectID, After: from, Take: take})
		} else {
			lines, err = c.Q.HistoryBefore(c.Ctx, store.HistoryBeforeParams{ProjectID: c.ProjectID, Before: from, Take: take})
		}
		if err != nil {
			return nil, err
		}
		for _, line := range lines {
			if requestOf(line) != request {
				return rest, nil
			}
			rest = append(rest, line)
		}
		if int64(len(lines)) < take {
			return rest, nil
		}
		from = lines[len(lines)-1].ID
	}
}

// reasonOf is the reason entryID was rejected with at: the decision of that moment.
func reasonOf(decisions []store.EntryDecision, entryID uuid.UUID, at moment.Moment) string {
	for _, decision := range decisions {
		if decision.EntryID == entryID && decision.Action == rejectedBy && decision.At.Equal(at.Time) {
			return decision.Reason
		}
	}
	return ""
}

// LoginLine is a line of «سجلي», as the app's and the web's My history say it (UC-069 R6, redix-api #172).
type LoginLine struct {
	ID    int64         `json:"id"`
	At    moment.Moment `json:"at"`
	By    string        `json:"by"`
	Area  named         `json:"area"`
	Kind  named         `json:"kind"`
	About string        `json:"about"`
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

// MyHistoryOf is a page of caller's «سجلي», as myHistory answers it, paged and narrowed by query's area, before and text, pageSize lines: the
// rule both doors call, the app's route and the web's (redix-api #172, #212). The error is the database's.
func MyHistoryOf(ctx context.Context, q *store.Queries, caller access.Caller, query url.Values, pageSize int) ([]LoginLine, error) {
	area, areaErr := areas.Parse(query.Get("area"))
	rows, err := q.HistoryOfLogin(ctx, caller.UserID)
	names, namesErr := peopleNames(ctx, q)
	if err := errors.Join(err, namesErr); err != nil {
		return nil, err
	}
	keep := func(row store.History) bool {
		kind, known := loginKindOf[row.Action]
		return known && (areaErr != nil || kind.area == areas[area])
	}
	// One login's lines are few, so they are read whole and handed to the pager as one batch.
	mine := func(before, _ int64) ([]store.History, error) {
		return slices.DeleteFunc(slices.Clone(rows), func(row store.History) bool { return row.ID >= before }), nil
	}
	return page(pageSize, query, mine, each(keep, func(row store.History) LoginLine {
		kind, gave := loginKindOf[row.Action], valuesIn(row.After)
		var about []string
		for _, field := range []string{"DisplayName", "Mobile", "Email"} {
			if text := gave.text(field); text != "" && row.Action == "Update" {
				about = append(about, text)
			}
		}
		return LoginLine{ID: row.ID, At: row.At, By: names[row.UserID], Area: one(areas, kind.area), Kind: one(loginKinds, kind.kind),
			About: strings.Join(about, " · ")}
	}))
}
