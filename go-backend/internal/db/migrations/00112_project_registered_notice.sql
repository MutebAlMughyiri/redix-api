-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- A project registered tells the admins it waits for their approval, which tapping opens Registered projects (UC-066, the owner, 28 Dec 2026).
INSERT INTO lk_notification_kind (id, name) VALUES (12, 'ProjectRegistered');
INSERT INTO translation_keys (id, key, description) VALUES
    ('75da79ea-0e4a-4983-84f6-39788de3407d', 'notifications.projectRegistered', '');
INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('ab44ed30-52d3-4201-ae7d-e249dd103e45', (SELECT id FROM translation_keys WHERE key = 'notifications.projectRegistered'), 'ar', 'مشروع جديد بانتظار موافقتك'),
    ('e6e0396e-7fd6-4c9c-b466-1750a113d42a', (SELECT id FROM translation_keys WHERE key = 'notifications.projectRegistered'), 'en', 'A new project waits for your approval');

-- +goose Down
SELECT 1;
