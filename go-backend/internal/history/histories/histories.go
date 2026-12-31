// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package histories reads the History table back as the screens show it (UC-069): the project's history, the caller's own («سجلي»), the
// accounts' and the approvals', each line only for someone who may see its record.
package histories

import (
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries/ledger"
)

// The history screens beside one another (redix-app #101): the accounts' and the approvals', each read from the History table by
// its project alone (D11), newest first and a page at a time.

// historyLine is a line of a history, which knows what a search finds it by.
type historyLine interface {
	holds(text string) bool
}

// historyBatch is the most History lines a screen reads at a time, newest first, until its page is full (#87): a page reads the batches it needs
// where it read every line of the project (the project history on a project ten times qa's size: 1.6 s to 0.5 s), its first batch as many lines
// as the page holds and each after it twice the one before, so a page reads about what it shows, and one whose lines are rare
// reads the project's History in few batches.
const historyBatch = 4000

// historyLines reads a batch of a history screen's lines, up to take older than before, newest first; none once they have run out.
type historyLines func(before, take int64) ([]store.History, error)

// projectLines are the project's History lines, a batch at a time, only the project's (D11).
func projectLines(c changes.Change) historyLines {
	return func(before, take int64) ([]store.History, error) {
		return c.Q.HistoryBefore(c.Ctx, store.HistoryBeforeParams{ProjectID: c.ProjectID, Before: before, Take: take})
	}
}

// page is a page of a history screen, size lines, the caller's number of rows (redix-api #212 R1, R7, #235 R9): its lines read newest first a batch at a
// time, after the line before (0 for the newest), linesOf keeping the ones the screen shows and making them; only those the person by wrote when
// one is named (UC-069 R5) and, once something was typed, only those that hold it, until the page is full or the lines run out (#87).
func page[T historyLine](size int, query url.Values, read historyLines, linesOf func(batch []store.History) ([]T, error)) ([]T, error) {
	by, _ := uuid.Parse(query.Get("by"))
	before, _ := strconv.ParseInt(query.Get("before"), 10, 64)
	if before <= 0 {
		before = math.MaxInt64
	}
	text := query.Get("text")
	var lines []T
	for take := int64(size); ; take = min(2*take, historyBatch) {
		batch, err := read(before, take)
		if err != nil || len(batch) == 0 {
			return lines, err
		}
		before = batch[len(batch)-1].ID
		if by != uuid.Nil {
			batch = slices.DeleteFunc(batch, func(row store.History) bool { return row.UserID != by })
		}
		made, err := linesOf(batch)
		if err != nil {
			return nil, err
		}
		for _, line := range made {
			if strings.TrimSpace(text) != "" && !line.holds(text) {
				continue
			}
			lines = append(lines, line)
			if len(lines) == size {
				return lines, nil
			}
		}
	}
}

// entriesIn is the project's entries ids name, but those removed, their own facts read into known: what a history screen reads for the entries
// a batch of its lines is about, rather than every entry of the project (#87).
func entriesIn(c changes.Change, known entries.Facts, ids []uuid.UUID) ([]store.Entry, error) {
	about, err := c.Q.EntriesNamed(c.Ctx, store.EntriesNamedParams{Entries: db.IDList(ids), ProjectID: c.ProjectID, Removed: ledger.Removed})
	if err != nil {
		return nil, err
	}
	return about, known.ReadEntries(c, about)
}

// eachAbout is each for a screen whose lines are about entries: before keep sees a batch, the entries its Entries lines are about, with their
// own facts, are read into known and given to add (#87).
func eachAbout[T historyLine](c changes.Change, known entries.Facts, add func([]store.Entry) error, keep func(store.History) bool, lineOf func(store.History) T) func([]store.History) ([]T, error) {
	lines := each(keep, lineOf)
	return func(batch []store.History) ([]T, error) {
		var ids []uuid.UUID
		for _, row := range batch {
			if row.TableName == "Entries" {
				ids = append(ids, row.RecordID)
			}
		}
		about, err := entriesIn(c, known, ids)
		if err != nil {
			return nil, err
		}
		if err := add(about); err != nil {
			return nil, err
		}
		return lines(batch)
	}
}

// each makes a line of every row of a batch keep keeps: a screen whose lines need nothing beyond their own row and what it read before.
func each[T historyLine](keep func(store.History) bool, lineOf func(store.History) T) func([]store.History) ([]T, error) {
	return func(batch []store.History) ([]T, error) {
		var lines []T
		for _, row := range batch {
			if keep(row) {
				lines = append(lines, lineOf(row))
			}
		}
		return lines, nil
	}
}
