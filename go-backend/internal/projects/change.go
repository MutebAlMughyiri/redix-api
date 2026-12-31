// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package projects

import (
	"context"
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history/historyaction"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/google/uuid"
)

// Changing a project: the one path every change to its details and its units goes through, with its History lines (redix-api #148).

// projectChangeContext is the project a change works on, and its units, which the change edits in place.
type projectChangeContext struct {
	project *store.Project
	units   *[]store.Unit
}

// changeProject runs decide on the change's project and its units, keeps what it changed and records each change under action, as
// ChangeAsync and AddHistoryOfChanges did: NotFound for no such project; projectFinished (409) in a finished project; then the refusal decide
// gives, each with its own status.
func changeProject(c changes.Change, action historyaction.Action, decide func(projectChangeContext) error) error {
	before, err := changes.Found(c.Q.ProjectWithID(c.Ctx, c.ProjectID))
	if err != nil {
		return err
	}
	if Status(before.Status) == Finished {
		return changes.Refuse(http.StatusConflict, projectFinished)
	}
	unitsBefore, err := c.Q.UnitsOf(c.Ctx, c.ProjectID)
	if err != nil {
		return err
	}
	project, units := before, append([]store.Unit{}, unitsBefore...)
	if err := decide(projectChangeContext{project: &project, units: &units}); err != nil {
		return err
	}
	return keepChanges(c.Ctx, c.Q, c.Actor, action, c.Now, before, project, unitsBefore, units)
}

// keepChanges writes what changed between before and after - the project and each unit added, renamed or removed - each with its History line.
func keepChanges(ctx context.Context, q *store.Queries, actor uuid.UUID, action historyaction.Action, now moment.Moment,
	before, after store.Project, unitsBefore, unitsAfter []store.Unit) error {
	if err := keepProject(ctx, q, actor, action, now, before, after); err != nil {
		return err
	}
	return keepUnits(ctx, q, actor, action, now, unitsBefore, unitsAfter)
}

// keepProject writes the project's details when they changed between before and after, with their History line.
func keepProject(ctx context.Context, q *store.Queries, actor uuid.UUID, action historyaction.Action, now moment.Moment, before, after store.Project) error {
	if line := projectChange(before, after); len(line.After) > 0 {
		if err := q.SetProjectName(ctx, store.SetProjectNameParams{ID: after.ID, Name: after.Name}); err != nil {
			return err
		}
		if err := q.SetProjectDescription(ctx, store.SetProjectDescriptionParams{ID: after.ID, Description: after.Description}); err != nil {
			return err
		}
		if err := q.SetProjectLocation(ctx, store.SetProjectLocationParams{ID: after.ID, Location: after.Location}); err != nil {
			return err
		}
		if err := q.SetProjectSells(ctx, store.SetProjectSellsParams{ID: after.ID, Sells: after.Sells}); err != nil {
			return err
		}
		if err := q.SetProjectStatus(ctx, store.SetProjectStatusParams{ID: after.ID, Status: after.Status, RejectionReason: after.RejectionReason}); err != nil {
			return err
		}
		if err := history.Write(ctx, q, now, actor, action, line); err != nil {
			return err
		}
	}
	return nil
}

// keepUnits writes each unit added, renamed or removed between unitsBefore and unitsAfter, each with its History line.
func keepUnits(ctx context.Context, q *store.Queries, actor uuid.UUID, action historyaction.Action, now moment.Moment, unitsBefore, unitsAfter []store.Unit) error {
	was := map[uuid.UUID]store.Unit{}
	for _, unit := range unitsBefore {
		was[unit.ID] = unit
	}
	for _, unit := range unitsAfter {
		old, existed := was[unit.ID]
		delete(was, unit.ID)
		switch {
		case !existed:
			if err := q.AddUnit(ctx, store.AddUnitParams(unit)); err != nil {
				return err
			}
			if err := history.Write(ctx, q, now, actor, action, history.Change{Table: "Units", RecordID: unit.ID, ProjectID: unit.ProjectID, After: unitFields(unit)}); err != nil {
				return err
			}
		case old.Name != unit.Name:
			if err := q.SetUnitName(ctx, store.SetUnitNameParams{ID: unit.ID, Name: unit.Name}); err != nil {
				return err
			}
			if err := history.Write(ctx, q, now, actor, action, history.Change{Table: "Units", RecordID: unit.ID, ProjectID: unit.ProjectID,
				Before: map[string]any{"Name": old.Name}, After: map[string]any{"Name": unit.Name}}); err != nil {
				return err
			}
		}
	}
	for _, unit := range was {
		if err := q.RemoveUnit(ctx, unit.ID); err != nil {
			return err
		}
		if err := history.Write(ctx, q, now, actor, action, history.Change{Table: "Units", RecordID: unit.ID, ProjectID: unit.ProjectID, Before: unitFields(unit)}); err != nil {
			return err
		}
	}
	return nil
}
