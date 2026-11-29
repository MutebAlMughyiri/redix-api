-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- Every setting an instance needs is a row of config_values (redix-api #186 R1; the owner, 29 Nov 2026): is_public says which the app may
-- read, and GET /config answers those alone (R3). A row is hidden unless marked (R4), so a setting someone forgets to mark is never answered to
-- anyone; the six values the app reads today are marked.
ALTER TABLE config_values ADD COLUMN is_public INTEGER NOT NULL DEFAULT 0 CHECK (is_public IN (0, 1));
UPDATE config_values SET is_public = 1
WHERE key IN ('fileLimitBytes', 'fileTimeoutSeconds', 'pictureLimitBytes', 'requestSizeMegabytes', 'requestTimeoutSeconds', 'vatRatePercent');
