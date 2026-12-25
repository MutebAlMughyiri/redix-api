// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package auth signs people in with a code sent to their email and keeps their sessions (UC-002, redix-api #190), and makes the first admin (BR-29).
package auth

import (
	"context"
	"fmt"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/users"
	"github.com/google/uuid"
)

// SeedAdmin makes the first user, the admin (BR-29), when the database has no user and the settings name an email, REDIX_Admin__Email: they sign in
// by a code sent to it and hold every server-wide permission, access.ServerWide: approving projects (redix-api #190 D2), changing the VAT rate
// (#198 D2) and seeing the monitoring (#151). An email that is not one stops the server, naming the variable.
func SeedAdmin(ctx context.Context, database db.DB, email string, now moment.Moment) error {
	if email == "" {
		return nil
	}
	return database.InTx(ctx, func(q *store.Queries) error {
		if has, err := q.HasUsers(ctx); err != nil || has {
			return err
		}
		admin, err := users.New(ctx, q, "", "", email, now)
		if err != nil {
			return fmt.Errorf("REDIX_Admin__Email makes the first admin: %w", err)
		}
		if err := users.Add(ctx, q, admin, admin.ID, now); err != nil {
			return err
		}
		for _, permission := range access.ServerWide {
			given := store.AddSystemPermissionParams{ID: uuid.Must(uuid.NewV7()), UserID: admin.ID, Permission: string(permission)}
			if err := q.AddSystemPermission(ctx, given); err != nil {
				return err
			}
		}
		return nil
	})
}
