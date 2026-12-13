-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- The line under the web's sign-in naming the stores REDIX's app is meant for, each a link once the instance's settings name its listing, gray
-- saying why until then (redix-api #162 R1, R2, R5, R9: the stores' names as the stores write them, the same in both languages).
INSERT INTO translation_keys (id, key, description) VALUES
    ('d8850084-69e8-4c23-b49d-e9c2950c7ac7', 'signIn.stores', ''),
    ('61f93f04-3316-439f-9ab8-411391128746', 'stores.appStore', ''),
    ('10adaf58-0cd1-4e8a-9a96-a32f13d01772', 'stores.googlePlay', ''),
    ('b1faf29c-8ec2-480b-a553-c5f00cd76274', 'stores.appGallery', ''),
    ('d0fde455-e845-45e2-af93-630824ad02a7', 'stores.notYet', '');

INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('3c3b646d-6ec0-4a74-bcd1-4a0444e37f18', (SELECT id FROM translation_keys WHERE key = 'signIn.stores'), 'ar', 'REDIX متاح أيضًا تطبيقًا للجوال على:'),
    ('8b06c8dd-62b3-42de-b1cf-ea7cba92928f', (SELECT id FROM translation_keys WHERE key = 'signIn.stores'), 'en', 'REDIX is also available as a phone app on:'),
    ('59e0e860-9d67-49f9-99d7-5a0cbb084b76', (SELECT id FROM translation_keys WHERE key = 'stores.appStore'), 'ar', 'App Store'),
    ('6111aeb7-634c-47ef-b4e3-ff706cfb78b2', (SELECT id FROM translation_keys WHERE key = 'stores.appStore'), 'en', 'App Store'),
    ('55288ba6-6a84-489f-b844-ec7faa142e79', (SELECT id FROM translation_keys WHERE key = 'stores.googlePlay'), 'ar', 'Google Play'),
    ('17dba17e-1ee2-4add-a21e-6ac17343bec0', (SELECT id FROM translation_keys WHERE key = 'stores.googlePlay'), 'en', 'Google Play'),
    ('227e7480-243f-45f4-a99b-a63a5db431ab', (SELECT id FROM translation_keys WHERE key = 'stores.appGallery'), 'ar', 'AppGallery'),
    ('33f5b15e-58b5-4974-8639-23218276432b', (SELECT id FROM translation_keys WHERE key = 'stores.appGallery'), 'en', 'AppGallery'),
    ('4160850e-8764-43c8-b7db-48f3e5f14c85', (SELECT id FROM translation_keys WHERE key = 'stores.notYet'), 'ar', 'لم يُنشر REDIX في هذا المتجر بعد'),
    ('595cf09f-042a-4fe1-bac5-64672c178858', (SELECT id FROM translation_keys WHERE key = 'stores.notYet'), 'en', 'REDIX is not in this store yet');

-- +goose Down
SELECT 1;
