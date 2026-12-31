// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package histories

import (
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// ApprovalHistoryKind is what a line of the approval history says was decided (redix-api #167).
type ApprovalHistoryKind int64

// The decisions, in the order the API names them.
const (
	ApprovalApproved ApprovalHistoryKind = iota
	ApprovalRejected
)

var approvalKinds = web.Enum{"approved", "rejected"}

// MarshalJSON writes the decision by its name.
func (k ApprovalHistoryKind) MarshalJSON() ([]byte, error) { return approvalKinds.Write(int64(k)) }

// Name is the decision by its name, as the API writes it and the web's words key it: "approved".
func (k ApprovalHistoryKind) Name() string { return approvalKinds[k] }
