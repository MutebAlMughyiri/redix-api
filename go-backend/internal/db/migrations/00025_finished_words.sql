-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- A finished project refuses a count and a report as every other change, each page saying it in its own words as the app does (findings row
-- 375): the two areas that had none.
INSERT INTO translation_keys (id, key, description) VALUES
    ('fbf32049-b1af-40bc-a55e-b09d03c1593f', 'reconciliations.projectFinished', ''),
    ('67bea8cb-5271-4764-9f5b-a80da5aaa279', 'reports.projectFinished', '');
INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('e75d06a1-7535-488d-a75f-3b0e75b857bf', (SELECT id FROM translation_keys WHERE key = 'reconciliations.projectFinished'), 'ar', 'هذا المشروع منتهٍ، فلا يتغير فيه شيء.'),
    ('3b54e873-7876-4704-ad66-9eac8974cdf4', (SELECT id FROM translation_keys WHERE key = 'reconciliations.projectFinished'), 'en', 'This project is finished, so nothing in it changes.'),
    ('58a3f2b3-015e-42ea-bea2-113ce9253525', (SELECT id FROM translation_keys WHERE key = 'reports.projectFinished'), 'ar', 'هذا المشروع منتهٍ، فلا يتغير فيه شيء.'),
    ('57d88c76-2437-4cba-863b-c72a815bb8de', (SELECT id FROM translation_keys WHERE key = 'reports.projectFinished'), 'en', 'This project is finished, so nothing in it changes.');
