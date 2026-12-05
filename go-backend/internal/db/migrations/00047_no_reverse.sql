-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- Nothing is reversed any more (D3): an entry the .NET API reversed reads as the approval it stands for (D5), so its History line says Approve
-- and the Reverse action goes (findings row 437, the owner, 5 Dec 2026). The append-only guard (AC-21.1) is lifted for this one change and put
-- back as it was.
DROP TRIGGER history_is_append_only_update;
UPDATE history SET action = 'Approve' WHERE action = 'Reverse';
-- +goose StatementBegin
CREATE TRIGGER history_is_append_only_update BEFORE UPDATE ON history
BEGIN
    SELECT RAISE(ABORT, 'The History table is append-only: its rows are never changed or deleted (AC-21.1).');
END;
-- +goose StatementEnd
DELETE FROM lk_history_action WHERE name = 'Reverse';

-- +goose Down
SELECT 1;
