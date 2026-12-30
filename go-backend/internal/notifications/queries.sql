-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- name: AddNotification :execrows
-- Tells a person of their project, unless they hold nothing in it or are inactive there, who are told nothing of it (UC-007 R5, the owner,
-- 28 Dec 2026), but for a kind told outside a project, Kind.IsForOutsiders; and a kind told once until read, Kind.IsOnceUntilRead, not
-- while one of it waits unread for them in the project.
INSERT INTO notifications (id, user_id, project_id, kind, at, is_read)
SELECT sqlc.arg(id), sqlc.arg(user_id), sqlc.arg(project_id), sqlc.arg(kind), sqlc.arg(at), 0
WHERE (CAST(sqlc.arg(for_outsiders) AS BOOLEAN)
    OR (EXISTS (SELECT 1 FROM project_permissions WHERE project_permissions.user_id = sqlc.arg(user_id) AND project_permissions.project_id = sqlc.arg(project_id))
        AND NOT EXISTS (SELECT 1 FROM inactive_members WHERE inactive_members.user_id = sqlc.arg(user_id) AND inactive_members.project_id = sqlc.arg(project_id))))
    AND NOT (CAST(sqlc.arg(once_until_read) AS BOOLEAN) AND EXISTS (SELECT 1 FROM notifications AS unread WHERE unread.user_id = sqlc.arg(user_id)
        AND unread.project_id = sqlc.arg(project_id) AND unread.kind = sqlc.arg(kind) AND unread.is_read = 0));

-- name: AddNotificationRequest :exec
-- Names the request a notice waits on, a permission request or a request to join, which SettleNotices reads (UC-036).
INSERT INTO notification_requests (notification_id, request_id) VALUES (?, ?);

