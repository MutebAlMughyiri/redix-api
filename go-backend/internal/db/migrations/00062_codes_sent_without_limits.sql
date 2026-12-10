-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- Every ask for a code makes one and mails it, in every environment, however many came before (the owner, 11 Dec 2026): the limits of redix-api
-- #190 B1 to B5 and B7 are gone. Nothing counts a code's login, install or newcomer anymore, nor the day's emails, nor a blocked device; the
-- refusals they answered, the wait before another code, and the settings that set them go with them.
DROP TABLE blocked_installs;
DROP TABLE emails_sent;
DROP INDEX ix_email_codes_install;
ALTER TABLE email_codes DROP COLUMN login;
ALTER TABLE email_codes DROP COLUMN install;
ALTER TABLE email_codes DROP COLUMN is_newcomers;

DELETE FROM translations WHERE translation_key_id IN (SELECT id FROM translation_keys
    WHERE key IN ('signIn.tooManyCodes', 'signIn.codesPaused', 'signIn.deviceBlocked', 'signIn.anotherCodeIn'));
DELETE FROM translation_keys WHERE key IN ('signIn.tooManyCodes', 'signIn.codesPaused', 'signIn.deviceBlocked', 'signIn.anotherCodeIn');

DELETE FROM config_values WHERE key IN ('EmailCodes__PermitsPerHour', 'EmailCodes__PerAddressAnHour', 'EmailCodes__PerAddressADay',
    'EmailCodes__AddressesPerDevice', 'EmailCodes__Wait', 'Email__DailyLimit', 'Email__NewcomerDailyLimit');

-- +goose Down
SELECT 1;
