-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- name: ManagersOf :many
-- Who manages the users of a project.
SELECT user_id FROM project_permissions WHERE project_id = ? AND permission = 'ManageUsers' ORDER BY id;

-- name: AddNotification :exec
INSERT INTO notifications (id, user_id, project_id, kind, at, is_read) VALUES (?, ?, ?, ?, ?, ?);

-- name: NotificationsOf :many
-- What a person was told, newest first, only about the projects they still hold anything in, at most take (NotificationsEndpoints.List); and a
-- rejected request to join a project, which names no project, the person having never been let in (redix-api #202 G6).
SELECT notifications.id, notifications.kind, notifications.project_id,
    CAST(CASE WHEN notifications.kind = (SELECT id FROM lk_notification_kind WHERE name = 'JoinRequestRejected') THEN '' ELSE projects.name END AS TEXT) AS project_name,
    COALESCE(notification_entries.entry_id, '') AS entry_id, notifications.at, notifications.is_read
FROM notifications JOIN projects ON projects.id = notifications.project_id
    LEFT JOIN notification_entries ON notification_entries.notification_id = notifications.id
WHERE notifications.user_id = sqlc.arg(user_id)
    AND (notifications.kind = (SELECT id FROM lk_notification_kind WHERE name = 'JoinRequestRejected')
        OR EXISTS (SELECT 1 FROM project_permissions WHERE project_permissions.user_id = sqlc.arg(user_id) AND project_permissions.project_id = notifications.project_id))
ORDER BY notifications.at DESC, notifications.id DESC LIMIT sqlc.arg(take);

-- name: MarkRead :execrows
UPDATE notifications SET is_read = 1 WHERE id = sqlc.arg(id) AND user_id = sqlc.arg(user_id);
