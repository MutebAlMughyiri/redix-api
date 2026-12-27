-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- Any entry not removed takes a shared file, whatever its amount's sign, so a partner's «سحب مبلغ» takes its transfer receipt (the owner,
-- 27 Dec 2026, findings row 589): no entry is refused as entryNotAttachable any more, and its word goes.
DELETE FROM translations WHERE translation_key_id IN (SELECT id FROM translation_keys WHERE key = 'share.entryNotAttachable');
DELETE FROM translation_keys WHERE key = 'share.entryNotAttachable';

-- +goose Down
SELECT 1;
