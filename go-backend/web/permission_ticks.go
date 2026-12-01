// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"slices"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
)

// The permission and table ticks New user, a person's Permissions and Ask for permissions draw (redix-api #173, #184, #148).

// permissionTicks are a project's permissions in the order the app's ticks list them (Permission.inAProject): ReadProject first, every person
// holding it; never ApproveProjects, which is no project's.
var permissionTicks = []access.Permission{access.ReadProject, access.ManageUsers, access.ManageProject,
	access.ManageStructure, access.ManageSettings, access.AddSupplier, access.ChargeAnyAccount, access.RecordEntries, access.ManageAnyEntry,
	access.DeleteEntries, access.RemoveApprovedEntries, access.AttachFiles, access.ApproveEntries, access.MoveMoney, access.SeeReports,
	access.GenerateReports, access.SeeProjectHistory, access.ManageProjectFiles}

// permissionGroup is the word of the group a permission's tick opens, as the app's Permission.groupWordKey: the reports pair.
func permissionGroup(permission access.Permission) string {
	if permission == access.SeeReports || permission == access.GenerateReports {
		return "permissions.reportsGroup"
	}
	return ""
}

// opensGroup says whether permission's tick is the first of its group among those shown, so the group's heading goes above it.
func opensGroup(shown []access.Permission, permission access.Permission) bool {
	at := slices.Index(shown, permission)
	return permissionGroup(permission) != "" && (at == 0 || permissionGroup(shown[at-1]) != permissionGroup(permission))
}

// tickGroups ties an item's tick to its tables' as the app's TableTicks does: the item's tick sets every table of its, and a table's tick leaves
// the item's ticked when every table is, unticked when none is, and between otherwise. A constant of our own, holding no person's data.
const tickGroups = `const box = event.target, group = box.closest('.tick-item'); if (!group) return; ` +
	`const tables = [...group.querySelectorAll('input[data-table]')], item = group.querySelector('input[data-item]'); ` +
	`if (box === item) tables.forEach(table => { table.checked = item.checked }); ` +
	`const seen = tables.filter(table => table.checked).length; item.checked = seen === tables.length; item.indeterminate = seen > 0 && seen < tables.length`

// formTick is what a permission's tick does on a form, New user's and Ask for permissions': it is sent with the form, Read project always and
// fixed.
func formTick(permission access.Permission) templ.Attributes {
	return templ.Attributes{"name": "permission", "value": string(permission), "disabled": permission == access.ReadProject}
}

// seenOf is how many of item's tables are ticked.
func seenOf(item entries.OfferedItem, sees func(uuid.UUID) bool) int {
	seen := 0
	for _, table := range item.Tables {
		if sees(table.ID) {
			seen++
		}
	}
	return seen
}

// tableIDsOf lists the ids of item's tables, the ones its tick ticks.
func tableIDsOf(item entries.OfferedItem) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(item.Tables))
	for _, table := range item.Tables {
		ids = append(ids, table.ID)
	}
	return ids
}

// partialTicks shows an item's tick between ticked and not while only some of its tables are, as the app's TableTicks does: HTML holds that
// state only as a property, so it is set on every page htmx loads. A constant of our own, holding no person's data.
const partialTicks = `const loaded = event.target; [...loaded.querySelectorAll('input[data-partial]')].forEach(box => { box.indeterminate = true })`
