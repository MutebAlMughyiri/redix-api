-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- The project history reads what a request a page begins or ends inside wrote, its tables and whether it added a record of each, from this
-- index alone rather than from its lines: a project file's load writes thousands (UC-069 R2, #87, redix-api #232 point 7).
CREATE INDEX ix_history_project_id_trace_id ON history (project_id, trace_id, at, user_id, table_name, action);

-- +goose Down
DROP INDEX ix_history_project_id_trace_id;
