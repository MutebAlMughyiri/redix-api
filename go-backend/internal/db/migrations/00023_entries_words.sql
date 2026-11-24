-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- The owner's decisions of 24 Nov 2026 on Entries: an entry's time is when it was entered, its day and time (findings row 416), «الوقت»
-- becoming «وقت الإدخال»; the count under the filters (findings row 337); and why Load file is gray for whoever may not do what loading does
-- (findings row 342).
UPDATE translation_keys SET key = 'entries.enteredAt' WHERE key = 'entries.time';
UPDATE translations SET value = 'وقت الإدخال' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'entries.enteredAt');
UPDATE translations SET value = 'Entered at' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'entries.enteredAt');

INSERT INTO translation_keys (id, key, description) VALUES ('784c8e44-cccf-4a45-94ea-05b94f39d3f1', 'entries.countOf', '');
INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('568b68d5-8301-425a-82f9-cfea7c86498a', (SELECT id FROM translation_keys WHERE key = 'entries.countOf'), 'ar', 'عدد القيود: {0} من {1}'),
    ('0492036a-8a43-4115-86da-7339cfefbfa0', (SELECT id FROM translation_keys WHERE key = 'entries.countOf'), 'en', 'Entries: {0} of {1}');

INSERT INTO translation_keys (id, key, description) VALUES ('cecea275-d550-4924-b6ee-0cb04abf7126', 'projects.loadFile.needsWhatLoadingDoes', '');
INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('5f4def7a-c191-4f05-bf5a-6aa3a2140af8', (SELECT id FROM translation_keys WHERE key = 'projects.loadFile.needsWhatLoadingDoes'), 'ar', 'تحميل ملف المشروع يعتمد قيوده ويسجل الأرصدة الفعلية ويصدر تقريره، فيحتاج رؤية كل الجداول وصلاحيات اعتماد القيود وتحريك الأموال وإصدار التقارير'),
    ('3556ab49-aed2-4ae3-b5c9-424ce72ab7b5', (SELECT id FROM translation_keys WHERE key = 'projects.loadFile.needsWhatLoadingDoes'), 'en', 'Loading a project file approves its entries, records the real balances and issues its report, so it needs every table and the permissions to approve entries, move money and generate reports');
