-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- A finished import names the actual balances only where it adds some, among what it adds (findings row 447).
UPDATE translations SET value = 'حُمّل الملف: {0} قيدًا في {1} جدولًا، والتقرير {2}.' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'projects.loadFileDone');
UPDATE translations SET value = 'File loaded: {0} entries in {1} tables, and report {2}.' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'projects.loadFileDone');
UPDATE translations SET value = 'حُمّل الملف: {0} قيدًا في {1} جدولًا.' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'projects.loadFileDoneNoReport');
UPDATE translations SET value = 'File loaded: {0} entries in {1} tables.' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'projects.loadFileDoneNoReport');

-- +goose Down
SELECT 1;
