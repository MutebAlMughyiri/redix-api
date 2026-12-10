-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- The periodic report asks its permissions alone, whichever tables a person sees (the owner, 10 Dec 2026, findings row 498), so the word saying
-- it is only for whoever sees every table has nothing left to say, and the hints of See reports and Issue reports drop "needs every table".
DELETE FROM translations WHERE translation_key_id = (SELECT id FROM translation_keys WHERE key = 'reports.periodicNotForYou');
DELETE FROM translation_keys WHERE key = 'reports.periodicNotForYou';

UPDATE translations SET value = 'التقارير الدورية، أياً كانت الجداول التي يراها.' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'permissions.seeReportsHint');
UPDATE translations SET value = 'The periodic reports, whichever tables one sees.' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'permissions.seeReportsHint');
UPDATE translations SET value = 'يُصدر التقرير الدوري التالي.' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'permissions.generateReportsHint');
UPDATE translations SET value = 'Issues the next periodic report.' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'permissions.generateReportsHint');

-- +goose Down
SELECT 1;
