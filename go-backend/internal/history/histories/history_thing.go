// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package histories

import (
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// HistoryThing is what a line of the project history says it was done to (D5).
type HistoryThing int64

// The things, in the order the API names them.
const (
	ThingEntry HistoryThing = iota
	ThingFile
	ThingAccount
	ThingCustody
	ThingTransfer
	ThingReconciliation
	ThingPaymentMethod
	ThingSupplier
	ThingContract
	ThingContractDocument
	ThingCategory
	ThingItem
	ThingTable
	ThingColumn
	ThingColumnChoice
	ThingProject
	ThingProjectLocation
	ThingUnit
	ThingTimeZone
	ThingDocument
	ThingPeriodicReport
	ThingPermission
	ThingPerson
	ThingRoleName
	ThingPermissionRequest
	ThingTableSight
	ThingJoinRequest
)

var thingNames = web.Enum{"entry", "file", "account", "custody", "transfer", "reconciliation", "paymentMethod", "supplier", "contract", "contractDocument", "category", "item", "table", "column", "columnChoice", "project", "projectLocation", "unit", "timeZone", "document", "periodicReport", "permission", "person", "roleName", "permissionRequest", "tableSight", "joinRequest"}

// MarshalJSON writes the thing by its name.
func (v HistoryThing) MarshalJSON() ([]byte, error) { return thingNames.Write(int64(v)) }

// Name is the thing by its name, as the API writes it and the web's words key it: "entry".
func (v HistoryThing) Name() string { return thingNames[v] }
