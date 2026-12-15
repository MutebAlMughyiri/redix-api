-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- Shared settings › Monitoring opens the server's Grafana for whoever holds SeeMonitoring, a server-wide permission kept as ApproveProjects
-- and ChangeVatRate are (redix-api #151 D12). system_permissions is rebuilt with a CHECK of the three names, since SQLite cannot change a CHECK
-- in place, and every ApproveProjects holder is given SeeMonitoring. Then the line's two words.
CREATE TABLE system_permissions_new (
    id TEXT NOT NULL,
    user_id TEXT NOT NULL,
    permission TEXT CHECK (length(permission) <= 30) NOT NULL,
    PRIMARY KEY (id),
    FOREIGN KEY (user_id) REFERENCES users (id),
    CHECK (permission IN ('ApproveProjects', 'ChangeVatRate', 'SeeMonitoring'))
) STRICT;
INSERT INTO system_permissions_new (id, user_id, permission)
SELECT id, user_id, permission FROM system_permissions;
INSERT INTO system_permissions_new (id, user_id, permission)
SELECT lower(hex(randomblob(4)) || '-' || hex(randomblob(2)) || '-7' || substr(hex(randomblob(2)), 2) || '-8' || substr(hex(randomblob(2)), 2) || '-' || hex(randomblob(6))),
       user_id, 'SeeMonitoring' FROM system_permissions WHERE permission = 'ApproveProjects';
DROP TABLE system_permissions;
ALTER TABLE system_permissions_new RENAME TO system_permissions;
CREATE UNIQUE INDEX ix_system_permissions_user_id_permission ON system_permissions (user_id, permission);

INSERT INTO translation_keys (id, key, description) VALUES
    ('d26f450b-3509-4d9d-850f-aeafcd283d32', 'sharedSettings.monitoring', ''),
    ('aecf0250-8680-413f-88ee-e6fa37748d9c', 'permissions.seeMonitoring', '');

INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('2364f61b-4155-4d0b-9b9f-4fdc49dce40a', (SELECT id FROM translation_keys WHERE key = 'sharedSettings.monitoring'), 'ar', 'المراقبة'),
    ('ec385bd7-98f9-4593-884d-15005724b303', (SELECT id FROM translation_keys WHERE key = 'sharedSettings.monitoring'), 'en', 'Monitoring'),
    ('75a40fb0-a18e-4037-b4a1-387ab7881793', (SELECT id FROM translation_keys WHERE key = 'permissions.seeMonitoring'), 'ar', 'يرى المراقبة'),
    ('3db556b6-d556-43a4-b9c5-8662e51fa8b4', (SELECT id FROM translation_keys WHERE key = 'permissions.seeMonitoring'), 'en', 'See monitoring');

-- +goose Down
SELECT 1;
