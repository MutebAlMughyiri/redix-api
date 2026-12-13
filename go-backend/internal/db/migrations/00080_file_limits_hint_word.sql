-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- The hint under the web's Add entry file zone, naming the two sizes the configuration allows, {0} a picture's pictureLimitBytes and {1} a
-- PDF's fileLimitBytes, in megabytes (redix-api #218 P3): the web cannot shrink a picture as the app does.
INSERT INTO translation_keys (id, key, description) VALUES
    ('dbcdb73c-b559-4230-a5d7-ccadf42fe5a9', 'attachments.fileLimits', '');

INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('c1db00ca-79a7-45ce-ba6d-0a4e2ce2c727', (SELECT id FROM translation_keys WHERE key = 'attachments.fileLimits'), 'ar', 'صورة JPEG أو PNG أصغر من {0} ميغابايت، أو ملف PDF حتى {1} ميغابايت'),
    ('2f804ca7-6840-4868-a6e0-c7fed9a09357', (SELECT id FROM translation_keys WHERE key = 'attachments.fileLimits'), 'en', 'A JPEG or PNG picture under {0} MB, or a PDF up to {1} MB');

-- +goose Down
SELECT 1;
