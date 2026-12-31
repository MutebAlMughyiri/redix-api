// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package config

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// Map routes GET /config, open to everyone (UC-070, #186 R3). Beside the configuration values it answers fixed, the limits the API's checks hold to
// that are no configuration value, each by its key, so the app checks a field against the API's own number before it sends (redix-api #107 R8), and
// lists, what the app shows as the API keeps it, each by its key with its members joined by commas (findings rows 645, 646).
func Map(router *web.Router, database db.DB, fixed map[string]int, lists map[string][]string) {
	values := database.Queries()
	// Every public setting and every fixed limit, by its key, open to anyone.
	router.Handle("GET", "/config", func(w http.ResponseWriter, r *http.Request) {
		rows, err := values.PublicValues(r.Context())
		if err != nil {
			problem.Unexpected(w, r, err)
			return
		}
		byKey := make(map[string]string, len(rows)+len(fixed))
		for _, row := range rows {
			byKey[row.Key] = row.Value
		}
		for key, limit := range fixed {
			byKey[key] = strconv.Itoa(limit)
		}
		for key, list := range lists {
			byKey[key] = strings.Join(list, ",")
		}
		web.JSON(w, r, http.StatusOK, byKey)
	})
}
