// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package projects

import (
	"context"
	"net/http"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/partners"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/templates"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/users"
	"github.com/google/uuid"
)

// Starting a project: a manager's new one, and a registration by someone with no account (UC-066, redix-api #148).

// Start is a project as the one starting it types it (CreateProjectRequest), on the phone or on the web.
type Start struct {
	Name              string      `json:"name"`
	StartDate         moment.Date `json:"startDate"`
	Units             []string    `json:"units"`
	StructureSourceID uuid.UUID   `json:"structureSourceId,omitzero"`
	Description       string      `json:"description,omitzero"`
	Partners          []string    `json:"partners,omitzero"`
}

// Create starts the project request describes at now, waiting for the admin, with caller as its manager, as create answers it (UC-004): the
// rule both doors call, the app's route and the web's signed-in Register new project (redix-api #164). It is the project's id, or the refusal
// of what was typed - invalidName, invalidDescription, unitNameTaken, unknownSource for a structure source that is neither the default template nor one of caller's (redix-api #111 D1); the error is
// the database's.
func Create(ctx context.Context, database db.DB, now time.Time, caller access.Caller, request Start) (uuid.UUID, string, error) {
	project, units, partnerNames, refusal := started(request)
	if refusal != "" {
		return uuid.Nil, refusal, nil
	}
	if request.StructureSourceID != uuid.Nil {
		ofTheirs, err := templates.IsTemplateOf(ctx, database.Queries(), request.StructureSourceID, caller.UserID)
		if err != nil {
			return uuid.Nil, "", err
		}
		if !ofTheirs {
			return uuid.Nil, "unknownSource", nil
		}
	}
	at := moment.Of(now)
	return project.ID, "", database.InTx(ctx, func(q *store.Queries) error {
		if err := addWithManager(ctx, q, project, units, partnerNames, caller.UserID, at); err != nil {
			return err
		}
		if request.StructureSourceID == uuid.Nil {
			return nil
		}
		if err := q.AddStructureSource(ctx, store.AddStructureSourceParams{ProjectID: project.ID, StructureSourceID: request.StructureSourceID}); err != nil {
			return err
		}
		return history.Write(ctx, q, at, caller.UserID, history.RegisterProject, history.Change{Table: "ProjectStructureSources", RecordID: project.ID,
			ProjectID: project.ID, After: map[string]any{"StructureSourceId": request.StructureSourceID}})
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

// addWithManager keeps a new project waiting for the admin, its units and partners, and its manager's permissions, recording the project as
// registered by its manager (ProjectsEndpoints.AddWithManager).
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
	for place, name := range partnerNames {
		if _, err := partners.Declare(declaring, name, int64(place+1)); err != nil {
			return err
		}
	}
	return users.TickStarter(ctx, q, project.ID, managerID, now)
}

// Registration is a project registered with its manager's own new login (RegisterProjectRequest): the body POST /projects/register reads
// (UC-066), and what the web's form sends.
type Registration struct {
	Start
	DisplayName string `json:"displayName"`
	Username    string `json:"username"`
	Mobile      string `json:"mobile"`
	Password    string `json:"password"`
}

// Registered is a registration kept: the project waiting for the admin, and its manager.
type Registered struct{ ProjectID, ManagerID uuid.UUID }

// Register keeps registration at now: the project waiting for the admin, with the one registering it as its manager on a login of their own
// (UC-066): the rule both doors call, the app's registration and the web's (redix-api #164, #80 D7). It refuses as register describes, with the
// status the refusal answers; the error is the database's.
func Register(ctx context.Context, database db.DB, now time.Time, registration Registration, shortest int) (Registered, int, string, error) {
	project, units, partnerNames, refused := started(registration.Start)
	if refused != "" {
		return Registered{}, http.StatusBadRequest, refused, nil
	}
	at := moment.Of(now)
	manager, status, refusal, err := users.New(ctx, database.Queries(), registration.DisplayName, registration.Username, registration.Mobile, registration.Password, false, at, shortest)
	if err != nil || refusal != "" {
		return Registered{}, status, refusal, err
	}
	return Registered{ProjectID: project.ID, ManagerID: manager.ID}, http.StatusCreated, "", database.InTx(ctx, func(q *store.Queries) error {
		if err := users.Add(ctx, q, manager, manager.ID, at); err != nil {
			return err
		}
		return addWithManager(ctx, q, project, units, partnerNames, manager.ID, at)
	})
}

// RegisteredView is a project waiting for the admin, with who registered it (RegisteredProjectView).
type RegisteredView struct {
	ID              uuid.UUID   `json:"id"`
	Name            string      `json:"name"`
	StartDate       moment.Date `json:"startDate"`
	Units           []string    `json:"units"`
	ManagerName     string      `json:"managerName"`
	ManagerUsername string      `json:"managerUsername"`
	ManagerMobile   string      `json:"managerMobile"`
	Description     string      `json:"description"`
}
