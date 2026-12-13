-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- The page a phone's browser gets at the web's address: on a phone REDIX is the app, its stores (redix-api #162's line), why, and the web anyway
-- (redix-api #176 R1, R2, R7). The why names what the app does that a browser cannot; it reads no QR code since 23 Nov 2026 (findings row 303).
INSERT INTO translation_keys (id, key, description) VALUES
    ('cfd8d1d1-4357-455a-b3e9-cd2991b20bb6', 'phone.title', ''),
    ('30ad837c-3df5-4e3e-a29a-d8aab136ecb9', 'phone.why', ''),
    ('90fc2618-1201-49ba-b072-a26aed5ed2b4', 'phone.webAnyway', ''),
    ('bc39dbe4-2ded-40a1-87f6-66750c2ed340', 'phone.webAnywayHint', '');

INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('60894642-549f-4cc5-97bb-12848dc6004c', (SELECT id FROM translation_keys WHERE key = 'phone.title'), 'ar', 'استخدم تطبيق REDIX على الجوال'),
    ('29557bb8-c105-433f-99c6-6a54ccc7b82a', (SELECT id FROM translation_keys WHERE key = 'phone.title'), 'en', 'On a phone, use the REDIX app'),
    ('2e73747a-365f-424e-94bd-8a3b40c957f8', (SELECT id FROM translation_keys WHERE key = 'phone.why'), 'ar', 'التطبيق يصوّر الفواتير ويعمل دون اتصال، وهذا ما لا يقدر عليه المتصفح.'),
    ('f131a5fd-09fb-416d-b1bf-1ff23e5223ac', (SELECT id FROM translation_keys WHERE key = 'phone.why'), 'en', 'The app photographs invoices and works offline, which a browser cannot.'),
    ('f5394029-6db4-40bf-8273-b9d481cbabb0', (SELECT id FROM translation_keys WHERE key = 'phone.webAnyway'), 'ar', 'فتح موقع الويب على أي حال'),
    ('fb25a0d5-37eb-45ee-9ad6-fd209fcf138f', (SELECT id FROM translation_keys WHERE key = 'phone.webAnyway'), 'en', 'Open the web anyway'),
    ('706abce8-ceb0-426c-bb04-4bcb19ca49b5', (SELECT id FROM translation_keys WHERE key = 'phone.webAnywayHint'), 'ar', 'صُمّم الموقع لشاشة الحاسب.'),
    ('828753ea-e1ec-4d51-8dd2-10dc77f1b64e', (SELECT id FROM translation_keys WHERE key = 'phone.webAnywayHint'), 'en', 'The web is made for a computer''s screen.');

-- +goose Down
SELECT 1;
