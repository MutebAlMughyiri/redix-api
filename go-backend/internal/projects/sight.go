// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package projects

import (
	"context"
	"errors"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/zones"
	"github.com/google/uuid"
)

// Which projects a person sees, and each as the project list shows it (UC-006, redix-api #165, #148).

// Unit is one of a project's units (UnitView).
type Unit struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// View is a project as the person asking sees it (ProjectView), on the phone and on the web: what they hold in it - nothing while inactive there -
// and their role name.
type View struct {
	ID              uuid.UUID           `json:"id"`
	Name            string              `json:"name"`
	StartDate       moment.Date         `json:"startDate"`
	Status          string              `json:"status"`
	RejectionReason string              `json:"rejectionReason"`
	Description     string              `json:"description"`
	Units           []Unit              `json:"units"`
	Permissions     []access.Permission `json:"permissions"`
	RoleName        string              `json:"roleName"`
	IsInactive      bool                `json:"isInactive"`
	HoldsEntries    bool                `json:"holdsEntries"`
	TimeZone        string              `json:"timeZone"`
	UTCOffset       int                 `json:"utcOffsetMinutes"`
	// UnseenTables are the tables unticked for the person, the groups and contracts they do not see (#106 D9).
	UnseenTables []uuid.UUID `json:"unseenTables"`
}

// MayOpen says whether the person this view is for may open the project: the admin let it in (BR-34) and they are not inactive in it (redix-api
// #126 D2), as the app's Project.mayOpen says; the web asks it here rather than deciding it again (findings row 378).
func (v View) MayOpen() bool {
	return (v.Status == "active" || v.Status == "finished") && !v.IsInactive
}

// sight is what the person asking holds and is, which every view of a project reads.
type sight struct {
	access    access.Access
	roleNames map[uuid.UUID]string
	inactive  map[uuid.UUID]bool
	holding   map[uuid.UUID]bool
	zones     map[uuid.UUID]string
	now       time.Time
}

// zoneOf is the zone the project is in: the one its manager chose, Riyadh for one that chose none (redix-app #107).
func (s sight) zoneOf(projectID uuid.UUID) string {
	if zone, chosen := s.zones[projectID]; chosen {
		return zone
	}
	return zones.Riyadh
}

// sightOf is what userID holds and is, read through book at now.
func sightOf(ctx context.Context, read *store.Queries, book *access.Book, now time.Time, userID uuid.UUID) (sight, error) {
	held, err := book.Of(ctx, userID)
	if err != nil {
		return sight{}, err
	}
	named, err := read.RoleNamesOfUser(ctx, userID)
	if err != nil {
		return sight{}, err
	}
	inactive, err := read.InactiveProjectsOf(ctx, userID)
	if err != nil {
		return sight{}, err
	}
	holding, err := read.ProjectsHoldingEntries(ctx)
	if err != nil {
		return sight{}, err
	}
	chosen, err := read.ChosenTimeZones(ctx)
	if err != nil {
		return sight{}, err
	}
	s := sight{access: held, roleNames: map[uuid.UUID]string{}, inactive: map[uuid.UUID]bool{}, holding: map[uuid.UUID]bool{}, zones: map[uuid.UUID]string{},
		now: now}
	for _, row := range chosen {
		s.zones[row.ProjectID] = row.TimeZone
	}
	for _, row := range named {
		s.roleNames[row.ProjectID] = row.RoleName
	}
	for _, id := range inactive {
		s.inactive[id] = true
	}
	for _, id := range holding {
		s.holding[id] = true
	}
	return s, nil
}

func (s sight) view(project store.Project, units []store.Unit) View {
	var views []Unit
	for _, unit := range units {
		views = append(views, Unit{ID: unit.ID, Name: unit.Name})
	}
	permissions := s.access.In(project.ID)
	if s.inactive[project.ID] {
		permissions = nil
	}
	return View{ID: project.ID, Name: project.Name, StartDate: project.StartDate, Status: statusNames[project.Status], RejectionReason: project.RejectionReason,
		Description: project.Description, Units: views, Permissions: permissions, RoleName: s.roleNames[project.ID], IsInactive: s.inactive[project.ID],
		HoldsEntries: s.holding[project.ID], TimeZone: s.zoneOf(project.ID), UTCOffset: zones.OffsetMinutes(s.zoneOf(project.ID), s.now),
		UnseenTables: s.access.UnseenIn(project.ID)}
}

// List is the projects userID may read, and those they started or were made inactive in, the active first, the latest start first: the rule both
// doors call, the app's project list and the web's project switcher (redix-api #165, #80 D7). The error is the database's.
func List(ctx context.Context, read *store.Queries, book *access.Book, now time.Time, userID uuid.UUID) ([]View, error) {
	seen, err := sightOf(ctx, read, book, now, userID)
	projects, projectsErr := read.AllProjects(ctx)
	units, unitsErr := read.AllUnits(ctx)
	theirs, theirsErr := read.ProjectsOfUserWithRows(ctx, userID)
	if err := errors.Join(err, projectsErr, unitsErr, theirsErr); err != nil {
		return nil, err
	}
	unitsOf := map[uuid.UUID][]store.Unit{}
	for _, unit := range units {
		unitsOf[unit.ProjectID] = append(unitsOf[unit.ProjectID], unit)
	}
	isTheirs := map[uuid.UUID]bool{}
	for _, id := range theirs {
		isTheirs[id] = true
	}
	var views []View
	for _, project := range projects {
		if project.IsTemplate {
			continue
		}
		approved := project.Status == active || project.Status == finished
		if seen.access.Holds(project.ID, access.ReadProject) || (isTheirs[project.ID] && (!approved || seen.inactive[project.ID])) {
			views = append(views, seen.view(project, unitsOf[project.ID]))
		}
	}
	return views, nil
}
