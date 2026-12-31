-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- A person's unread notices are found among their unread ones alone, instead of among every notice they were ever told: the bell's count, which
-- the app asks on every open and the web's top bar once a minute (redix-api #235 D7), and the once-until-read check of AddNotification (redix-api
-- #232).
CREATE INDEX ix_notifications_user_id_unread ON notifications (user_id) WHERE is_read = 0;

-- +goose Down
DROP INDEX ix_notifications_user_id_unread;
