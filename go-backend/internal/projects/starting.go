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
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/partners"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/users"
	"github.com/google/uuid"
)

// Starting a project: anyone signed in starts one, as its manager, and it waits for the admin (UC-004, redix-api #148, #190 R15).

// Start is a project as the one starting it types it (CreateProjectRequest), on the phone or on the web.
type Start struct {
	Name        string      `json:"name"`
	StartDate   moment.Date `json:"startDate"`
	Units       []string    `json:"units"`
	Description string      `json:"description,omitzero"`
	Partners    []string    `json:"partners,omitzero"`
}

// Create starts the project request describes at now, waiting for the admin, with caller as its manager, as create answers it (UC-004): the
// rule both doors call, the app's route and the web's signed-in Register new project (redix-api #164). It is the project's id, or the refusal
// of what was typed - invalidName, invalidDescription, unitNameTaken; the error is the database's.
func Create(ctx context.Context, database db.DB, now time.Time, caller access.Caller, request Start) (uuid.UUID, string, error) {
	project, units, partnerNames, refusal := started(request)
	if refusal != "" {
		return uuid.Nil, refusal, nil
	}
	return project.ID, "", database.InTx(ctx, func(q *store.Queries) error {
		return addWithManager(ctx, q, project, units, partnerNames, caller.UserID, moment.Of(now))
	})
}

// started is the project request describes, with its units and partners, or the refusal of what was typed (Project.New, DeclaredWith).
func started(request Start) (store.Project, []string, []string, string) {
	name, description, units, refusal := newProject(request.Name, request.Description, request.Units)
	if refusal != "" {
		return store.Project{}, nil, nil, refusal
	}
	partnerNames, ok := declaredPartners(request.Partners)
	if !ok {
		return store.Project{}, nil, nil, invalidName
	}
	return store.Project{ID: uuid.Must(uuid.NewV7()), Name: name, StartDate: request.StartDate, Status: pendingApproval, Description: description}, units, partnerNames, ""
}

// addWithManager keeps a new project waiting for the admin, its capital item, its units and partners, and its manager's permissions, recording the
// project as registered by its manager (ProjectsEndpoints.AddWithManager, redix-api #193 R12).
func addWithManager(ctx context.Context, q *store.Queries, project store.Project, units, partnerNames []string, managerID uuid.UUID, now moment.Moment) error {
	err := q.AddProject(ctx, store.AddProjectParams{ID: project.ID, Name: project.Name, StartDate: project.StartDate, Status: project.Status, Description: project.Description})
	if err != nil {
		return err
	}
	if err := history.Write(ctx, q, now, managerID, history.RegisterProject, history.Change{Table: "Projects", RecordID: project.ID, ProjectID: project.ID,
		After: projectFields(project)}); err != nil {
		return err
	}
	for place, name := range units {
		if err := q.AddUnit(ctx, store.AddUnitParams{ID: uuid.Must(uuid.NewV7()), ProjectID: project.ID, Name: name, SortOrder: int64(place)}); err != nil {
			return err
		}
	}
	declaring := changes.Change{Ctx: ctx, Q: q, ProjectID: project.ID, Actor: managerID, Now: now}
	if err := structure.Start(declaring); err != nil {
		return err
	}
	for place, name := range partnerNames {
		if _, err := partners.Declare(declaring, name, int64(place+1)); err != nil {
			return err
		}
	}
	return users.TickStarter(ctx, q, project.ID, managerID, now)
}

// RegisteredView is a project waiting for the admin, with who registered it (RegisteredProjectView).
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
