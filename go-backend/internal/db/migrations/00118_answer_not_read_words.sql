-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- What the app says when the server answered but its answer could not be read - a body that is not JSON, or one in a shape that version does not
-- read - rather than the area's word asking to check the network, which it keeps for a request that got no answer at all (the owner, 29 Dec 2026).
INSERT INTO translation_keys (id, key, description) VALUES
    ('87d95e1e-78cd-4dc8-a9c8-d1287d20575d', 'common.answerNotRead', '');
INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('3b74a3c1-469e-4078-b52a-b95d2d583e4f', (SELECT id FROM translation_keys WHERE key = 'common.answerNotRead'), 'ar', 'ردّ الخادم، لكن تعذّرت قراءة ردّه. حاول مجدداً، وإن تكرر ذلك فحدّث التطبيق.'),
    ('4894ebc7-4844-45e1-91fe-03f78f055404', (SELECT id FROM translation_keys WHERE key = 'common.answerNotRead'), 'en', 'The server answered, but its answer could not be read. Try again, and if it happens again, update the app.');

-- +goose Down
SELECT 1;
