// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package registration

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/projects"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// registeredLine is what a registered project's card says under its name, as the app's: its start date and its units.
func registeredLine(project projects.RegisteredView) string {
	return shell.PartsLine(append([]string{shell.DateText(project.StartDate.Time)}, project.Units...)...)
}

// managerLine is who registered it, as the app's card says: their name, email and mobile.
func managerLine(project projects.RegisteredView) string {
	return shell.PartsLine(project.ManagerName, shell.EmailBeside(project.ManagerName, project.ManagerEmail), project.ManagerMobile)
}

// registeredTab is Registered projects in its tab (UC-006, redix-api #175), from Settings, for whoever approves the projects people register:
// each waiting, the earliest start first, read through projects.WaitingOf, the rule the app's route answers. Anyone else is told what it needs
// (redix-api #208 R1).
func (s site) registeredTab(r *http.Request, p shell.Page) (templ.Component, error) {
	if reason := p.Lacking(access.ApproveProjects); reason != "" {
		return shell.RefusedTab(p, reason), nil
	}
	waiting, next, err := s.registeredOf(r.Context(), p, r.URL.Query())
	return registeredList(p, waiting, next, shell.Said{}), err
}

// registeredNext is Registered projects' page after the project the request's before names (redix-api #235 R5), for whoever approves them;
// anyone else is told what it needs, as the tab tells them.
func (s site) registeredNext(r *http.Request, p shell.Page) (templ.Component, error) {
	if reason := p.Lacking(access.ApproveProjects); reason != "" {
		return shell.RefusedTab(p, reason), nil
	}
	waiting, next, err := s.registeredOf(r.Context(), p, r.URL.Query())
	return templ.Join(registeredRows(p, waiting), shell.NextPageMark(next, true)), err
}

// registeredOf is the page of the projects waiting for the admin query asks, as many as p's caller reads at a time, read through projects.WaitingOf, the rule the app's route answers,
// and the mark that asks the next. The error is shell.ErrListChanged, or the database's.
func (s site) registeredOf(ctx context.Context, p shell.Page, query url.Values) ([]projects.RegisteredView, shell.NextMark, error) {
	waiting, err := projects.WaitingOf(ctx, s.Database.Queries())
	if err != nil {
		return nil, shell.NextMark{}, err
	}
	return shell.PageIn(p.Caller.Paging, waiting, "registered", query)
}

// rejectProjectDialog is a registered project's Reject in the details panel, as the app's sheet asks it: the project's name and the reason. 404
// without ApproveProjects, or for no project waiting with that id.
func (s site) rejectProjectDialog(w http.ResponseWriter, r *http.Request, p shell.Page) {
	if !p.May(access.ApproveProjects) {
		http.NotFound(w, r)
		return
	}
	project, found := s.waitingNamed(w, r)
	if !found {
		return
	}
	shell.Draw(w, r, http.StatusOK, rejectProjectForm(p, project, "", ""))
}

// panelAction is Approve or Reject on a registered project, on a route of its own: the rule the app's route runs, and whether it rejects, its
// sheet kept, saying why, when refused (findings row 776).
type panelAction struct {
	path    string
	decide  func(c changes.Change, r *http.Request) error
	rejects bool
}

// panelActions are what whoever approves projects does to one registered.
var panelActions = []panelAction{
	{path: "approve", decide: func(c changes.Change, _ *http.Request) error { return projects.ApproveProject(c) }},
	{path: "reject", rejects: true, decide: func(c changes.Change, r *http.Request) error {
		return projects.RejectProject(c, r.PostFormValue("reason"))
	}},
}

// decideRegistered approves the registered project the path names, or rejects it with its reason, through projects.ApproveProject and
// projects.RejectProject, the rules the app's routes run, and draws Registered projects again; a rejection keeps its sheet, saying why, when
// refused. 403 without ApproveProjects; 404 for no project waiting with that id.
func (s site) decideRegistered(action panelAction) func(http.ResponseWriter, *http.Request, shell.Page) {
	return func(w http.ResponseWriter, r *http.Request, p shell.Page) {
		if r.ParseForm() != nil {
			http.NotFound(w, r)
			return
		}
		if !p.May(access.ApproveProjects) {
			s.Forbidden(w, r, p, access.ApproveProjects)
			return
		}
		project, found := s.waitingNamed(w, r)
		if !found {
			return
		}
		err := s.Writer().Run(r.Context(), project.ID, p.Caller, func(c changes.Change) error { return action.decide(c, r) })
		refusal, err := shell.RefusalOf("registered", err)
		if err != nil {
			shell.Failed(w, r, err)
			return
		}
		if action.rejects && refusal != "" {
			shell.Draw(w, r, http.StatusOK, rejectProjectForm(p, project, strings.TrimSpace(r.PostFormValue("reason")), refusal))
			return
		}
		waiting, next, err := s.registeredOf(r.Context(), p, nil)
		if err != nil {
			shell.Failed(w, r, err)
			return
		}
		if action.rejects {
			shell.Draw(w, r, http.StatusOK, shell.ContentBeside(p, "registered", registeredList(p, waiting, next, shell.Said{})))
			return
		}
		shell.Draw(w, r, http.StatusOK, registeredList(p, waiting, next, shell.Said{Refusal: refusal}), shell.DetailsPanel(true))
	}
}

// waitingNamed is the registered project the path names, among those waiting for whoever approves them; false once it answered, 404 for no
// project waiting with that id.
func (s site) waitingNamed(w http.ResponseWriter, r *http.Request) (projects.RegisteredView, bool) {
	waiting, err := projects.WaitingOf(r.Context(), s.Database.Queries())
	if err != nil {
		shell.Failed(w, r, err)
		return projects.RegisteredView{}, false
	}
	projectID, _ := uuid.Parse(r.PathValue("id"))
	project, ok := shell.Found(waiting, projectID, func(project projects.RegisteredView) uuid.UUID { return project.ID })
	if !ok {
		http.NotFound(w, r)
	}
	return project, ok
}
