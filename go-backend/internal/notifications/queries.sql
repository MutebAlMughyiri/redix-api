-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- name: AddNotification :exec
INSERT INTO notifications (id, user_id, project_id, kind, at, is_read) VALUES (?, ?, ?, ?, ?, ?);

-- name: NotificationsOf :many
-- What a person was told, newest first, only about the projects they still hold anything in, at most take (NotificationsEndpoints.List); and a
-- rejected request to join a project, which names no project, the person having never been let in (redix-api #202 G6).
SELECT notifications.id, notifications.kind, notifications.project_id,
    CAST(CASE WHEN notifications.kind = (SELECT id FROM lk_notification_kind WHERE name = 'JoinRequestRejected') THEN '' ELSE projects.name END AS TEXT) AS project_name,
    COALESCE(notification_entries.entry_id, '') AS entry_id, CAST(COALESCE(notification_days.day, '') AS TEXT) AS day, notifications.at, notifications.is_read
FROM notifications JOIN projects ON projects.id = notifications.project_id
    LEFT JOIN notification_entries ON notification_entries.notification_id = notifications.id
    LEFT JOIN notification_days ON notification_days.notification_id = notifications.id
WHERE notifications.user_id = sqlc.arg(user_id)
    AND (notifications.kind = (SELECT id FROM lk_notification_kind WHERE name = 'JoinRequestRejected')
        OR EXISTS (SELECT 1 FROM project_permissions WHERE project_permissions.user_id = sqlc.arg(user_id) AND project_permissions.project_id = notifications.project_id))
ORDER BY notifications.at DESC, notifications.id DESC LIMIT sqlc.arg(take);

-- name: MarkRead :execrows
UPDATE notifications SET is_read = 1 WHERE id = sqlc.arg(id) AND user_id = sqlc.arg(user_id);

-- name: AddNotificationDay :exec
-- The day a day's notice is about, as notification_entries keeps the entry another kind is about (redix-api #121 D7).
INSERT INTO notification_days (notification_id, day) VALUES (?, ?);

-- name: DailyNoticesDue :many
-- Who is told of a project's day at minute in zone: everyone active in a project of that zone, a project that chose none being in default_zone,
-- whose notice is on at that minute, each person and project once (redix-api #121 D4, D6, G3).
SELECT DISTINCT project_permissions.user_id, project_permissions.project_id
FROM project_permissions JOIN users ON users.id = project_permissions.user_id
WHERE users.daily_notice_is_on = 1 AND users.daily_notice_minute = sqlc.arg(minute)
    AND COALESCE((SELECT time_zone FROM project_time_zones WHERE project_time_zones.project_id = project_permissions.project_id), sqlc.arg(default_zone)) = sqlc.arg(time_zone)
    AND NOT EXISTS (SELECT 1 FROM inactive_members
        WHERE inactive_members.project_id = project_permissions.project_id AND inactive_members.user_id = project_permissions.user_id);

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
-- reached it, the language they last signed in with, and their choice for the kind, 2 where they never chose (redix-api #124 D7, R10). A rejected
-- request to join names no project, as the bell shows it (redix-api #202 G6).
SELECT notifications.id AS notification_id, notifications.kind,
    CAST(CASE WHEN notifications.kind = (SELECT id FROM lk_notification_kind WHERE name = 'JoinRequestRejected') THEN '' ELSE projects.name END AS TEXT) AS project_name,
    users.email, users.language, users.email_is_proven,
    CAST(COALESCE((SELECT email_choices.by_email FROM email_choices WHERE email_choices.user_id = users.id AND email_choices.kind = notifications.kind), 2) AS INTEGER) AS chosen
FROM notifications JOIN users ON users.id = notifications.user_id JOIN projects ON projects.id = notifications.project_id
WHERE notifications.id > sqlc.arg(after) AND notifications.id <= sqlc.arg(up_to) AND users.email <> ''
ORDER BY notifications.id;

-- name: PushesAfter :many
-- The notifications told after the one named, up to the other, oldest first, once for each phone of their person signed in now, its device not
-- revoked and its session not expired (redix-api #53 R11): the bell row as GET /notifications answers it, and the phone's service, token and
-- language (D5, D6).
SELECT notifications.id, notifications.kind, notifications.project_id,
    CAST(CASE WHEN notifications.kind = (SELECT id FROM lk_notification_kind WHERE name = 'JoinRequestRejected') THEN '' ELSE projects.name END AS TEXT) AS project_name,
    COALESCE(notification_entries.entry_id, '') AS entry_id, CAST(COALESCE(notification_days.day, '') AS TEXT) AS day, notifications.at,
    push_tokens.service, push_tokens.token, push_tokens.language
FROM notifications JOIN projects ON projects.id = notifications.project_id
    JOIN devices ON devices.user_id = notifications.user_id AND devices.is_revoked = 0 AND devices.refresh_expires_at > sqlc.arg(now)
    JOIN push_tokens ON push_tokens.device_id = devices.id
    LEFT JOIN notification_entries ON notification_entries.notification_id = notifications.id
    LEFT JOIN notification_days ON notification_days.notification_id = notifications.id
WHERE notifications.id > sqlc.arg(after) AND notifications.id <= sqlc.arg(up_to)
ORDER BY notifications.id;

-- name: ForgetPushToken :exec
-- Forgets a token its service says is gone, the app removed or its data cleared (redix-api #53 R6).
DELETE FROM push_tokens WHERE token = ?;
