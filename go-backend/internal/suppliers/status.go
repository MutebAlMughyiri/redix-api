// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package suppliers

import (
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// Where a supplier stands: anyone may pick an approved one; one added from the field waits for whoever approves suppliers.
const (
	approved status = iota
	pendingApproval
)

var statuses = web.Enum{"approved", "pendingApproval"}

type status int64

// MarshalJSON writes the status by its name.
func (s status) MarshalJSON() ([]byte, error) { return statuses.Write(int64(s)) }
