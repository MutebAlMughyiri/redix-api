-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- WhatsApp sign-in goes completely, Telegram being enough (the owner, 13 Dec 2026, findings row 556): its number's settings, which no instance
-- ever held, and its words, with the choice between two ways and the line offering the email under a WhatsApp code.
DELETE FROM config_values WHERE key LIKE 'WhatsApp\_\_%' ESCAPE '\';
DELETE FROM translations WHERE translation_key_id IN (SELECT id FROM translation_keys WHERE key IN ('signIn.byWhatsApp', 'signIn.codeByWhatsApp',
    'signIn.openWhatsApp', 'signIn.whatsAppMessage', 'signIn.orEmail', 'signIn.chooseChannel', 'signIn.byTelegram'));
DELETE FROM translation_keys WHERE key IN ('signIn.byWhatsApp', 'signIn.codeByWhatsApp', 'signIn.openWhatsApp', 'signIn.whatsAppMessage',
    'signIn.orEmail', 'signIn.chooseChannel', 'signIn.byTelegram');

-- +goose Down
SELECT 1;
