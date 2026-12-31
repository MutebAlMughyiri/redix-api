// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package shell

import (
	"net/http"
	"net/url"
	"time"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/projects"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/zones"
)

// ProjectOf is the project p's caller works in: the one they chose here, else their default project, else none while they choose one, as the
// app lands on its project list (AC-37.1, redix-api #165).
func (p Page) ProjectOf() projects.View {
	if chosen, found := p.Openable(p.View.Project); found {
		return chosen
	}
	project, _ := p.Openable(p.defaultProject)
	return project
}

// Openable is the project of p's list with id, when p's caller may open it.
func (p Page) Openable(id uuid.UUID) (projects.View, bool) {
	for _, project := range p.projects {
		if project.ID == id && project.MayOpen() {
			return project, true
		}
	}
	return projects.View{}, false
}

// InProject says whether p's caller works in a project, or still chooses one.
func (p Page) InProject() bool { return p.Project.ID != uuid.Nil }

// ProjectAddress is path naming p's project in its query, for a file's plain link, which carries no header: it hands over this tab's project's
// file, whichever project another tab chose since (findings row 681).
func (p Page) ProjectAddress(path string) string {
	return path + "?" + url.Values{projectQuery: {p.Project.ID.String()}}.Encode()
}

// projectHeaders names p's project on every request the shell's elements make, as htmx hands a parent's hx-headers down; none while the caller
// still chooses a project (findings row 681).
func (p Page) projectHeaders() templ.Attributes {
	if !p.InProject() {
		return templ.Attributes{}
	}
	return templ.Attributes{"hx-headers": `{"` + projectHeader + `":"` + p.Project.ID.String() + `"}`}
}

// AttachmentAddress is the address of the kept file attachmentID names, in p's project.
func (p Page) AttachmentAddress(attachmentID string) string {
	return p.ProjectAddress("/attachment/" + attachmentID)
}

// may: whether p's caller holds permission in the project they work in, as the app's buttons ask it.
func (p Page) May(permission access.Permission) bool {
	return p.Caller.Access.Holds(p.Project.ID, permission)
}

// Lacking is why p's caller may not use what permission allows, «يحتاج صلاحية «...»», or "" while they hold it (redix-api #208 R7): what a gray
// control and a tab opened without it say.
func (p Page) Lacking(permission access.Permission) string {
	if p.May(permission) {
		return ""
	}
	return p.Words.Of(translations.PermissionsNeeds) + " «" + p.Words.Of(permission.Word()) + "»"
}

// Refusal is why p's caller may not change what permission allows, "" while they may: the project finished, which only reads (AC-04.1), then
// the permission they lack (redix-api #208 R7).
func (p Page) Refusal(permission access.Permission) string {
	if p.Finished() {
		return p.Words.Of(ProjectFinished)
	}
	return p.Lacking(permission)
}

// WholeLacking is why p's caller may not use what permission allows over the whole project, "" while they may: every table seen first, since
// one document for everyone needs them all (access.Whole, #106 R12), then permission, as the app's Project.wholeLacking says it.
func (p Page) WholeLacking(permission access.Permission) string {
	if !p.Caller.Access.SeesEveryTable(p.Project.ID) {
		return p.Words.Of(translations.PermissionsNeedsEveryTable)
	}
	return p.Lacking(permission)
}

// WholeRefusal is why p's caller may not change what permission allows over the whole project now, "" while they may: every table seen first,
// then the project finished, then permission, as the app's Project.wholeRefusal says it.
func (p Page) WholeRefusal(permission access.Permission) string {
	if !p.Caller.Access.SeesEveryTable(p.Project.ID) {
		return p.Words.Of(translations.PermissionsNeedsEveryTable)
	}
	return p.Refusal(permission)
}

// InUse is the word key's text while used, why a thing in use may not be deleted, and "" while it is not.
func InUse(p Page, used bool, key string) string {
	if !used {
		return ""
	}
	return p.Words.Of(key)
}

