// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package registration

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/projects"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations/wordkey"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// registering is the Register new project form as typed so far: what goes into projects.Start, the units added one at a time.
type registering struct {
	name, description, startDate string
	units                        []string
}

// registeringOf is the form r carries, read already; the start date today's in the server's clock when none was chosen, as the app opens on today.
func (s site) registeringOf(r *http.Request) registering {
	typed := registering{name: r.PostFormValue("name"), description: r.PostFormValue("description"), startDate: r.PostFormValue("startDate"),
		units: r.PostForm["unit"]}
	if typed.startDate == "" {
		typed.startDate = s.freshRegistering().startDate
	}
	return typed
}

// registerTab is Register new project in its tab, opened from the project menu (redix-api #164, #190 R15).
func (s site) registerTab(_ *http.Request, p shell.Page) (templ.Component, error) {
	return registerProject(p, "", s.freshRegistering()), nil
}

// freshRegistering is the form before anything is typed: today its start date, as the app's form starts.
func (s site) freshRegistering() registering {
	return registering{startDate: s.Clock.Now().Format(time.DateOnly)}
}

// registerUnits answers the form's units with the one typed added, or the one named removed, its typing field emptied and waiting for the next, as
// the app's Add unit and swipe do; nothing is kept until Send for approval.
func (s site) registerUnits(w http.ResponseWriter, r *http.Request) {
	p, err := s.Page(r)
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	typed, removing := strings.TrimSpace(r.PostFormValue("unitName")), r.PostFormValue("remove")
	units := r.PostForm["unit"]
	if removed, err := strconv.Atoi(removing); err == nil {
		if removed >= 0 && removed < len(units) {
			units = slices.Delete(slices.Clone(units), removed, removed+1)
		}
	} else if typed != "" {
		units = append(units, typed)
	}
	shell.Draw(w, r, http.StatusOK, unitsTyped(p, units, true))
}

// register starts the project the form describes for the person signed in, its manager, through the rule the app's route runs (projects.Create,
// UC-004): the form again, emptied and saying the project waits for the admin, the project menu beside it holding it; or as typed, saying why not
// in the app's words (redix-api #164). 404 for a form that cannot be read, as every form's.
func (s site) register(w http.ResponseWriter, r *http.Request, p shell.Page) {
	if r.ParseForm() != nil {
		http.NotFound(w, r)
		return
	}
	typed := s.registeringOf(r)
	startDate, _ := time.Parse(time.DateOnly, typed.startDate)
	_, refusal, err := projects.Create(r.Context(), s.Database, s.Clock.Now(), p.Caller, projects.Start{Name: typed.name, StartDate: moment.Date{Time: startDate},
		Units: typed.units, Description: typed.description})
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	if refusal != "" {
		shell.Draw(w, r, http.StatusOK, registerProject(p, "projects."+refusal, typed))
		return
	}
	if p, err = s.Identify(r, p, p.Caller); err != nil {
		shell.Failed(w, r, err)
		return
	}
	p.Notice = shell.PartsLine(typed.name, p.Words.Of(wordkey.ProjectsPending))
	shell.Draw(w, r, http.StatusOK, registerProject(p, "", s.freshRegistering()), shell.ProjectMenuBeside(p))
}
