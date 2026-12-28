-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- Three notices (UC-036, the owner, 28 Dec 2026): an approved entry removed tells whoever recorded it, by its number as every notice of an entry
-- names it; a manager ticking or unticking a person's permission tells them their permissions changed; and taking them out of the project tells
-- them so, the last they are told of it.
INSERT INTO lk_notification_kind (id, name) VALUES (13, 'EntryRemoved'), (14, 'PermissionsChanged'), (15, 'RemovedFromProject');
INSERT INTO translation_keys (id, key, description) VALUES
    ('3578fd4a-4d40-4f44-9b09-e3d96925a902', 'notifications.entryRemoved', ''),
    ('364102c9-36bc-46af-9886-6c734589da8b', 'notifications.entryRemovedNumbered', ''),
    ('950503ee-f01e-406f-a99b-78839edf1c94', 'notifications.permissionsChanged', ''),
    ('9c345340-cb64-4c72-a7c8-c9fd41b902ad', 'notifications.removedFromProject', '');
INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('ef1c9af8-7be2-4384-b8ab-e1492dc4d14a', (SELECT id FROM translation_keys WHERE key = 'notifications.entryRemoved'), 'ar', 'حُذف قيدك المعتمد'),
    ('8c8fd3b3-d986-4083-8bb4-51691250cc7d', (SELECT id FROM translation_keys WHERE key = 'notifications.entryRemoved'), 'en', 'Your approved entry was removed'),
    ('0358d803-13e2-4a0f-b45a-7899aa53877c', (SELECT id FROM translation_keys WHERE key = 'notifications.entryRemovedNumbered'), 'ar', 'حُذف قيدك المعتمد {0}'),
    ('336131bb-59ab-4df2-a684-8329b23a79c6', (SELECT id FROM translation_keys WHERE key = 'notifications.entryRemovedNumbered'), 'en', 'Your approved entry {0} was removed'),
    ('8b77b474-9606-4bd6-96c9-d11e662261d2', (SELECT id FROM translation_keys WHERE key = 'notifications.permissionsChanged'), 'ar', 'تغيّرت صلاحياتك في هذا المشروع'),
    ('e5185751-b15b-4e5d-abf9-5d8098ec1fee', (SELECT id FROM translation_keys WHERE key = 'notifications.permissionsChanged'), 'en', 'Your permissions in this project changed'),
    ('ec3579e9-4c6b-45a9-8ce0-b3c46f3a4d82', (SELECT id FROM translation_keys WHERE key = 'notifications.removedFromProject'), 'ar', 'أُزلت من هذا المشروع'),
    ('c95dfac5-413d-49a5-a007-c8423d00a3bc', (SELECT id FROM translation_keys WHERE key = 'notifications.removedFromProject'), 'en', 'You were removed from this project');

-- +goose Down
SELECT 1;
