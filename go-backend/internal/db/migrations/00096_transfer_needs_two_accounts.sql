-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- Transfer, gray with fewer than two active accounts, says why, in the app and the web, as every gray control does (the owner, 27 Dec 2026,
-- findings row 598). A count's Save, gray until a balance is typed, says it in reconciliations.nothingCounted, the API's own refusal.
INSERT INTO translation_keys (id, key, description) VALUES
    ('20227558-2412-4931-938d-e2634746a5cb', 'transfers.needsTwoAccounts', '');

INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('f69800db-d7c9-494a-b07b-06e87c0a7fdd', (SELECT id FROM translation_keys WHERE key = 'transfers.needsTwoAccounts'), 'ar', 'يلزم حسابان نشطان على الأقل للتحويل.'),
    ('52d3c556-1b03-47e6-9c88-9230ee6e4a08', (SELECT id FROM translation_keys WHERE key = 'transfers.needsTwoAccounts'), 'en', 'A transfer needs two active accounts at least.');

-- +goose Down
SELECT 1;
