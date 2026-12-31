// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package sync

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/encode"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// Map routes the sync, for whoever reads the project (UC-030). Each list is read through routes itself, as the app reads it, so every list has the
// one owner its own route is, and one the person may not read is left out (redix-api #208 D18).
func Map(router *web.Router, gate *access.Gate) {
	// Answers a stamp, and every list changed since the stamp sent, each under the path it is read at.
	router.Handle("GET", "/projects/{projectId:guid}/sync", gate.Needs(access.ReadProject, func(w http.ResponseWriter, r *http.Request, caller access.Caller) {
		project := "/projects/" + web.ID(r, "projectId").String()
		lists := map[string]json.RawMessage{}
		for _, address := range []string{"/categories/offered?side=expenses", "/entry-tables", "/columns", "/suppliers", "/suppliers/search?text=",
			"/contracts", "/contracts/standing", "/accounts", "/accounts/offered", "/accounts/offered/revenue", "/payment-methods", "/payment-methods/offered"} {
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
