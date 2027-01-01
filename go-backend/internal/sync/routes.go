// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package sync

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/accounts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/encode"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// Map routes the sync, for whoever reads the project (UC-030). Each list is read through routes itself, as the app reads it, so every list has the
// one owner its own route is, and one the person may not read is left out (redix-api #208 D18); the accounts' three lists are cut from one read of
// their balances by their owner, accounts.Lists, which leaves out the same (redix-api #240).
func Map(router *web.Router, gate *access.Gate, database db.DB) {
	// Answers a stamp, and every list changed since the stamp sent, each under the path it is read at.
	router.Handle("GET", "/projects/{projectId:guid}/sync", gate.Needs(access.ReadProject, func(w http.ResponseWriter, r *http.Request, caller access.Caller) {
		projectID := web.ID(r, "projectId")
		project := "/projects/" + projectID.String()
		lists, err := accountLists(r.Context(), database.Queries(), projectID, caller, project)
		if err != nil {
			problem.Unexpected(w, r, err)
			return
		}
		for _, address := range []string{"/categories/offered?side=expenses", "/entry-tables", "/columns", "/suppliers", "/suppliers/search?text=",
			"/contracts", "/contracts/standing", "/payment-methods", "/payment-methods/offered"} {
			answer, status := read(router, r, project+address)
			if paged[address] {
				answer, status = whole(router, r, project+address, caller.Paging.Most)
			}
			if status == http.StatusForbidden {
				continue
			}
			if status != http.StatusOK {
				problem.Unexpected(w, r, fmt.Errorf("%s answered %d", address, status))
				return
			}
			lists[project+address] = answer
		}
		written, _ := encode.JSON(lists)
		hash := sha256.Sum256(written)
		stamp := hex.EncodeToString(hash[:])
		if r.URL.Query().Get("since") == stamp {
			lists = map[string]json.RawMessage{}
		}
		web.JSON(w, r, http.StatusOK, syncView{stamp, lists})
	}))
}

// accountLists are caller's lists of projectID's accounts as accounts.Lists cuts them, each as JSON under project's address it is read at. The
// error is the database's, or writing a list's.
func accountLists(ctx context.Context, read *store.Queries, projectID uuid.UUID, caller access.Caller, project string) (map[string]json.RawMessage, error) {
	held, err := accounts.Lists(ctx, read, projectID, caller)
	lists := map[string]json.RawMessage{}
	for address, views := range held {
		written, writeErr := encode.JSON(views)
		lists[project+address], err = written, errors.Join(err, writeErr)
	}
	return lists, err
}
