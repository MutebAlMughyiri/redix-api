-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- A word nothing says (findings row 289, the owner, 1 Dec 2026): a finished project takes permission requests as it takes its users, so no
-- request is refused projectFinished and permissionRequests.projectFinished goes.
DELETE FROM translations WHERE translation_key_id = (SELECT id FROM translation_keys WHERE key = 'permissionRequests.projectFinished');
DELETE FROM translation_keys WHERE key = 'permissionRequests.projectFinished';
