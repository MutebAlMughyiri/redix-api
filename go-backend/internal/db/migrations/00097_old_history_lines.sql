-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- The History lines of Partners, removed on 3 Dec 2026 when a partner became a table of «رأس المال» (redix-api #193), and of the column sets and
-- lists with their columns and choices, which the project's columns replaced on 6 Dec 2026 (redix-api #196), are deleted: nothing they name is
-- kept any more, and Project History no longer reads them, nor the three words only they used (findings row 609, the standing rules "delete
-- unmatched old data" and "removed means no shim"). The append-only guard (AC-21.1) is lifted for this one change and put back as it was, as
-- 00076 did.
DROP TRIGGER history_is_append_only_delete;
DELETE FROM history WHERE table_name IN ('Partners', 'ColumnSets', 'SetColumns', 'Lists', 'ListChoices');
-- +goose StatementBegin
CREATE TRIGGER history_is_append_only_delete BEFORE DELETE ON history
BEGIN
    SELECT RAISE(ABORT, 'The History table is append-only: its rows are never changed or deleted (AC-21.1).');
END;
-- +goose StatementEnd
DELETE FROM translations WHERE translation_key_id IN (SELECT id FROM translation_keys WHERE key IN ('history.thing.columnSet', 'history.thing.list',
    'history.thing.listChoice'));
DELETE FROM translation_keys WHERE key IN ('history.thing.columnSet', 'history.thing.list', 'history.thing.listChoice');

-- +goose Down
SELECT 1;
