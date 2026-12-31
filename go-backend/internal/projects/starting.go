// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package projects

import (
	"context"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history/historyaction"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/notifications"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/users"
	"github.com/google/uuid"
)

// Starting a project: anyone signed in starts one, as its manager, and it waits for the admin (UC-004, redix-api #148, #190 R15).

// Start is a project as the one starting it types it, on the phone or on the web.
type Start struct {
	Name        string      `json:"name"`
	StartDate   moment.Date `json:"startDate"`
	Units       []string    `json:"units"`
	Description string      `json:"description,omitzero"`
}

// Create starts the project request describes at now, waiting for the admin, with caller as its manager, as create answers it (UC-004): the
// rule both doors call, the app's route and the web's signed-in Register new project (redix-api #164). It is the project's id, or the refusal
// of what was typed - invalidName, invalidDescription, unitNameTaken; the error is the database's.
func Create(ctx context.Context, database db.DB, now time.Time, caller access.Caller, request Start) (uuid.UUID, string, error) {
	project, units, refusal := started(request)
	if refusal != "" {
		return uuid.Nil, refusal, nil
	}
	return project.ID, "", database.InTx(ctx, func(q *store.Queries) error {
		return addWithManager(changes.Change{Ctx: ctx, Q: q, ProjectID: project.ID, Actor: caller.UserID, Now: moment.Of(now)}, project, units)
	})
}

// started is the project request describes, with its units, or the refusal of what was typed.
func started(request Start) (store.Project, []string, string) {
	name, description, units, refusal := newProject(request.Name, request.Description, request.Units)
	if refusal != "" {
		return store.Project{}, nil, refusal
	}
	return store.Project{ID: uuid.Must(uuid.NewV7()), Name: name, StartDate: request.StartDate, Status: int64(PendingApproval), Description: description}, units, ""
}

// addWithManager keeps the change's project, new, waiting for the admin, its units and its manager's permissions, the change's actor, recording
// it as registered by them, and tells the admins it waits (UC-066, the owner, 28 Dec 2026). It holds no item (redix-api #193 R34); its approval
// gives it the fixed columns (#196 R7).
func addWithManager(c changes.Change, project store.Project, units []string) error {
	err := c.Q.AddProject(c.Ctx, store.AddProjectParams{ID: project.ID, Name: project.Name, StartDate: project.StartDate, Status: project.Status, Description: project.Description})
	if err != nil {
		return err
	}
	if err := history.Write(c.Ctx, c.Q, c.Now, c.Actor, historyaction.RegisterProject, history.Change{Table: "Projects", RecordID: project.ID, ProjectID: project.ID,
		After: projectFields(project)}); err != nil {
		return err
	}
	for place, name := range units {
		if err := c.Q.AddUnit(c.Ctx, store.AddUnitParams{ID: uuid.Must(uuid.NewV7()), ProjectID: project.ID, Name: name, SortOrder: int64(place)}); err != nil {
			return err
		}
	}
	if err := users.TickStarter(c.Ctx, c.Q, project.ID, c.Actor, c.Now); err != nil {
		return err
	}
	return notifications.TellServerHolders(c, access.ApproveProjects, notifications.ProjectRegistered)
}

// RegisteredView is a project waiting for the admin, with who registered it.
type RegisteredView struct {
	ID            uuid.UUID   `json:"id"`
	Name          string      `json:"name"`
	StartDate     moment.Date `json:"startDate"`
	Units         []string    `json:"units"`
	ManagerName   string      `json:"managerName"`
	ManagerEmail  string      `json:"managerEmail"`
	ManagerMobile string      `json:"managerMobile"`
	Description   string      `json:"description"`
}

// Key names a registered project on a page, as the next page's before names it (redix-api #235 R2).
func (v RegisteredView) Key() string { return v.ID.String() }
