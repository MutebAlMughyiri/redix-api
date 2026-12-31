// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package projects

import (
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// Status is where a project stands, as the database keeps it, written by name (redix-api #225 row 617).
type Status int64

// The statuses, in the order the database keeps them (lk_project_status).
const (
	Active Status = iota
	Finished
	PendingApproval
	Rejected
)

// statuses names the statuses as the API writes them.
var statuses = web.Enum{"active", "finished", "pendingApproval", "rejected"}

// Name is the status's name, as the API writes it and the web's words key it: "pendingApproval".
func (s Status) Name() string { return statuses[s] }

// MarshalJSON writes the status by its name.
func (s Status) MarshalJSON() ([]byte, error) { return statuses.Write(int64(s)) }

// IsApproved says whether the admin let the project in: active or finished, the projects a person's permissions count in (BR-34).
func (s Status) IsApproved() bool { return s == Active || s == Finished }
