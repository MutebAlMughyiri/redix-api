-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- The largest picture and the largest file a person may send are config values (the owner, 24 Nov 2026, redix-api #97 D2), today's limits to
-- start with: a picture under 1,000,000 bytes, any other file at most 25,000,000. Every word naming one says the limit that holds, filled by
-- translations.Words (his follow-up: "Show the set limit").
INSERT INTO config_values (id, key, value) VALUES
    ('eb0b1dda-383d-43ba-b7c9-d7a32cc520fd', 'pictureLimitBytes', '1000000'),
    ('cd81385b-fcba-4316-a266-a7f5603e36b2', 'fileLimitBytes', '25000000');

UPDATE translations SET value = 'يجب أن يكون الملف أقل من {fileMegabytes} ميجابايت.' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'attachments.fileTooLarge');
UPDATE translations SET value = 'A file must be smaller than {fileMegabytes} MB.' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'attachments.fileTooLarge');
UPDATE translations SET value = 'يجب أن تكون الصورة أقل من {pictureMegabytes} ميجابايت.' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'attachments.imageTooLarge');
UPDATE translations SET value = 'The picture must be smaller than {pictureMegabytes} MB.' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'attachments.imageTooLarge');
UPDATE translations SET value = 'الصورة كبيرة جداً؛ يجب أن تكون أصغر من {pictureMegabytes} ميغابايت.' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'capital.imageTooLarge');
UPDATE translations SET value = 'The picture is too large; it must be under {pictureMegabytes} MB.' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'capital.imageTooLarge');
UPDATE translations SET value = 'أي ملف أصغر من {fileMegabytes} ميغابايت.' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'documents.fileHint');
UPDATE translations SET value = 'Any file under {fileMegabytes} MB.' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'documents.fileHint');
UPDATE translations SET value = 'يجب أن يكون المستند أصغر من {fileMegabytes} ميغابايت.' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'documents.fileTooLarge');
UPDATE translations SET value = 'A document must be smaller than {fileMegabytes} MB.' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'documents.fileTooLarge');
