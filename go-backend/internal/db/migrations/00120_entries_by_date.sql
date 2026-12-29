-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- A project's approved entries by their date, as the reports read them: in their order with no sort, and a period's from its first day, not from
-- the project's every entry (redix-api #232, the review of the queries a plan read whole or sorted, 29 Dec 2026).
CREATE INDEX ix_entries_project_id_status_entry_date_number ON entries (project_id, status, entry_date, number);

-- +goose Down
DROP INDEX ix_entries_project_id_status_entry_date_number;
