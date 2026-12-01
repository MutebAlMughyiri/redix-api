// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package templates keeps each project manager's own templates (redix-api #111): a template is a hidden project, as the default template
// already is, whose tables and columns its maker alone shapes, on the structure's own screens, and a new project copies; nobody else sees it.
package templates

import (
	"context"
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/naming"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/google/uuid"
)

// templateNameTaken refuses a name another of the maker's templates has (redix-api #111 G6).
const templateNameTaken = "templateNameTaken"

// templateInUse refuses deleting a template a registration waiting for the admin starts from (redix-api #111 D5).
const templateInUse = "templateInUse"

// View is a template as Templates lists it: its name, how many active categories and items it holds, whether it is the default, and whether
// the caller may shape it (redix-api #111 R5, Q5).
type View struct {
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name"`
	IsDefault  bool      `json:"isDefault"`
	MayShape   bool      `json:"mayShape"`
	Categories int       `json:"categories"`
	Items      int       `json:"items"`
}

// ListOf is the default template, then caller's own by name (redix-api #111 R2, R3, R8): the rule both doors call, the app's route and the
// web's Templates. The error is the database's.
func ListOf(ctx context.Context, read *store.Queries, caller access.Caller) ([]View, error) {
	shared, err := viewOf(ctx, read, access.DefaultTemplate)
	if err != nil {
		return nil, err
	}
	shared.IsDefault, shared.MayShape = true, caller.Access.Holds(access.DefaultTemplate, access.ManageStructure)
	views := []View{shared}
	owned, err := read.TemplatesOwnedBy(ctx, caller.UserID)
	if err != nil {
		return nil, err
	}
	for _, row := range owned {
		view, err := viewOf(ctx, read, row.ID)
		if err != nil {
			return nil, err
		}
		view.MayShape = true
		views = append(views, view)
	}
	return views, nil
}

// viewOf is the template templateID with its counts, as Templates lists it.
func viewOf(ctx context.Context, read *store.Queries, templateID uuid.UUID) (View, error) {
	project, err := read.ProjectWithID(ctx, templateID)
	if err != nil {
		return View{}, err
	}
	categories, err := read.CategoriesOf(ctx, templateID)
	if err != nil {
		return View{}, err
	}
	items, err := read.ItemsOf(ctx, templateID)
	if err != nil {
		return View{}, err
	}
	view := View{ID: templateID, Name: project.Name}
	for _, category := range categories {
		if category.IsActive {
			view.Categories++
		}
	}
	for _, item := range items {
		if item.IsActive {
			view.Items++
		}
	}
	return view, nil
}

// Make keeps the change's project, a new id, as a template of the change's actor named name, holding source's tables and columns: the default's
// for New template, a project's for Save as template (redix-api #111 R5, Q2, R10). It is unlinked from source, so changing either changes nothing
// in the other (R12); its maker reads and shapes it, and nobody else holds anything in it (R3). The rule both doors call; invalidName (400) or
// templateNameTaken (409).
func Make(c changes.Change, source uuid.UUID, name string) error {
	named, err := nameFree(c, name)
	if err != nil {
		return err
	}
	if err := c.Q.AddTemplateProject(c.Ctx, store.AddTemplateProjectParams{ID: c.ProjectID, Name: named}); err != nil {
		return err
	}
	if err := c.Save("Templates", c.ProjectID, true, nil, fields(named), func() error {
		return c.Q.AddTemplate(c.Ctx, store.AddTemplateParams{ProjectID: c.ProjectID, OwnerID: c.Actor, CreatedAt: c.Now})
	}); err != nil {
		return err
	}
	for _, permission := range []access.Permission{access.ReadProject, access.ManageStructure} {
		if err := c.Q.AddPermission(c.Ctx, store.AddPermissionParams{ID: uuid.Must(uuid.NewV7()), ProjectID: c.ProjectID, UserID: c.Actor,
			Permission: string(permission)}); err != nil {
			return err
		}
	}
	return structure.CopyInto(c.Ctx, c.Q, source, c.ProjectID)
}

// Rename names the change's project, a template of the change's actor, name (redix-api #111 R5): NotFound for a template not theirs;
// invalidName (400) or templateNameTaken (409).
func Rename(c changes.Change, name string) error {
	before, err := ownTemplate(c)
	if err != nil {
		return err
	}
	named, err := nameFree(c, name)
	if err != nil {
		return err
	}
	return c.Save("Templates", c.ProjectID, false, fields(before.Name), fields(named), func() error {
		return c.Q.RenameTemplate(c.Ctx, store.RenameTemplateParams{ID: c.ProjectID, Name: named})
	})
}

// Delete erases the change's project, a template of the change's actor (redix-api #111 R5): its tables and columns, its permissions and its
// hidden project go, and only its History lines stay, as every deleted record's do (the owner, 2 Dec 2026). NotFound for a template not theirs;
// templateInUse (409) while a registration waiting for the admin starts from it (D5).
func Delete(c changes.Change) error {
	before, err := ownTemplate(c)
	if err != nil {
		return err
	}
	inUse, err := c.Q.TemplateInUse(c.Ctx, c.ProjectID)
	if err != nil {
		return err
	}
	if inUse {
		return changes.Refuse(http.StatusConflict, templateInUse)
	}
	return c.Remove("Templates", c.ProjectID, fields(before.Name), func() error {
		if err := structure.Erase(c.Ctx, c.Q, c.ProjectID); err != nil {
			return err
		}
		if err := c.Q.DeleteTemplatePermissions(c.Ctx, c.ProjectID); err != nil {
			return err
		}
		return c.Q.DeleteTemplateProject(c.Ctx, c.ProjectID)
	})
}

// IsTemplateOf says whether projectID is the default template or one of userID's, the only sources a new project's tables come from (redix-api
// #111 D1). The error is the database's.
func IsTemplateOf(ctx context.Context, read *store.Queries, projectID, userID uuid.UUID) (bool, error) {
	if projectID == access.DefaultTemplate {
		return true, nil
	}
	owners, err := read.TemplateOwnersOf(ctx, projectID)
	return len(owners) == 1 && owners[0] == userID, err
}

// ownTemplate is the change's project when it is a template of the change's actor; NotFound otherwise, so another's template is not even told.
func ownTemplate(c changes.Change) (store.Project, error) {
	mine, err := IsTemplateOf(c.Ctx, c.Q, c.ProjectID, c.Actor)
	if err != nil {
		return store.Project{}, err
	}
	if !mine || c.ProjectID == access.DefaultTemplate {
		return store.Project{}, changes.NotFound
	}
	return c.Q.ProjectWithID(c.Ctx, c.ProjectID)
}

// nameFree is name as a template's name, refused invalidName (400) or templateNameTaken (409) when another of the actor's templates has it.
func nameFree(c changes.Change, name string) (string, error) {
	named, ok := naming.Named(name)
	if !ok {
		return "", changes.Refuse(http.StatusBadRequest, naming.Invalid)
	}
	owned, err := c.Q.TemplatesOwnedBy(c.Ctx, c.Actor)
	if err != nil {
		return "", err
	}
	for _, row := range owned {
		if row.Name == named && row.ID != c.ProjectID {
			return "", changes.Refuse(http.StatusConflict, templateNameTaken)
		}
	}
	return named, nil
}

// fields is a template as History keeps it.
func fields(name string) map[string]any { return map[string]any{"Name": name} }
