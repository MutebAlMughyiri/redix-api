// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package users

import (
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history/historyaction"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/notifications"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// requestStatus is where a request stands, as lk_permission_request_status numbers it.
type requestStatus int64

const (
	waiting requestStatus = iota
	approved
	rejected
)

var requestStatuses = web.Enum{"waiting", "approved", "rejected"}

// MarshalJSON writes the request's status by its name.
func (s requestStatus) MarshalJSON() ([]byte, error) { return requestStatuses.Write(int64(s)) }

// closings is what closing a request as each status writes (redix-api #156): History's action, and the notice its asker is told, of a permission
// request (redix-api #112) and of a join request (redix-api #202).
var closings = [...]struct {
	action           historyaction.Action
	permission, join notifications.Kind
}{
	approved: {historyaction.Approve, notifications.PermissionRequestApproved, notifications.JoinRequestApproved},
	rejected: {historyaction.Reject, notifications.PermissionRequestRejected, notifications.JoinRequestRejected},
}
