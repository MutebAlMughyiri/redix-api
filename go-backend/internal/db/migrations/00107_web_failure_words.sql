-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- The words of the web's status bar when a request after signing in comes back refused or failed, which htmx swaps nowhere (findings row 690):
-- the permission taken since the page was drawn, the thing gone, or the server failing.
INSERT INTO translation_keys (id, key, description) VALUES
    ('0194f8b2-5d1e-7a20-9b41-6c7d8e9fa001', 'web.forbidden', ''),
    ('0194f8b2-5d1e-7a20-9b41-6c7d8e9fa002', 'web.notFound', ''),
    ('0194f8b2-5d1e-7a20-9b41-6c7d8e9fa003', 'web.failed', '');
INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('0194f8b2-5d1e-7a20-9b42-6c7d8e9fa001', (SELECT id FROM translation_keys WHERE key = 'web.forbidden'), 'ar', 'لم تعد تملك صلاحية هذا. افتح التبويب من جديد'),
    ('0194f8b2-5d1e-7a20-9b42-6c7d8e9fa002', (SELECT id FROM translation_keys WHERE key = 'web.forbidden'), 'en', 'You no longer hold the permission for this. Open the tab again'),
    ('0194f8b2-5d1e-7a20-9b42-6c7d8e9fa003', (SELECT id FROM translation_keys WHERE key = 'web.notFound'), 'ar', 'لم يعد هذا موجوداً. افتح التبويب من جديد'),
    ('0194f8b2-5d1e-7a20-9b42-6c7d8e9fa004', (SELECT id FROM translation_keys WHERE key = 'web.notFound'), 'en', 'This is no longer there. Open the tab again'),
    ('0194f8b2-5d1e-7a20-9b42-6c7d8e9fa005', (SELECT id FROM translation_keys WHERE key = 'web.failed'), 'ar', 'تعذّر على الخادم إتمام هذا. حاول مرة أخرى'),
    ('0194f8b2-5d1e-7a20-9b42-6c7d8e9fa006', (SELECT id FROM translation_keys WHERE key = 'web.failed'), 'en', 'The server could not do this. Try again');

-- +goose Down
SELECT 1;
