// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"context"
	"net/http"
	"slices"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/projects"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/templates"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/zones"
)

// Templates, each manager's own (UC-074, redix-api #111), as the app's Templates screen keeps them: listed in their tab from My account; made,
// renamed and deleted in the details panel; opened in the shell, where the structure's own pages shape them (D2).

// templateTabs are what the shell offers while it works in a template: its structure's pages alone.
var templateTabs = []string{"categories", "itemColumns", "itemTables"}

// templatesTab is Templates, as the app's screen lists them.
func (s site) templatesTab(r *http.Request, p page) (templ.Component, error) {
	listed, err := templates.ListOf(r.Context(), s.Database.Queries(), p.caller)
	return templatesList(p, listed, said{}), err
}

// templateDetails is New template (new), or a template of the caller's own renamed (asking=rename) or deleted, asked first (asking=delete), in
// the details panel. 404 for a template not the caller's own, or a form there is none of.
func (s site) templateDetails(w http.ResponseWriter, r *http.Request) {
	p, ok := s.working(w, r)
	if !ok {
		return
	}
	template, asking, found, err := s.templateAsked(r, p, r.URL.Query().Get("asking"))
	switch {
	case err != nil:
		failed(w)
	case !found:
		http.NotFound(w, r)
	default:
		draw(w, r, http.StatusOK, templateForm(p, template, asking, "", ""))
	}
}

// keepTemplate keeps what one of Templates' forms asks, through the rules the app's routes run - templates.Make from the default, Rename and
// Delete - each in a change of the template's: Templates again beside the closed panel, or the form saying why not in the app's words. 404 for a
// template not the caller's own, or a form there is none of.
func (s site) keepTemplate(w http.ResponseWriter, r *http.Request) {
	p, ok := s.working(w, r)
	if !ok {
		return
	}
	template, asking, found, err := s.templateAsked(r, p, r.PathValue("asking"))
	if err != nil {
		failed(w)
		return
	}
	if !found || r.ParseForm() != nil {
		http.NotFound(w, r)
		return
	}
	typed := r.PostFormValue("name")
	changed := template.ID
	if asking == "new" {
		changed = uuid.Must(uuid.NewV7())
	}
	err = changes.Writer{Database: s.Database, Clock: s.Clock}.Run(r.Context(), changed, p.caller, func(c changes.Change) error {
		switch asking {
		case "new":
			return templates.Make(c, access.DefaultTemplate, typed)
		case "rename":
			return templates.Rename(c, typed)
		}
		return templates.Delete(c)
	})
	refusal, err := refusalOf("templates", err)
	if err != nil {
		failed(w)
		return
	}
	if refusal != "" {
		draw(w, r, http.StatusOK, templateForm(p, template, asking, typed, refusal))
		return
	}
	listed, err := templates.ListOf(r.Context(), s.Database.Queries(), p.caller)
	if err != nil {
		failed(w)
		return
	}
	draw(w, r, http.StatusOK, templatesBeside(p, listed), detailsPanel(true))
}

// templateAsked is the template a form of Templates' asks about, by the path's id, and the form: new for New template, else rename or delete of
// a template of the caller's own; found false for anything else.
func (s site) templateAsked(r *http.Request, p page, asking string) (templates.View, string, bool, error) {
	if r.PathValue("id") == "new" {
		return templates.View{}, "new", true, nil
	}
	id, _ := uuid.Parse(r.PathValue("id"))
	listed, err := templates.ListOf(r.Context(), s.Database.Queries(), p.caller)
	at := slices.IndexFunc(listed, func(template templates.View) bool { return template.ID == id && !template.IsDefault })
	if err != nil || at < 0 || (asking != "rename" && asking != "delete") {
		return templates.View{}, asking, false, err
	}
	return listed[at], asking, true, nil
}

// openTemplate opens the template the path names in the shell, its Categories in front, as the app's tap opens it on the structure's screens
// (D2): 404 for a template the caller may not shape.
func (s site) openTemplate(w http.ResponseWriter, r *http.Request) {
	p, ok := s.working(w, r)
	if !ok {
		return
	}
	chosen, _ := uuid.Parse(r.PathValue("id"))
	p.view.Project, p.view.Tabs, p.view.Active = chosen, []string{"categories"}, "categories"
	p, err := s.open(r, p, p.caller)
	if err != nil {
		failed(w)
		return
	}
	if !p.inTemplate || p.project.ID != chosen {
		http.NotFound(w, r)
		return
	}
	p.view.keepProject(w)
	p.view.keepTabs(w)
	reshell(w, r, p)
}

// inTemplateOf is p working in id when id is a template the caller may shape - their own, or the default for the admin - as a project with the
// structure's permissions alone, so its pages serve it unchanged (D2); p as it was for an id that is none.
func (s site) inTemplateOf(ctx context.Context, p page, id uuid.UUID) (page, error) {
	listed, err := templates.ListOf(ctx, s.Database.Queries(), p.caller)
	for _, template := range listed {
		if template.ID == id && template.MayShape {
			p.project = projects.View{ID: template.ID, Name: template.Name, Status: "active", TimeZone: zones.Riyadh,
				Permissions: []access.Permission{access.ReadProject, access.ManageStructure}}
			p.inTemplate = true
		}
	}
	return p, err
}

// templateName is how Templates names template: the default by its word, as everyone's, every other by its own name.
func templateName(p page, template templates.View) string {
	if template.IsDefault {
		return p.words.Of("templates.default")
	}
	return template.Name
}

// templateFormTitle is the word of a form of Templates', its title and its button.
func templateFormTitle(asking string) string {
	switch asking {
	case "new":
		return "templates.new"
	case "rename":
		return "templates.rename"
	}
	return "swipe.remove"
}

// templateFormPath is where a form of Templates' is sent.
func templateFormPath(template templates.View, asking string) string {
	if asking == "new" {
		return "/templates/new/new"
	}
	return "/templates/" + template.ID.String() + "/" + asking
}

// typedOrName is what a template's name field holds: what was typed, else the name it renames.
func typedOrName(typed string, template templates.View) string {
	if typed != "" {
		return typed
	}
	return template.Name
}
