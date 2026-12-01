// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"context"
	"errors"
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/naming"
	"github.com/google/uuid"
)

// An item's tables, its subgroups: adding, ordering, renaming and deleting them, their percentages and the capital item's partners (redix-api #129,
// #106, #148).

// SetTablePercentages sets whether itemID's sheet calculates each table's percentage of the whole (AC-46.9): the rule both doors call, the app's
// route and the web's Categories and items (redix-api #174). NotFound for an item the project does not hold.
func SetTablePercentages(c changes.Change, itemID uuid.UUID, isOn bool) error {
	return changeItem(c, itemID, func(item *store.Item) { item.ShowsTablePercentages = isOn })
}

// CreateSubgroup adds the subgroup typed as name last among itemID's tables, as addSubgroup does: invalidName for a name not 1 to 100 letters,
// NotFound for an item the project does not hold, then the refusals of AddSubgroup. The rule both doors call, the app's route and the web's New
// subgroup (redix-api #174).
func CreateSubgroup(c changes.Change, itemID uuid.UUID, name string) (uuid.UUID, error) {
	named, ok := naming.Named(name)
	if !ok {
		return uuid.Nil, changes.Refuse(http.StatusBadRequest, naming.Invalid)
	}
	item, err := itemIn(c, itemID)
	if err != nil {
		return uuid.Nil, err
	}
	return AddSubgroup(c, item, named)
}

// AddSubgroup adds the subgroup named name last among the item's tables (UC-012, CategoriesEndpoints.AddSubgroupAsync): itemTakesNoPurchases
// (400) for an item that takes no purchases. The one way a subgroup is added, by hand or by a project file's load.
func AddSubgroup(c changes.Change, item store.Item, name string) (uuid.UUID, error) {
	if !ItemType(item.Type).takesPurchases() {
		return uuid.Nil, changes.Refuse(http.StatusBadRequest, itemTakesNoPurchases)
	}
	place, err := NextTablePlace(c.Ctx, c.Q, item.ID)
	if err != nil {
		return uuid.Nil, err
	}
	subgroup := store.Subgroup{ID: uuid.Must(uuid.NewV7()), ItemID: item.ID, Name: name, SortOrder: place}
	return subgroup.ID, change{c}.saveSubgroup(store.Subgroup{}, subgroup)
}

// NextTablePlace is the place after every table of the item, its subgroups, contracts and partners alike (ProjectStructure.NextTablePlaceAsync,
// AC-46.8): where a subgroup, a contract or a partner added to it goes.
func NextTablePlace(ctx context.Context, q *store.Queries, itemID uuid.UUID) (int64, error) {
	subgroups, err := q.SubgroupsOfItem(ctx, itemID)
	contracts, contractsErr := q.ContractsOfItem(ctx, itemID)
	partners, partnersErr := q.PartnersInItem(ctx, itemID)
	last := int64(-1)
	for _, subgroup := range subgroups {
		last = max(last, subgroup.SortOrder)
	}
	for _, contract := range contracts {
		last = max(last, contract.SortOrder)
	}
	for _, partner := range partners {
		last = max(last, partner.SortOrder)
	}
	return last + 1, errors.Join(err, contractsErr, partnersErr)
}

// CapitalItemOf is projectID's capital item, رأس المال, the one every partner's money goes into; uuid.Nil when it has none (findings row 361).
func CapitalItemOf(ctx context.Context, q *store.Queries, projectID uuid.UUID) (uuid.UUID, error) {
	items, err := q.ItemsOf(ctx, projectID)
	for _, item := range items {
		if item.Type == int64(Capital) {
			return item.ID, err
		}
	}
	return uuid.Nil, err
}