-- name: SettleNotices :exec
-- Reads every notice of a kind waiting on one thing, for everyone told of it, once it is decided or withdrawn: an entry, a request or a
-- project, by its id (UC-036, the owner, 28 Dec 2026). The notices are found through that id; the + keeps SQLite from reading every notice of the
-- kind, of every project, for each entry decided instead (redix-api #232: 10,000 entries imported among 5,600 notices, 12 s to 4 s).
UPDATE notifications SET is_read = 1
WHERE notifications.id IN (SELECT notification_id FROM notification_entries WHERE entry_id = sqlc.arg(about)
    UNION ALL SELECT notification_id FROM notification_requests WHERE request_id = sqlc.arg(about)
    UNION ALL SELECT own.id FROM notifications AS own WHERE own.project_id = sqlc.arg(about))
    AND +notifications.kind = sqlc.arg(kind) AND notifications.is_read = 0;

-- name: NotificationsOf :many
-- What a person was told, newest first, only about the projects they still hold anything in, take of it after the notification at (at, id),
-- from the newest when id is empty (redix-api #235 D5); and the kinds told outside a project, Kind.IsForOutsiders: a rejected request to
-- join, whose project's name Kind.ProjectNameOf leaves out (redix-api #202 G6), and a project registered, told to the admins (UC-066).
SELECT notifications.id, notifications.kind, notifications.project_id, projects.name AS project_name,
    COALESCE(notification_entries.entry_id, '') AS entry_id, CAST(COALESCE(entries.number, 0) AS INTEGER) AS entry_number, notifications.at,
    notifications.is_read
FROM notifications JOIN projects ON projects.id = notifications.project_id
    LEFT JOIN notification_entries ON notification_entries.notification_id = notifications.id
    LEFT JOIN entries ON entries.id = notification_entries.entry_id
WHERE notifications.user_id = sqlc.arg(user_id)
    AND (CAST(sqlc.arg(id) AS TEXT) = '' OR (notifications.at, notifications.id) < (sqlc.arg(at), CAST(sqlc.arg(id) AS TEXT)))
    AND (notifications.kind IN (SELECT value FROM json_each(sqlc.arg(outsiders)))
        OR EXISTS (SELECT 1 FROM project_permissions WHERE project_permissions.user_id = sqlc.arg(user_id) AND project_permissions.project_id = notifications.project_id))
ORDER BY notifications.at DESC, notifications.id DESC LIMIT sqlc.arg(take);

-- name: ServerHoldersOf :many
-- Who holds a permission across the server, the admins (UC-066).
SELECT user_id FROM system_permissions WHERE permission = ? ORDER BY id;

-- name: MarkRead :execrows
UPDATE notifications SET is_read = 1 WHERE id = sqlc.arg(id) AND user_id = sqlc.arg(user_id);

-- name: NewestNotification :one
-- The newest notification: where the courier starts, so a restart sends nothing told before it, and how far each pass reads, so its email and
-- its pushes read the same rows (redix-api #124 G4, #53 D2).
SELECT id FROM notifications ORDER BY id DESC LIMIT 1;

-- name: TelegramAfter :many
-- The notifications told after the one named, up to the other, oldest first, whose person has a linked Telegram chat, with the chat, the language
-- they last signed in with and the project's name (redix-api #219 R5, R8).
SELECT notifications.id AS notification_id, notifications.kind, projects.name AS project_name, users.telegram_chat, users.language
FROM notifications JOIN users ON users.id = notifications.user_id JOIN projects ON projects.id = notifications.project_id
WHERE notifications.id > sqlc.arg(after) AND notifications.id <= sqlc.arg(up_to) AND users.telegram_chat <> 0
ORDER BY notifications.id;

-- name: EmailsAfter :many
-- The notifications told after the one named, up to the other, oldest first, with what their person's email needs: the address, whether a code or Google ever
-- reached it, the language they last signed in with, and their choice for the kind, 2 where they never chose (redix-api #124 D7, R10).
SELECT notifications.id AS notification_id, notifications.kind, projects.name AS project_name, users.email, users.language, users.email_is_proven,
    CAST(COALESCE((SELECT email_choices.by_email FROM email_choices WHERE email_choices.user_id = users.id AND email_choices.kind = notifications.kind), 2) AS INTEGER) AS chosen,
    CAST(COALESCE(entries.number, 0) AS INTEGER) AS entry_number
FROM notifications JOIN users ON users.id = notifications.user_id JOIN projects ON projects.id = notifications.project_id
    LEFT JOIN notification_entries ON notification_entries.notification_id = notifications.id
    LEFT JOIN entries ON entries.id = notification_entries.entry_id
WHERE notifications.id > sqlc.arg(after) AND notifications.id <= sqlc.arg(up_to) AND users.email <> ''
ORDER BY notifications.id;

-- name: PushesAfter :many
-- The notifications told after the one named, up to the other, oldest first, once for each phone of their person signed in now, its device not
-- revoked and its session not expired (redix-api #53 R11): the bell row as GET /notifications answers it, and the phone's service, token and
-- language (D5, D6).
SELECT notifications.id, notifications.kind, notifications.project_id, projects.name AS project_name,
    COALESCE(notification_entries.entry_id, '') AS entry_id, CAST(COALESCE(entries.number, 0) AS INTEGER) AS entry_number, notifications.at,
    push_tokens.service, push_tokens.token, push_tokens.language
FROM notifications JOIN projects ON projects.id = notifications.project_id
    JOIN devices ON devices.user_id = notifications.user_id AND devices.is_revoked = 0 AND devices.refresh_expires_at > sqlc.arg(now)
    JOIN push_tokens ON push_tokens.device_id = devices.id
    LEFT JOIN notification_entries ON notification_entries.notification_id = notifications.id
    LEFT JOIN entries ON entries.id = notification_entries.entry_id
WHERE notifications.id > sqlc.arg(after) AND notifications.id <= sqlc.arg(up_to)
ORDER BY notifications.id;

-- name: ForgetPushToken :exec
-- Forgets a token its service says is gone, the app removed or its data cleared (redix-api #53 R6).
DELETE FROM push_tokens WHERE token = ?;

-- name: NotificationOf :one
-- One of what a person was told, as NotificationsOf lists it, about a project they still hold anything in or of a kind told outside a project:
-- the notification a link or a row opens (redix-api #235 D5).
SELECT notifications.id, notifications.kind, notifications.project_id, projects.name AS project_name,
    COALESCE(notification_entries.entry_id, '') AS entry_id, CAST(COALESCE(entries.number, 0) AS INTEGER) AS entry_number, notifications.at,
    notifications.is_read
FROM notifications JOIN projects ON projects.id = notifications.project_id
    LEFT JOIN notification_entries ON notification_entries.notification_id = notifications.id
    LEFT JOIN entries ON entries.id = notification_entries.entry_id
WHERE notifications.id = sqlc.arg(id) AND notifications.user_id = sqlc.arg(user_id)
    AND (notifications.kind IN (SELECT value FROM json_each(sqlc.arg(outsiders)))
        OR EXISTS (SELECT 1 FROM project_permissions WHERE project_permissions.user_id = sqlc.arg(user_id) AND project_permissions.project_id = notifications.project_id));

-- name: NotificationAt :one
-- When the notification id, one of user_id's, was told: where the page after it begins (redix-api #235 D5).
SELECT at FROM notifications WHERE id = sqlc.arg(id) AND user_id = sqlc.arg(user_id);

-- name: UnreadNotifications :one
-- How many of what a person was told they have not seen, about the projects they still hold anything in and the kinds told outside a project,
-- as NotificationsOf lists them: the bell's count (redix-api #235 D7).
SELECT count(*) FROM notifications
WHERE notifications.user_id = sqlc.arg(user_id) AND notifications.is_read = 0
    AND (notifications.kind IN (SELECT value FROM json_each(sqlc.arg(outsiders)))
        OR EXISTS (SELECT 1 FROM project_permissions WHERE project_permissions.user_id = sqlc.arg(user_id) AND project_permissions.project_id = notifications.project_id));
