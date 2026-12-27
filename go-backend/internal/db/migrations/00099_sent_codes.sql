-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- The codes table is named for what it holds, every code sent: a sign-in code by email or by Telegram, and the code that confirms a new email
-- (the owner, 27 Dec 2026, findings row 629), as the route that asks for one is POST /auth/sign-in-code. No view, trigger or foreign key reads it.
ALTER TABLE email_codes RENAME TO sent_codes;
DROP INDEX ix_email_codes_address;
CREATE INDEX ix_sent_codes_address ON sent_codes (address, asked_at);

-- +goose Down
SELECT 1;
