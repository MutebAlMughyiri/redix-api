-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- The bell's notifications pushed to the phones signed in (redix-api #53): the services a phone is reached through, Firebase Cloud Messaging on a
-- phone with Google's services and Huawei Push Kit on one without (R2, R5); and each signed-in phone's token with its service and the language
-- its app is set to, gone with its device (D6, R11). A token belongs to one phone: the same phone signed in again moves it (G6). And a setting's
-- value long enough for a service account's key.
CREATE TABLE lk_push_service (
    id INTEGER NOT NULL,
    name TEXT NOT NULL,
    PRIMARY KEY (id)
) STRICT;

INSERT INTO lk_push_service (id, name) VALUES (0, 'Firebase'), (1, 'Huawei');

CREATE TABLE push_tokens (
    device_id TEXT NOT NULL,
    service INTEGER NOT NULL,
    token TEXT CHECK (length(token) BETWEEN 1 AND 4096) NOT NULL,
    language TEXT CHECK (language IN ('ar', 'en')) NOT NULL,
    PRIMARY KEY (device_id),
    FOREIGN KEY (device_id) REFERENCES devices (id) ON DELETE CASCADE,
    FOREIGN KEY (service) REFERENCES lk_push_service (id)
) STRICT;

CREATE UNIQUE INDEX ix_push_tokens_token ON push_tokens (token);

-- A setting may now hold a Google service account's JSON key, Push__FirebaseKey, some 2,300 characters (R17), so a setting's value takes up to
-- 4,096, rebuilt as 00060 rebuilt project_permissions; no view, trigger or foreign key reads config_values.
CREATE TABLE config_values_new (
    id TEXT NOT NULL,
    key TEXT CHECK (length(key) <= 100) NOT NULL,
    value TEXT CHECK (length(value) <= 4096) NOT NULL,
    is_public INTEGER NOT NULL DEFAULT 0 CHECK (is_public IN (0, 1)),
    PRIMARY KEY (id)
) STRICT;
INSERT INTO config_values_new (id, key, value, is_public) SELECT id, key, value, is_public FROM config_values;
DROP TABLE config_values;
ALTER TABLE config_values_new RENAME TO config_values;
CREATE UNIQUE INDEX ix_config_values_key ON config_values (key);

-- +goose Down
SELECT 1;
