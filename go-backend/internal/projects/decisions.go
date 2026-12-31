// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package projects

import (
	"context"
	"errors"
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history/historyaction"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/naming"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/notifications"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/suppliers"
)

// The admin's decision on a project waiting for approval: approving it, with its structure, or rejecting it (FR-05, redix-api #148).

// WaitingOf is the projects waiting for the admin, the earliest start first, each with its manager, as waiting answers them: the rule both doors
// call, the app's route and the web's Registered projects (redix-api #175). The error is the database's.
func WaitingOf(ctx context.Context, read *store.Queries) ([]RegisteredView, error) {
	projects, err := read.PendingProjects(ctx)
	managers, managersErr := read.ManagersOfPending(ctx)
	units, unitsErr := read.AllUnits(ctx)
	if err := errors.Join(err, managersErr, unitsErr); err != nil {
		return nil, err
	}
	var views []RegisteredView
	for _, project := range projects {
		view := RegisteredView{ID: project.ID, Name: project.Name, StartDate: project.StartDate, Description: project.Description}
		for _, unit := range units {
			if unit.ProjectID == project.ID {
				view.Units = append(view.Units, unit.Name)
			}
		}
		for _, manager := range managers {
			if manager.ProjectID == project.ID {
				view.ManagerName, view.ManagerEmail, view.ManagerMobile = manager.DisplayName, manager.Email, manager.Mobile
				break
			}
		}
		views = append(views, view)
	}
	return views, nil
}

// ApproveProject approves the change's project while it waits for the admin, as approve does: the rule both doors call, the app's route and the
// web's Registered projects (redix-api #175). It starts with the general cash supplier, the four fixed columns and the movement type (redix-api #196 D7, #211 D7), the
// built-in «رأس المال» and «توزيعات الأرباح» (redix-api #226 D11), and its manager is told.
// NotFound for no such project; notPending (409) for one decided already.
func ApproveProject(c changes.Change) error {
	before, err := waitingIn(c)
	if err != nil {
		return err
	}
	after := before
	after.Status = int64(Active)
	return decideProject(c, historyaction.ApproveProject, notifications.ProjectApproved, before, after, func(ctx context.Context, q *store.Queries) error {
		return errors.Join(suppliers.AddGeneralCash(ctx, q, after.ID, c.Actor), structure.AddStartingColumns(c), structure.AddBuiltIns(c))
	})
}

// RejectProject rejects the change's project while it waits for the admin, with reason, as reject does: the rule both doors call, the app's
// route and the web's Registered projects (redix-api #175). Its manager is told. NotFound for no such project; notPending (409) for one decided
// already; reasonRequired (400) for none, invalidReason (400) for one past 500 letters (redix-api #107 R4).
func RejectProject(c changes.Change, reason string) error {
	before, err := waitingIn(c)
	if err != nil {
		return err
	}
	kept, refusal := naming.Reason(reason)
	if refusal != "" {
		return changes.Refuse(http.StatusBadRequest, refusal)
	}
	after := before
	after.Status, after.RejectionReason = int64(Rejected), kept
	return decideProject(c, historyaction.RejectProject, notifications.ProjectRejected, before, after, nothingMore)
}

// waitingIn is the change's project while it waits for the admin: changes.NotFound for no such project, notPending (409) for one decided
// already.
func waitingIn(c changes.Change) (store.Project, error) {
	project, err := changes.Found(c.Q.ProjectWithID(c.Ctx, c.ProjectID))
	if err == nil && Status(project.Status) != PendingApproval {
		err = changes.Refuse(http.StatusConflict, notPending)
	}
	return project, err
}

// decideProject keeps the admin's decision on a waiting project, before to after, with its History line under action, then also, reads its
// notice for the admins it waited for (UC-036), and tells its managers told.
func decideProject(c changes.Change, action historyaction.Action, told notifications.Kind, before, after store.Project, also func(context.Context, *store.Queries) error) error {
	if err := keepChanges(c.Ctx, c.Q, c.Actor, action, c.Now, before, after, nil, nil); err != nil {
		return err
	}
	if err := also(c.Ctx, c.Q); err != nil {
		return err
	}
	if err := notifications.Settle(c, notifications.ProjectRegistered, c.ProjectID); err != nil {
		return err
	}
	return notifications.TellHolders(c, access.GrantPermissions, told)
}

// nothingMore is a decision that keeps no rows beside the project's own.
func nothingMore(context.Context, *store.Queries) error { return nil }
