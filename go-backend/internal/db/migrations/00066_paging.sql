-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- The lists read most answer a page, of a size the instance sets (the owner, 11 Dec 2026, redix-api #212 R1, R5): pageSize is how many rows a
-- page of the entries or of a history holds when none is asked, and pageMost the most one read of the entries may ask (R6). Both are public,
-- so the app and the web count a full page by the API's own number (R7).
INSERT INTO config_values (id, key, value, is_public) VALUES
    ('49e18894-1669-4ade-8c96-3f22bf8a70e1', 'pageSize', '50', 1),
    ('e1f81b22-f293-48ba-b153-4ae8ce155654', 'pageMost', '200', 1);

-- +goose Down
SELECT 1;