// ReorderTables puts all of itemID's tables - its subgroups, contracts and partners alike - in the order ids gives, the order of its sheet, as
// reorderTables does: the rule both doors call, the app's route and the web's Tables (redix-api #174). NotFound for an item the project does not
// hold; invalidOrder (400) for ids that are not exactly them.
func ReorderTables(c changes.Change, itemID uuid.UUID, order []uuid.UUID) error {
	one := change{c}
	item, err := itemIn(c, itemID)
	if err != nil {
		return err
	}
	var subgroups []store.Subgroup
	if ItemType(item.Type).hasSubgroupTables() {
		if subgroups, err = c.Q.SubgroupsOfItem(c.Ctx, item.ID); err != nil {
			return err
		}
	}
	contracts, err := c.Q.ContractsOfItem(c.Ctx, item.ID)
	if err != nil {
		return err
	}
	partners, err := one.keptPartnersIn(item.ID)
	if err != nil {
		return err
	}
	ids := append(append(idsOf(subgroups, func(row store.Subgroup) uuid.UUID { return row.ID }),
		idsOf(contracts, func(row store.Contract) uuid.UUID { return row.ID })...), idsOf(partners, func(row store.Partner) uuid.UUID { return row.ID })...)
	places, ok := inOrder(ids, order)
	if !ok {
		return changes.Refuse(http.StatusBadRequest, invalidOrder)
	}
	for _, before := range subgroups {
		after := before
		after.SortOrder = places[before.ID]
		if err := one.saveSubgroup(before, after); err != nil {
			return err
		}
	}
	for _, contract := range contracts {
		place := places[contract.ID]
		if err := one.Save("Contracts", contract.ID, false, map[string]any{"SortOrder": contract.SortOrder}, map[string]any{"SortOrder": place},
			func() error {
				return c.Q.SetContractPlace(c.Ctx, store.SetContractPlaceParams{ID: contract.ID, SortOrder: place})
			}); err != nil {
			return err
		}
	}
	for _, partner := range partners {
		place := places[partner.ID]
		if err := one.Save("Partners", partner.ID, false, map[string]any{"SortOrder": partner.SortOrder}, map[string]any{"SortOrder": place},
			func() error {
				return c.Q.SetPartnerPlace(c.Ctx, store.SetPartnerPlaceParams{ID: partner.ID, SortOrder: place})
			}); err != nil {
			return err
		}
	}
	return nil
}

// keptPartnersIn is the partners whose tables are in the item, those deleted aside (Partner.Kept).
func (c change) keptPartnersIn(itemID uuid.UUID) ([]store.Partner, error) {
	partners, err := c.Q.PartnersInItem(c.Ctx, itemID)
	var kept []store.Partner
	for _, partner := range partners {
		if !partner.IsDeleted {
			kept = append(kept, partner)
		}
	}
	return kept, err
}

// subgroupOf is subgroupID of itemID: changes.NotFound for either not the project's; generalSubgroup (409) for the item's general group, which
// is never renamed or removed, so an entry always has a subgroup (UC-012).
func subgroupOf(c changes.Change, itemID, subgroupID uuid.UUID) (store.Subgroup, error) {
	subgroups, err := c.Q.SubgroupsOfItem(c.Ctx, itemID)
	if err != nil {
		return store.Subgroup{}, err
	}
	for _, subgroup := range subgroups {
		if subgroup.ID != subgroupID {
			continue
		}
		if _, err := itemIn(c, itemID); err != nil {
			return subgroup, err
		}
		if subgroup.Name == generalName {
			return subgroup, changes.Refuse(http.StatusConflict, generalSubgroup)
		}
		return subgroup, nil
	}
	return store.Subgroup{}, changes.NotFound
}

// RenameSubgroup names subgroupID of itemID name, as renameSubgroup does: the rule both doors call, the app's route and the web's Tables
// (redix-api #174). invalidName for a name not 1 to 100 letters; NotFound for either not the project's; generalSubgroup (409) for the general
// group.
func RenameSubgroup(c changes.Change, itemID, subgroupID uuid.UUID, name string) error {
	named, ok := naming.Named(name)
	if !ok {
		return changes.Refuse(http.StatusBadRequest, naming.Invalid)
	}
	before, err := subgroupOf(c, itemID, subgroupID)
	if err != nil {
		return err
	}
	after := before
	after.Name = named
	return change{c}.saveSubgroup(before, after)
}

// DeleteSubgroup removes subgroupID of itemID while no entry uses it, as deleteSubgroup does: the rule both doors call, the app's route and the
// web's Tables (redix-api #174). NotFound for either not the project's; generalSubgroup or subgroupInUse (409).
func DeleteSubgroup(c changes.Change, itemID, subgroupID uuid.UUID) error {
	subgroup, err := subgroupOf(c, itemID, subgroupID)
	if err != nil {
		return err
	}
	if inUse, err := c.Q.SubgroupHasEntries(c.Ctx, subgroup.ID); err != nil || inUse {
		return errors.Join(err, conflictIf(inUse, subgroupInUse))
	}
	return change{c}.Remove("Subgroups", subgroup.ID, subgroupFields(subgroup), func() error { return c.Q.RemoveSubgroup(c.Ctx, subgroup.ID) })
}

// generalName is the name of an item's general group, the one an entry falls in when it names no other (Subgroup.GeneralName).
const generalName = ""
