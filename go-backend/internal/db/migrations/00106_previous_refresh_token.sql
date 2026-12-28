-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- A device keeps the refresh token it last replaced beside the current one: renewing with it is a renewal whose answer was lost, or a second
-- one at the same moment, and renews as the current one does, so neither signs the person out (findings row 688).
ALTER TABLE devices ADD COLUMN previous_refresh_token_hash TEXT CHECK (length(previous_refresh_token_hash) <= 64) NOT NULL DEFAULT '';
CREATE INDEX ix_devices_previous_refresh_token_hash ON devices (previous_refresh_token_hash);

-- +goose Down
SELECT 1;
