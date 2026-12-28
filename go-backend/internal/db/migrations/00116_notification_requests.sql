-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- A notice of a request waiting for a decision, a permission request or a request to join, names its request, so deciding or withdrawing it
-- reads the notice for everyone it waited for (UC-036, the owner, 28 Dec 2026). A request is in one of two tables, so it is named as History
-- names a record, with no foreign key.
CREATE TABLE notification_requests (
    notification_id TEXT NOT NULL,
    request_id TEXT NOT NULL,
    PRIMARY KEY (notification_id),
    FOREIGN KEY (notification_id) REFERENCES notifications (id) ON DELETE CASCADE
) STRICT;
CREATE INDEX ix_notification_requests_request_id ON notification_requests (request_id);

-- A notice kept before names its request by the moment both were kept, the one change that asked and told.
INSERT INTO notification_requests (notification_id, request_id)
SELECT notifications.id, permission_requests.id FROM notifications
    JOIN permission_requests ON permission_requests.project_id = notifications.project_id AND permission_requests.asked_at = notifications.at
WHERE notifications.kind = 5
UNION ALL
SELECT notifications.id, join_requests.id FROM notifications
    JOIN join_requests ON join_requests.project_id = notifications.project_id AND join_requests.asked_at = notifications.at
WHERE notifications.kind = 8;

-- Each notice kept before of an entry or a request no longer waiting, decided or withdrawn, is read, as it is from now on.
UPDATE notifications SET is_read = 1
WHERE is_read = 0 AND ((kind = 0 AND NOT EXISTS (SELECT 1 FROM notification_entries
        JOIN entries ON entries.id = notification_entries.entry_id AND entries.status = 1
        WHERE notification_entries.notification_id = notifications.id))
    OR (kind IN (5, 8) AND NOT EXISTS (SELECT 1 FROM notification_requests
        LEFT JOIN permission_requests ON permission_requests.id = notification_requests.request_id
        LEFT JOIN join_requests ON join_requests.id = notification_requests.request_id
        WHERE notification_requests.notification_id = notifications.id AND (permission_requests.status = 0 OR join_requests.status = 0))));

-- +goose Down
DROP TABLE notification_requests;
