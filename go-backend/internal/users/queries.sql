-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- name: ProjectsOfUser :many
-- Every project a user is in, as the users routes show it.
SELECT * FROM user_projects WHERE user_id = sqlc.arg(user_id) ORDER BY project_name COLLATE names;

-- name: UsersOfProject :many
-- Every user in a project, each with this project only.
SELECT * FROM user_projects WHERE project_id = sqlc.arg(project_id);

-- name: ProjectOfUser :many
SELECT * FROM user_projects WHERE project_id = sqlc.arg(project_id) AND user_id = sqlc.arg(user_id);


-- name: UsersInProject :many
-- The people in a project, the inactive last, by name (D7).
SELECT users.* FROM users JOIN user_projects ON user_projects.user_id = users.id
WHERE user_projects.project_id = sqlc.arg(project_id)
ORDER BY user_projects.is_inactive, users.display_name COLLATE names;

-- name: LastSeenOf :one
-- When a person was last seen, on any device: their latest sign-in or renewal (redix-api #182).
SELECT last_seen_at FROM devices WHERE user_id = sqlc.arg(user_id) ORDER BY last_seen_at DESC LIMIT 1;

-- name: LastSeenInProject :many
-- When each person in a project was last seen, on any device: their latest device's last sight (redix-api #182); none for whoever never signed in.
SELECT devices.user_id, devices.last_seen_at FROM devices JOIN user_projects ON user_projects.user_id = devices.user_id
WHERE user_projects.project_id = sqlc.arg(project_id)
    AND devices.last_seen_at = (SELECT MAX(latest.last_seen_at) FROM devices AS latest WHERE latest.user_id = devices.user_id);

-- name: Members :many
-- The active people in a project, by name (D7).
SELECT users.id, users.display_name FROM users
WHERE EXISTS (SELECT 1 FROM project_permissions WHERE project_permissions.project_id = sqlc.arg(project_id) AND project_permissions.user_id = users.id)
  AND NOT EXISTS (SELECT 1 FROM inactive_members WHERE inactive_members.project_id = sqlc.arg(project_id) AND inactive_members.user_id = users.id)
ORDER BY users.display_name COLLATE names;

-- name: IsAdmin :one
SELECT EXISTS (SELECT 1 FROM system_permissions WHERE user_id = sqlc.arg(user_id)) AS is_admin;

-- name: ProjectIDsOfUser :many
SELECT DISTINCT project_id FROM project_permissions WHERE user_id = sqlc.arg(user_id);


-- name: SetDetails :exec
-- A new mobile ends the Telegram link the old one made, so its codes never reach the old number's Telegram (redix-api #215 R16).
UPDATE users SET display_name = sqlc.arg(display_name), mobile = sqlc.arg(mobile),
    telegram_chat = CASE WHEN mobile = sqlc.arg(mobile) THEN telegram_chat ELSE 0 END
WHERE id = sqlc.arg(id);

-- name: SetNumberOfRows :exec
-- The person's number of rows, how many rows each of their lists reads at a time (redix-api #235 R9).
UPDATE users SET number_of_rows = sqlc.arg(number_of_rows) WHERE id = sqlc.arg(id);


-- name: PermissionsOf :many
SELECT * FROM project_permissions WHERE project_id = sqlc.arg(project_id) AND user_id = sqlc.arg(user_id);

-- name: AddPermission :exec
INSERT INTO project_permissions (id, project_id, user_id, permission) VALUES (?, ?, ?, ?);

-- name: RemovePermission :exec
DELETE FROM project_permissions WHERE id = sqlc.arg(id);

-- name: OtherActiveManagers :one
-- How many others hold GrantPermissions in the project and are active in it (redix-api #208 D7).
SELECT count(*) FROM project_permissions
WHERE project_permissions.project_id = sqlc.arg(project_id) AND project_permissions.permission = 'GrantPermissions' AND project_permissions.user_id <> sqlc.arg(user_id)
  AND NOT EXISTS (SELECT 1 FROM inactive_members WHERE inactive_members.project_id = project_permissions.project_id AND inactive_members.user_id = project_permissions.user_id);

-- name: RoleNameOf :many
SELECT * FROM project_role_names WHERE project_id = sqlc.arg(project_id) AND user_id = sqlc.arg(user_id);

-- name: AddRoleName :exec
INSERT INTO project_role_names (id, project_id, user_id, role_name) VALUES (?, ?, ?, ?);

-- name: SetRoleName :exec
UPDATE project_role_names SET role_name = sqlc.arg(role_name) WHERE id = sqlc.arg(id);

-- name: RemoveRoleName :exec
DELETE FROM project_role_names WHERE id = sqlc.arg(id);

-- name: InactiveOf :many
SELECT * FROM inactive_members WHERE project_id = sqlc.arg(project_id) AND user_id = sqlc.arg(user_id);

-- name: AddInactive :exec
INSERT INTO inactive_members (id, project_id, user_id) VALUES (?, ?, ?);

-- name: RemoveInactive :exec
DELETE FROM inactive_members WHERE id = sqlc.arg(id);

-- name: AddPermissionRequest :exec
INSERT INTO permission_requests (id, project_id, user_id, gives, takes, reason, asked_at, status, rejection_reason)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: WaitingPermissionRequestOf :many
SELECT * FROM permission_requests WHERE project_id = sqlc.arg(project_id) AND user_id = sqlc.arg(user_id) AND status = sqlc.arg(waiting);

-- name: LatestPermissionRequestOf :many
SELECT * FROM permission_requests WHERE project_id = ? AND user_id = ? ORDER BY asked_at DESC LIMIT 1;

-- name: RemovePermissionRequest :exec
DELETE FROM permission_requests WHERE id = ?;

-- name: WaitingPermissionRequests :many
SELECT sqlc.embed(permission_requests), users.display_name
FROM permission_requests JOIN users ON users.id = permission_requests.user_id
WHERE permission_requests.project_id = sqlc.arg(project_id) AND permission_requests.status = sqlc.arg(waiting)
ORDER BY permission_requests.asked_at;

-- name: PermissionRequestWithID :one
SELECT * FROM permission_requests WHERE id = ?;

-- name: DecidePermissionRequest :exec
UPDATE permission_requests SET status = ?, rejection_reason = ? WHERE id = ?;

-- name: IsJoinable :one
-- Whether a project may be asked to join: it was approved, so it is active or finished (redix-api #202 R10).
SELECT EXISTS (SELECT 1 FROM projects WHERE projects.id = ?
    AND projects.status IN (SELECT lk_project_status.id FROM lk_project_status WHERE lk_project_status.name IN ('Active', 'Finished')));

-- name: AddJoinRequest :exec
INSERT INTO join_requests (id, project_id, user_id, asked_at, status, rejection_reason) VALUES (?, ?, ?, ?, ?, ?);

-- name: WaitingJoinRequestOf :many
SELECT * FROM join_requests WHERE project_id = sqlc.arg(project_id) AND user_id = sqlc.arg(user_id) AND status = sqlc.arg(waiting);

-- name: JoinRequestsOf :many
-- A person's join requests still to show them: the waiting and the rejected, newest first (redix-api #202 D4).
SELECT * FROM join_requests WHERE user_id = sqlc.arg(user_id) AND status IN (sqlc.arg(waiting), sqlc.arg(rejected)) ORDER BY asked_at DESC;

-- name: JoinRequestWithID :one
SELECT * FROM join_requests WHERE id = ?;

-- name: RemoveJoinRequest :exec
DELETE FROM join_requests WHERE id = ?;

-- name: WaitingJoinRequests :many
SELECT sqlc.embed(join_requests), users.display_name, users.email, users.mobile
FROM join_requests JOIN users ON users.id = join_requests.user_id
WHERE join_requests.project_id = sqlc.arg(project_id) AND join_requests.status = sqlc.arg(waiting)
ORDER BY join_requests.asked_at;

-- name: DecideJoinRequest :exec
UPDATE join_requests SET status = ?, rejection_reason = ? WHERE id = ?;

-- name: TablesInProject :many
-- Those of the tables named, a JSON list of ids, that are the project's.
SELECT item_tables.id FROM json_each(sqlc.arg(tables)) AS named JOIN item_tables ON item_tables.id = named.value
    JOIN items ON items.id = item_tables.item_id WHERE items.project_id = sqlc.arg(project_id);

-- name: UntickedTableOf :many
SELECT * FROM unticked_tables WHERE project_id = ? AND user_id = ? AND table_id = ?;

-- name: UntickTable :exec
INSERT INTO unticked_tables (id, project_id, user_id, table_id) VALUES (?, ?, ?, ?);

-- name: TickTable :exec
DELETE FROM unticked_tables WHERE id = ?;

-- name: EmailChoicesOf :many
-- The kinds a person changed from their default, and whether each is emailed (redix-api #124 D7).
SELECT kind, by_email FROM email_choices WHERE user_id = sqlc.arg(user_id);

-- name: ForgetEmailChoices :exec
DELETE FROM email_choices WHERE user_id = sqlc.arg(user_id);

-- name: AddEmailChoice :exec
INSERT INTO email_choices (user_id, kind, by_email) VALUES (?, ?, ?);
