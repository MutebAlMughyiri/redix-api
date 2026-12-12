-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- The account may leave the reports (findings row 519; the owner, 12 Dec 2026: "i want to make الحساب to be uticked to hide it in reports and
-- tables"): of the fixed columns only it, so the refusal of the others says so.
UPDATE translations SET value = 'الأعمدة الثابتة لا تُحذف، وتبقى في التقارير إلا الحساب.' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'columns.fixedColumn');
UPDATE translations SET value = 'The fixed columns are not removed, and stay in the reports but the account.' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'columns.fixedColumn');

-- +goose Down
SELECT 1;
