// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package shell

import (
	"maps"
	"slices"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
)

// The permission and table ticks New user, a person's Permissions and Ask for permissions draw (redix-api #173, #184, #148).

// PermissionTicks are a project's permissions in the order the ticks list them, group by group (access.Groups): ReadProject first, every person
// holding it; never a server-wide one (access.ServerWide), which is no project's.
var PermissionTicks = slices.Concat(groupPermissions()...)

// groupPermissions are the permissions of each of access.Groups.
func groupPermissions() [][]access.Permission {
	every := make([][]access.Permission, 0, len(access.Groups))
	for _, group := range access.Groups {
		every = append(every, group.Permissions)
	}
	return every
}

// ShownIn is the permissions of group that shown lists, in the group's order.
func ShownIn(group access.Group, shown []access.Permission) []access.Permission {
	return slices.DeleteFunc(slices.Clone(group.Permissions), func(permission access.Permission) bool { return !slices.Contains(shown, permission) })
}

// TickGroups ties an item's tick to its tables' as the app's TableTicks does: the item's tick sets every table of its, and a table's tick leaves
// the item's ticked when every table is, unticked when none is, and between otherwise. A constant of our own, holding no person's data.
const TickGroups = `const box = event.target, group = box.closest('.tick-item'); if (!group) return; ` +
	`const tables = [...group.querySelectorAll('input[data-table]')], item = group.querySelector('input[data-item]'); ` +
	`if (box === item) tables.forEach(table => { table.checked = item.checked }); ` +
	`const seen = tables.filter(table => table.checked).length; item.checked = seen === tables.length; item.indeterminate = seen > 0 && seen < tables.length`

// FormTick is what a permission's tick does on a form, New user's and Ask for permissions': it is sent with the form, Read project always and
// fixed.
func FormTick(permission access.Permission) templ.Attributes {
	return templ.Attributes{"name": "permission", "value": string(permission), "disabled": permission == access.ReadProject}
}

// HoldingTick is what a permission's tick does on New user and a join request's approval: FormTick, and any but the seven every member holds
// gray with its reason while p's caller may not grant permissions, as users.Ticks checks it (redix-api #208 R5).
func (p Page) HoldingTick(permission access.Permission) templ.Attributes {
	tick := FormTick(permission)
	if permission != access.ReadProject && permission.NeedsGranting() {
		maps.Copy(tick, Gray(p.Lacking(access.GrantPermissions)))
	}
	return tick
}

// HoldingTableTick is what a table's tick does on New user and a join request's approval: it is sent with the form while ticked, an item's
// ticking its tables (TickGroups), gray with its reason while p's caller may not tick tables (redix-api #208 R3).
func (p Page) HoldingTableTick(tableIDs []uuid.UUID, table bool) templ.Attributes {
	tick := templ.Attributes{"data-item": true}
	if table {
		tick = templ.Attributes{"name": "seen", "value": tableIDs[0].String(), "data-table": true}
	}
	maps.Copy(tick, Gray(p.Lacking(access.TickTables)))
	return tick
}

// SeenOf is how many of item's tables are ticked.
func SeenOf(item entries.OfferedItem, sees func(uuid.UUID) bool) int {
	seen := 0
	for _, table := range item.Tables {
		if sees(table.ID) {
			seen++
		}
	}
	return seen
}

// TableIDsOf lists the ids of item's tables, the ones its tick ticks.
func TableIDsOf(item entries.OfferedItem) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(item.Tables))
	for _, table := range item.Tables {
		ids = append(ids, table.ID)
	}
	return ids
}

// partialTicks shows an item's tick between ticked and not while only some of its tables are, as the app's TableTicks does: HTML holds that
// state only as a property, so it is set on every page htmx loads. A constant of our own, holding no person's data.
const partialTicks = `const loaded = event.target; [...loaded.querySelectorAll('input[data-partial]')].forEach(box => { box.indeterminate = true })`
