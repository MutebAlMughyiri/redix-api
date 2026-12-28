-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- A transfer whose id another person's transfer, or another project's, holds is refused in a transfer's own words, as an entry's is (findings row 685).
INSERT INTO translation_keys (id, key, description) VALUES
    ('0194f8b2-5d1e-7a20-9b45-6c7d8e9fa001', 'transfers.transferExists', '');
INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('0194f8b2-5d1e-7a20-9b46-6c7d8e9fa001', (SELECT id FROM translation_keys WHERE key = 'transfers.transferExists'), 'ar', 'هذا التحويل محفوظ مسبقاً.'),
    ('0194f8b2-5d1e-7a20-9b46-6c7d8e9fa002', (SELECT id FROM translation_keys WHERE key = 'transfers.transferExists'), 'en', 'This transfer is already saved.');

-- +goose Down
SELECT 1;
