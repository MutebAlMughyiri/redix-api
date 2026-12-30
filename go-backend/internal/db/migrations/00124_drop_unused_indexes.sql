-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- The eleven indexes no query reads, which every write of their rows kept up to date for nothing (the owner, 30 Dec 2026, redix-api #232): no
-- named query's plan uses one, and each points at a person or a lookup row, which no code deletes, so no delete checks its children through
-- one. A person's unread notice of a kind is found through their own notices, ix_notifications_user_id_at, instead of through every notice of
-- that kind.
DROP INDEX ix_entries_status;
DROP INDEX ix_entries_kind;
DROP INDEX ix_entries_movement;
DROP INDEX ix_entries_created_by_user_id;
DROP INDEX ix_entry_decisions_action;
DROP INDEX ix_entry_decisions_user_id;
DROP INDEX ix_history_user_id;
DROP INDEX ix_transfers_created_by_user_id;
DROP INDEX ix_suppliers_created_by_user_id;
DROP INDEX ix_suppliers_status;
DROP INDEX ix_notifications_kind;

-- +goose Down
CREATE INDEX ix_entries_status ON entries (status);
CREATE INDEX ix_entries_kind ON entries (kind);
CREATE INDEX ix_entries_movement ON entries (movement);
CREATE INDEX ix_entries_created_by_user_id ON entries (created_by_user_id);
CREATE INDEX ix_entry_decisions_action ON entry_decisions (action);
CREATE INDEX ix_entry_decisions_user_id ON entry_decisions (user_id);
CREATE INDEX ix_history_user_id ON history (user_id);
CREATE INDEX ix_transfers_created_by_user_id ON transfers (created_by_user_id);
CREATE INDEX ix_suppliers_created_by_user_id ON suppliers (created_by_user_id);
CREATE INDEX ix_suppliers_status ON suppliers (status);
CREATE INDEX ix_notifications_kind ON notifications (kind);
