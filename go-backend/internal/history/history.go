// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package history writes the History table: who did what to which record, when, and the values it changed (UC-069). It is append-only: the
// database refuses any change to a line once written (AC-21.1).
package history

import (
	"bytes"
	"context"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history/historyaction"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/encode"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/google/uuid"
)

// Change is what one action did to one record: its table and id ("Users"), its project (uuid.Nil for none), and the values it changed under the
// names every history screen reads ("Name", "UserId"). Before is empty for a new record, After for a removed one.
type Change struct {
	Table     string
	RecordID  uuid.UUID
	ProjectID uuid.UUID
	Before    map[string]any
	After     map[string]any
}

// Write adds one History line with q, inside the change it records, under the trace id of the request that made it (UC-069 R7), so the lines one
// request wrote are read back as one action.
func Write(ctx context.Context, q *store.Queries, at moment.Moment, userID uuid.UUID, action historyaction.Action, change Change) error {
	before, err := encode.JSON(orEmpty(change.Before))
	if err != nil {
		return err
	}
	after, err := encode.JSON(orEmpty(change.After))
	if err != nil {
		return err
	}
	return q.AddHistory(ctx, store.AddHistoryParams{
		At: at, ProjectID: change.ProjectID, UserID: userID, Action: action,
		TableName: change.Table, RecordID: change.RecordID, Before: string(before), After: string(after), TraceID: problem.TraceOf(ctx),
	})
}

// Changed keeps of before and after only the values that differ, the properties a save modified. A new record passes its values as After
// alone, and a removed one as Before alone.
func Changed(before, after map[string]any) (map[string]any, map[string]any) {
	was, is := map[string]any{}, map[string]any{}
	for name, value := range after {
		old, _ := encode.JSON(before[name])
		now, _ := encode.JSON(value)
		if !bytes.Equal(old, now) {
			was[name], is[name] = before[name], value
		}
	}
	return was, is
}

func orEmpty(values map[string]any) map[string]any {
	if values == nil {
		return map[string]any{}
	}
	return values
}

// RecordList is records, [table, id] pairs, as the JSON list a query reads row by row. A list of strings always encodes.
func RecordList(records [][2]string) string {
	named, _ := encode.JSON(records)
	return string(named)
}
