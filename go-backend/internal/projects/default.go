// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package projects

import (
	"context"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/google/uuid"
)

// The project a person's sign-in opens straight into (AC-37.1, redix-api #148).

// defaultProjectView is what POST /projects/{projectId}/default and DELETE /projects/default answer (UC-010): the project sign-in opens straight
// into, "" for none.
type defaultProjectView struct {
	DefaultProjectID string `json:"defaultProjectId"`
}

// DefaultOf is the project userID chose to open straight into, named only while held may still read it, so one check covers every way of
// losing it, being made inactive included (AC-37.2, #126); uuid.Nil when there is none: what the app's sign-in names and the web lands in
// (redix-api #165). The error is the database's.
func DefaultOf(ctx context.Context, read *store.Queries, userID uuid.UUID, held access.Access) (uuid.UUID, error) {
	chosen, err := read.DefaultProjectOf(ctx, userID)
	if err != nil || len(chosen) == 0 || !held.Holds(chosen[0], access.ReadProject) {
		return uuid.Nil, err
	}
	return chosen[0], nil
}

// SetDefault makes projectID the project userID's sign-in opens straight into (AC-37.1): the rule both doors call, the app's star and the web's
// (redix-api #165). changes.NotFound for a project there is none of; any other error is the database's.
func SetDefault(ctx context.Context, database db.DB, userID, projectID uuid.UUID) error {
	return database.InTx(ctx, func(q *store.Queries) error {
		if _, err := changes.Found(q.ProjectWithID(ctx, projectID)); err != nil {
			return err
		}
		return q.SetDefaultProject(ctx, store.SetDefaultProjectParams{UserID: userID, ProjectID: projectID})
	})
}

// RemoveDefault lets userID's sign-in open the project list again (AC-37.1), on either door. The error is the database's.
func RemoveDefault(ctx context.Context, database db.DB, userID uuid.UUID) error {
	return database.InTx(ctx, func(q *store.Queries) error { return q.RemoveDefaultProject(ctx, userID) })
}
