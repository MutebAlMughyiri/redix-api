-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- Each person's access changes: how many times what they may do has changed, counted by the database itself on every row of the tables their
-- access is read from, whichever code writes it, a cascade included. The server keeps a person's access while the count stands where it stood
-- when the access was read, so a write that changes what nobody may do reads nobody's access again, and one that does reads again only the
-- access of the people its rows name (the owner, 30 Dec 2026, redix-api #120 D1, R6, #232).
ALTER TABLE users ADD COLUMN access_changes INTEGER NOT NULL DEFAULT 0;

-- +goose StatementBegin
CREATE TRIGGER system_permissions_change_access_insert AFTER INSERT ON system_permissions
BEGIN
    UPDATE users SET access_changes = access_changes + 1 WHERE id = NEW.user_id;
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER system_permissions_change_access_update AFTER UPDATE ON system_permissions
BEGIN
    UPDATE users SET access_changes = access_changes + 1 WHERE id IN (OLD.user_id, NEW.user_id);
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER system_permissions_change_access_delete AFTER DELETE ON system_permissions
BEGIN
    UPDATE users SET access_changes = access_changes + 1 WHERE id = OLD.user_id;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER project_permissions_change_access_insert AFTER INSERT ON project_permissions
BEGIN
    UPDATE users SET access_changes = access_changes + 1 WHERE id = NEW.user_id;
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER project_permissions_change_access_update AFTER UPDATE ON project_permissions
BEGIN
    UPDATE users SET access_changes = access_changes + 1 WHERE id IN (OLD.user_id, NEW.user_id);
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER project_permissions_change_access_delete AFTER DELETE ON project_permissions
BEGIN
    UPDATE users SET access_changes = access_changes + 1 WHERE id = OLD.user_id;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER inactive_members_change_access_insert AFTER INSERT ON inactive_members
BEGIN
    UPDATE users SET access_changes = access_changes + 1 WHERE id = NEW.user_id;
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER inactive_members_change_access_update AFTER UPDATE ON inactive_members
BEGIN
    UPDATE users SET access_changes = access_changes + 1 WHERE id IN (OLD.user_id, NEW.user_id);
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER inactive_members_change_access_delete AFTER DELETE ON inactive_members
BEGIN
    UPDATE users SET access_changes = access_changes + 1 WHERE id = OLD.user_id;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER unticked_tables_change_access_insert AFTER INSERT ON unticked_tables
BEGIN
    UPDATE users SET access_changes = access_changes + 1 WHERE id = NEW.user_id;
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER unticked_tables_change_access_update AFTER UPDATE ON unticked_tables
BEGIN
    UPDATE users SET access_changes = access_changes + 1 WHERE id IN (OLD.user_id, NEW.user_id);
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER unticked_tables_change_access_delete AFTER DELETE ON unticked_tables
BEGIN
    UPDATE users SET access_changes = access_changes + 1 WHERE id = OLD.user_id;
END;
-- +goose StatementEnd

-- A project's status decides whether its members' permissions count at all (BR-34), so a change of it is a change to what each of them may do.
-- +goose StatementBegin
CREATE TRIGGER projects_status_change_access_update AFTER UPDATE OF status ON projects WHEN NEW.status <> OLD.status
BEGIN
    UPDATE users SET access_changes = access_changes + 1 WHERE id IN (SELECT user_id FROM project_permissions WHERE project_id = NEW.id);
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER projects_status_change_access_update;
DROP TRIGGER unticked_tables_change_access_delete;
DROP TRIGGER unticked_tables_change_access_update;
DROP TRIGGER unticked_tables_change_access_insert;
DROP TRIGGER inactive_members_change_access_delete;
DROP TRIGGER inactive_members_change_access_update;
DROP TRIGGER inactive_members_change_access_insert;
DROP TRIGGER project_permissions_change_access_delete;
DROP TRIGGER project_permissions_change_access_update;
DROP TRIGGER project_permissions_change_access_insert;
DROP TRIGGER system_permissions_change_access_delete;
DROP TRIGGER system_permissions_change_access_update;
DROP TRIGGER system_permissions_change_access_insert;
ALTER TABLE users DROP COLUMN access_changes;
