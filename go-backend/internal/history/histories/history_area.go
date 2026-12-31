// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package histories

import (
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// HistoryArea is what a line of the project history is filtered under (R5), then what a line of one's own history is (UC-069).
type HistoryArea int64

// The areas, in the order the API names them.
const (
	AreaEntries HistoryArea = iota
	AreaAccounts
	AreaSuppliers
	AreaStructure
	AreaProject
	AreaPeople
	AreaSignIn
	AreaBiometrics
	AreaDetails
)

var areas = web.Enum{"entries", "accounts", "suppliers", "structure", "project", "people", "signIn", "biometrics", "details"}

// MarshalJSON writes the area by its name.
func (v HistoryArea) MarshalJSON() ([]byte, error) { return areas.Write(int64(v)) }

// Name is the area by its name, as the API writes it and the web's words key it: "entries".
func (v HistoryArea) Name() string { return areas[v] }
