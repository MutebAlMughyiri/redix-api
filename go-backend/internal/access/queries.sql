-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- name: HeldEverywhere :many
-- What a person holds across the system.
SELECT permission FROM system_permissions WHERE user_id = sqlc.arg(user_id);

-- name: HeldInProjects :many
-- What a person holds in each project that is approved (Active or Finished, BR-34) and that they are not inactive in (#126 D1).
SELECT project_permissions.project_id, project_permissions.permission
FROM project_permissions JOIN projects ON projects.id = project_permissions.project_id
WHERE project_permissions.user_id = sqlc.arg(user_id) AND projects.status IN (SELECT id FROM lk_project_status WHERE name IN ('Active', 'Finished'))
  AND NOT EXISTS (SELECT 1 FROM inactive_members WHERE inactive_members.project_id = project_permissions.project_id AND inactive_members.user_id = project_permissions.user_id);

-- name: NumberOfRowsWhileOpen :one
-- The session's person's number of rows (redix-api #235 R9) while its device is still open, none once it is revoked, so a revoked device is
-- refused at its next request, not when its token expires.
SELECT users.number_of_rows FROM devices JOIN users ON users.id = devices.user_id
WHERE devices.id = sqlc.arg(device_id) AND devices.user_id = sqlc.arg(user_id) AND devices.is_revoked = 0;

-- name: ProjectIsFinished :one
-- Whether a project is finished, and so read-only (AC-04.1).
SELECT EXISTS (SELECT 1 FROM projects WHERE projects.id = sqlc.arg(project_id)
    AND projects.status = (SELECT lk_project_status.id FROM lk_project_status WHERE lk_project_status.name = 'Finished')) AS is_finished;

-- name: UnseenTables :many
-- The tables a person does not see, in each project: the tables unticked for them, as unseen_tables rules it
-- (#106, #184 D2, D3).
SELECT project_id, table_id FROM unseen_tables WHERE user_id = sqlc.arg(user_id);

-- name: AccessChangesOf :one
-- How many times what a person may do has changed, as the triggers of migration 00123 count it: their kept access stands while the count does
-- (#120 D1, R6). Every table HeldEverywhere, HeldInProjects and UnseenTables read has those triggers, the lookup lk_project_status aside, and a
-- table they come to read gets its own in the same change.
SELECT access_changes FROM users WHERE id = sqlc.arg(user_id);
