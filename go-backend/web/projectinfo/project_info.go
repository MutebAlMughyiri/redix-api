// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package projectinfo

import (
	"net/http"
	"slices"
	"strconv"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/projects"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/zones"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// infoAsking is one of More info's forms, as the app's dialogs ask it: the permission it asks (redix-api #208 R3), its title, its field's label and
// its button, whether it is kept from More info itself rather than from the details panel, and what it keeps.
type infoAsking struct {
	needs              access.Permission
	title, label, save string
	inPlace            bool
	keep               func(c changes.Change, typed string, unit projects.Unit) error
}

// infoAskings are More info's forms by what they ask (UC-006): the name, the time zone, the location, a unit added, a unit deleted, the
// description and «تفعيل البيع» (redix-api #229 D4), both kept in place, and the project closed.
var infoAskings = map[string]infoAsking{
	"rename": {needs: access.EditProject, title: translations.ProjectsRename, label: translations.ProjectsName, save: translations.ProjectsSave,
		keep: func(c changes.Change, typed string, _ projects.Unit) error { return projects.RenameProject(c, typed) }},
	"timeZone": {needs: access.EditProject, title: translations.ProjectsTimeZone, label: translations.ProjectsName, save: translations.ProjectsSave,
		keep: func(c changes.Change, typed string, _ projects.Unit) error { return projects.SetTimeZone(c, typed) }},
	"location": {needs: access.EditProject, title: translations.ProjectInfoLocation, label: translations.ProjectsName, save: translations.ProjectsSave,
		keep: func(c changes.Change, typed string, _ projects.Unit) error { return projects.LocateProject(c, typed) }},
	"unit": {needs: access.AddUnits, title: translations.ProjectsAddUnit, label: translations.ProjectsUnitName, save: translations.ProjectsAddUnit,
		keep: func(c changes.Change, typed string, _ projects.Unit) error { return projects.AddUnit(c, typed) }},
	"deleteUnit": {needs: access.DeleteUnits, title: translations.SwipeRemove, label: translations.ProjectsName, save: translations.SwipeRemove,
		keep: func(c changes.Change, _ string, unit projects.Unit) error { return projects.DeleteUnit(c, unit.ID) }},
	"describe": {needs: access.EditProject, inPlace: true,
		keep: func(c changes.Change, typed string, _ projects.Unit) error { return projects.DescribeProject(c, typed) }},
	"sells": {needs: access.EditProject, inPlace: true,
		keep: func(c changes.Change, typed string, _ projects.Unit) error {
			return projects.SellProject(c, typed == structure.On)
		}},
	"close": {needs: access.CloseProject, title: translations.ProjectsClose, label: translations.ProjectsName, save: translations.ProjectsClose,
		keep: func(c changes.Change, _ string, _ projects.Unit) error { return projects.CloseProject(c) }},
}

// renamingUnit is Add unit's form asked of a unit the project holds: that unit's Rename.
var renamingUnit = infoAsking{needs: access.EditUnits, title: translations.ProjectsRenameUnit, label: translations.ProjectsUnitName, save: translations.ProjectsSave,
	keep: func(c changes.Change, typed string, unit projects.Unit) error {
		return projects.RenameUnit(c, unit.ID, typed)
	}}

// infoAskingOf is the form asking names, a unit's Rename when unitFound, and whether there is one: none of a unit's Delete without its unit.
func infoAskingOf(asking string, unitFound bool) (infoAsking, bool) {
	asked, known := infoAskings[asking]
	switch {
	case asking == "unit" && unitFound:
		return renamingUnit, true
	case asking == "deleteUnit":
		return asked, unitFound
	}
	return asked, known
}

// utcOffset is a time zone's distance from UTC as the app's utcOffsetText writes it: UTC+3, UTC−3:30.
func utcOffset(minutes int) string {
	sign := "+"
	if minutes < 0 {
		sign, minutes = "−", -minutes
	}
	text := "UTC" + sign + strconv.Itoa(minutes/60)
	if rest := minutes % 60; rest != 0 {
		text += ":" + strconv.Itoa(rest/10) + strconv.Itoa(rest%10)
	}
	return text
}

// zoneWord is the word of the time zone named name, as the app's city names it: a project holds only a zone REDIX offers (SetTimeZone).
func zoneWord(p shell.Page, name string) string {
	at := slices.IndexFunc(zones.All, func(zone zones.Zone) bool { return zone.Name == name })
	return p.Words.Of(zones.All[at].WordKey)
}

// unitOf is the project's unit with unitID.
func unitOf(project projects.View, unitID uuid.UUID) (projects.Unit, bool) {
	at := slices.IndexFunc(project.Units, func(unit projects.Unit) bool { return unit.ID == unitID })
	if at < 0 {
		return projects.Unit{}, false
	}
	return project.Units[at], true
}

// projectInfoTab is More info in its tab (UC-006, redix-api #175), for everyone in the project: what the app's screen shows, changed by whoever
// manages it.
func (s site) projectInfoTab(_ *http.Request, p shell.Page) (templ.Component, error) {
	return projectInfoPage(p, shell.Said{}), nil
}

// projectInfoDetails is one of More info's forms in the details panel, as the app's dialogs ask them: Rename (rename), the time zones
// (timeZone), the location (location), Add unit (unit), a unit's Rename (unit and its id) and Delete asked first (deleteUnit), and Close the
// project asked first (close).
// 404 without the form's own permission (infoAsking.needs), for a form kept in place, or for a form or a unit there is none of.
func (s site) projectInfoDetails(w http.ResponseWriter, r *http.Request, p shell.Page) {
	asking := r.PathValue("asking")
	unitID, _ := uuid.Parse(r.URL.Query().Get("unit"))
	unit, unitFound := unitOf(p.Project, unitID)
	asked, known := infoAskingOf(asking, unitFound)
	if !p.InProject() || !known || asked.inPlace || (r.URL.Query().Get("unit") != "" && !unitFound) || p.Refusal(asked.needs) != "" {
		http.NotFound(w, r)
		return
	}
	shell.Draw(w, r, http.StatusOK, projectInfoForm(p, asking, asked, unit, "", "", s.Clock.Now()))
}

// keepProjectInfo keeps what one of More info's forms asks, through the rule the app's route runs: the name (rename), the time zone (timeZone),
// the location (location), a unit added (unit), renamed (unit with its id) or deleted (deleteUnit), the description (describe), «تفعيل البيع» (sells,
// redix-api #229 D4), or the project closed (close). Kept, the details panel closes and More info is drawn again beside it with the project's name
// wherever the shell shows it; the description and «تفعيل البيع», kept from More info itself, answer it in place saying it was saved, as the app does, or why not. 403 without the form's own permission
// (infoAsking.needs); 404 for a form or a unit there is none of.
func (s site) keepProjectInfo(w http.ResponseWriter, r *http.Request, p shell.Page) {
	asking := r.PathValue("asking")
	unitID, _ := uuid.Parse(r.PostFormValue("unit"))
	unit, unitFound := unitOf(p.Project, unitID)
	asked, known := infoAskingOf(asking, unitFound)
	if !p.InProject() || r.ParseForm() != nil || !known || (r.PostFormValue("unit") != "" && !unitFound) {
		http.NotFound(w, r)
		return
	}
	if !p.May(asked.needs) {
		s.Forbidden(w, r, p, asked.needs)
		return
	}
	typed := r.PostFormValue("value")
	err := s.Writer().Run(r.Context(), p.Project.ID, p.Caller, func(c changes.Change) error { return asked.keep(c, typed, unit) })
	refusal, err := shell.RefusalOf("projects", err)
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	if refusal != "" && !asked.inPlace {
		shell.Draw(w, r, http.StatusOK, projectInfoForm(p, asking, asked, unit, typed, refusal, s.Clock.Now()))
		return
	}
	if p, err = s.Open(r, p, p.Caller); err != nil {
		shell.Failed(w, r, err)
		return
	}
	if asked.inPlace {
		saying := shell.Said{Refusal: refusal}
		if refusal == "" {
			saying.Notice = translations.ProjectInfoSaved
		}
		shell.Draw(w, r, http.StatusOK, projectInfoPage(p, saying))
		return
	}
	shell.Draw(w, r, http.StatusOK, projectInfoBeside(p, shell.Said{}), shell.DetailsPanel(true))
}

// startLine is the line under the project's name, as the app's says it: its start date, and that it reads only once finished.
func startLine(p shell.Page) string {
	readOnly := ""
	if p.Finished() {
		readOnly = p.Words.Of(translations.ProjectsReadOnly)
	}
	return shell.PartsLine(p.Words.Of(translations.ProjectsStartDate)+" "+shell.DateText(p.Project.StartDate.Time), readOnly)
}

// typedOr is what a field of More info's forms holds: what was typed, else the name it renames or the location it changes.
func typedOr(typed, asking string, unit projects.Unit, p shell.Page) string {
	switch {
	case typed != "":
		return typed
	case asking == "rename":
		return p.Project.Name
	case asking == "location":
		return p.Project.Location
	}
	return unit.Name
}

// copyProjectID puts the project's UUID on the clipboard and says so beside it (redix-api #202 R4, G8). A constant of our own, holding no
// person's data.
const copyProjectID = `navigator.clipboard.writeText(document.getElementById('projectInfo.projectId').textContent).then(() => { document.getElementById('projectInfo.idCopied').hidden = false })`
