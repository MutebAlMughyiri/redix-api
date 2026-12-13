// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"maps"
	"slices"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
)

// The permission and table ticks New user, a person's Permissions and Ask for permissions draw (redix-api #173, #184, #148).

// permissionTicks are a project's permissions in the order the ticks list them, group by group (access.Groups): ReadProject first, every person
// holding it; never a server-wide one (access.ServerWide), which is no project's.
var permissionTicks = slices.Concat(groupPermissions()...)

// groupPermissions are the permissions of each of access.Groups.
func groupPermissions() [][]access.Permission {
	every := make([][]access.Permission, 0, len(access.Groups))
	for _, group := range access.Groups {
		every = append(every, group.Permissions)
	}
	return every
}

// shownIn is the permissions of group that shown lists, in the group's order.
func shownIn(group access.Group, shown []access.Permission) []access.Permission {
	return slices.DeleteFunc(slices.Clone(group.Permissions), func(permission access.Permission) bool { return !slices.Contains(shown, permission) })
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

// holdingTick is what a permission's tick does on New user and a join request's approval: formTick, and any but the seven every member holds
// gray with its reason while p's caller may not grant permissions, as users.Ticks checks it (redix-api #208 R5).
func (p page) holdingTick(permission access.Permission) templ.Attributes {
	tick := formTick(permission)
	if permission != access.ReadProject && !slices.Contains(access.EveryMember, permission) {
		maps.Copy(tick, gray(p.lacking(access.GrantPermissions)))
	}
	return tick
}

// holdingTableTick is what a table's tick does on New user and a join request's approval: it is sent with the form while ticked, an item's
// ticking its tables (tickGroups), gray with its reason while p's caller may not tick tables (redix-api #208 R3).
func (p page) holdingTableTick(tableIDs []uuid.UUID, table bool) templ.Attributes {
	tick := templ.Attributes{"data-item": true}
	if table {
		tick = templ.Attributes{"name": "seen", "value": tableIDs[0].String(), "data-table": true}
	}
	maps.Copy(tick, gray(p.lacking(access.TickTables)))
	return tick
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
