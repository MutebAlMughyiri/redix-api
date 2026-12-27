-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- History names ticking and unticking a permission, a person's inactive mark and a table Give and Take, as the screen's «منح» and «سحب» read,
-- rather than AssignProject and RemoveProject, which read an untick as someone taken out of the project (the owner, 27 Dec 2026: "Rename to
-- Give / Take", findings row 625). The two names are added, every line holding an old one is rewritten to its new one, and the old names go.
-- The append-only guard (AC-21.1) is lifted for this one change and put back as it was, as 00076 did.
INSERT INTO lk_history_action (id, name) VALUES (29, 'Give'), (30, 'Take');
DROP TRIGGER history_is_append_only_update;
UPDATE history SET action = CASE action WHEN 'AssignProject' THEN 'Give' ELSE 'Take' END WHERE action IN ('AssignProject', 'RemoveProject');
-- +goose StatementBegin
CREATE TRIGGER history_is_append_only_update BEFORE UPDATE ON history
BEGIN
    SELECT RAISE(ABORT, 'The History table is append-only: its rows are never changed or deleted (AC-21.1).');
END;
-- +goose StatementEnd
DELETE FROM lk_history_action WHERE name IN ('AssignProject', 'RemoveProject');

-- +goose Down
SELECT 1;
