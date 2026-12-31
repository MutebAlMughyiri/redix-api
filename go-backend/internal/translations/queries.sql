-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- name: Words :many
-- Every word of every language, by its key: the Book the server reads once as it starts (findings row 763).
SELECT translations.language, translation_keys.key, translations.value
FROM translation_keys JOIN translations ON translations.translation_key_id = translation_keys.id;
