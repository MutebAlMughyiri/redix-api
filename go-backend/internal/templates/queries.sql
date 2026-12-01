-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- name: AddTemplateProject :exec
-- A template's hidden project (redix-api #111 D2): marked a template, so no list shows it, and active, so its maker may shape it.
INSERT INTO projects (id, name, start_date, status, rejection_reason, description, is_template, last_entry_number)
VALUES (sqlc.arg(id), sqlc.arg(name), '1900-01-01', 0, '', '', 1, 0);

-- name: AddTemplate :exec
INSERT INTO templates (project_id, owner_id, created_at) VALUES (sqlc.arg(project_id), sqlc.arg(owner_id), sqlc.arg(created_at));

-- name: TemplatesOwnedBy :many
-- The templates owner made, by name in Arabic dictionary order (redix-api #111 R2).
SELECT projects.id, projects.name FROM templates JOIN projects ON projects.id = templates.project_id
WHERE templates.owner_id = sqlc.arg(owner_id) ORDER BY projects.name COLLATE names, projects.id;

-- name: TemplateOwnersOf :many
-- Who made the template projectID; none for a project that is no one's template.
SELECT owner_id FROM templates WHERE project_id = sqlc.arg(project_id);

-- name: RenameTemplate :exec
UPDATE projects SET name = sqlc.arg(name) WHERE id = sqlc.arg(id) AND is_template = 1;

-- name: TemplateInUse :one
-- Whether a registration waiting for the admin starts from the template projectID (redix-api #111 D5): only a waiting one keeps its choice.
SELECT EXISTS (SELECT 1 FROM project_structure_sources WHERE structure_source_id = sqlc.arg(project_id));

-- name: DeleteTemplatePermissions :exec
DELETE FROM project_permissions WHERE project_id = sqlc.arg(project_id);

-- name: DeleteTemplateProject :exec
-- The template's hidden project, its templates row going with it (ON DELETE CASCADE).
DELETE FROM projects WHERE id = sqlc.arg(id) AND is_template = 1;
