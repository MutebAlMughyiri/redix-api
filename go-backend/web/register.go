// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/projects"
)

// registering is the Register new project form as typed so far: what goes into projects.Start, the units added one at a time.
type registering struct {
	name, description, startDate string
	units                        []string
}

// registeringOf is the form r carries; the start date today's in the server's clock when none was chosen, as the app opens on today.
func (s site) registeringOf(r *http.Request) registering {
	_ = r.ParseForm()
	typed := registering{name: r.PostFormValue("name"), description: r.PostFormValue("description"), startDate: r.PostFormValue("startDate"),
		units: r.PostForm["unit"]}
	if typed.startDate == "" {
		typed.startDate = s.freshRegistering().startDate
	}
	return typed
}

// registerTab is Register new project in its tab, opened from the project menu (redix-api #164, #190 R15).
func (s site) registerTab(_ *http.Request, p page) (templ.Component, error) {
	return registerProject(p, "", s.freshRegistering()), nil
}

// freshRegistering is the form before anything is typed: today its start date, as the app's form starts.
func (s site) freshRegistering() registering {
	return registering{startDate: s.Clock.Now().Format(time.DateOnly)}
}

// registerUnits answers the form's units with the one typed added, or the one named removed, its typing field emptied and waiting for the next, as
// the app's Add unit and swipe do; nothing is kept until Send for approval.
func (s site) registerUnits(w http.ResponseWriter, r *http.Request) {
	p, err := s.page(r)
	if err != nil {
		failed(w)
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
	draw(w, r, http.StatusOK, unitsTyped(p, units, true))
}

// register starts the project the form describes for the person signed in, its manager, through the rule the app's route runs (projects.Create,
// UC-004): the form again, emptied and saying the project waits for the admin, the project menu beside it holding it; or as typed, saying why not
// in the app's words (redix-api #164).
func (s site) register(w http.ResponseWriter, r *http.Request) {
	p, ok := s.working(w, r)
	if !ok {
		return
	}
	typed := s.registeringOf(r)
	startDate, _ := time.Parse(time.DateOnly, typed.startDate)
	_, refusal, err := projects.Create(r.Context(), s.Database, s.Clock.Now(), p.caller, projects.Start{Name: typed.name, StartDate: moment.Date{Time: startDate},
		Units: typed.units, Description: typed.description})
	if err != nil {
		failed(w)
		return
	}
	if refusal != "" {
		draw(w, r, http.StatusOK, registerProject(p, "projects."+refusal, typed))
		return
	}
	if p, err = s.identify(r, p, p.caller); err != nil {
		failed(w)
		return
	}
	p.notice = typed.name + " · " + p.words.Of("projects.pending")
	draw(w, r, http.StatusOK, registerProject(p, "", s.freshRegistering()), projectMenuBeside(p))
}