// Gray is what a control carries while reason says why it may not be used: disabled, the reason in its title (redix-api #208 R1, R7); nothing
// while reason is "". The one look of every control a permission or a finished project stops, which is drawn either way.
func Gray(reason string) templ.Attributes {
	if reason == "" {
		return templ.Attributes{}
	}
	return templ.Attributes{"disabled": true, "title": reason}
}

// Location is the time zone of the project p's caller works in, as the project list answered it - Riyadh's with none chosen -, in which the web
// writes every moment (findings row 379).
func (p Page) Location() *time.Location { return zones.Location(p.Project.TimeZone) }

// Finished says whether the project p's caller works in is finished, so it only reads (AC-04.1).
func (p Page) Finished() bool { return p.Project.Status == projects.Finished }

// ProjectFinished is the word key of the one sentence a finished project's refusal says, whatever was refused (AC-04.1, findings row 529).
const ProjectFinished = translations.ProjectsProjectFinished

// Change runs act as one change to p's project, as a route the API gates with Changes runs it: refused ProjectFinished in a finished project
// (AC-04.1), as access.Gate.Changes refuses the app's, each page saying it in its own words as the app does; otherwise Writer.Run's. The one
// place the web refuses a finished project, every change of a gated area through it (findings row 375). The error is the refusal, or the
// database's.
func (s Site) Change(r *http.Request, p Page, act func(changes.Change) error) error {
	if p.Finished() {
		return changes.Refuse(http.StatusConflict, "projectFinished")
	}
	return s.Writer().Run(r.Context(), p.Project.ID, p.Caller, act)
}

// Writer is the web's one way to write a change, the shared changes.Writer every route of the API writes through.
func (s Site) Writer() changes.Writer { return changes.Writer{Database: s.Database, Clock: s.Clock} }

// StatusWord is the word of a project's status, as the app's project list chips it.
func StatusWord(status projects.Status) string {
	if status == projects.PendingApproval {
		return translations.ProjectsPending
	}
	return "projects." + status.Name()
}

// starProject makes the project the path names the one the person's sign-in opens straight into, or clears it when it already is, as the app's
// star does (AC-37.1, redix-api #165); the list answers in place, still open, saying so: 404 for a project they may not open.
func (s Site) starProject(w http.ResponseWriter, r *http.Request, p Page) {
	starred, _ := uuid.Parse(r.PathValue("id"))
	project, found := p.Openable(starred)
	if !found {
		http.NotFound(w, r)
		return
	}
	notice, err := "", error(nil)
	if p.defaultProject == starred {
		err = projects.RemoveDefault(r.Context(), s.Database, p.Caller.UserID)
		p.defaultProject = uuid.Nil
	} else {
		err = projects.SetDefault(r.Context(), s.Database, p.Caller.UserID, starred)
		p.defaultProject, notice = starred, p.Words.Of(translations.ProjectsDefaultSet, project.Name)
	}
	if err != nil {
		Failed(w, r, err)
		return
	}
	Draw(w, r, http.StatusOK, ProjectMenu(p, notice))
}

// chooseProject makes the project the path names the one the person works in, and opens its home in the whole shell, as choosing a project on the
// phone opens its home (redix-api #165): 404 for a project they may not open.
func (s Site) chooseProject(w http.ResponseWriter, r *http.Request, p Page, caller access.Caller) {
	chosen, _ := uuid.Parse(r.PathValue("id"))
	p.View.Project, p.View.Tabs, p.View.Active = chosen, []string{"home"}, "home"
	p, err := s.Open(r, p, caller)
	if err != nil {
		Failed(w, r, err)
		return
	}
	if p.Project.ID != chosen || chosen == uuid.Nil {
		http.NotFound(w, r)
		return
	}
	p.View.KeepProject(w)
	p.View.KeepTabs(w)
	Reshell(w, r, p)
}
