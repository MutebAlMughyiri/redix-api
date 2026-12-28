-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- A notice about an entry names the entry by its number, in the bell, on the phone and in the email, and never its amount, which a lock screen
-- would show (the owner, 28 Dec 2026): Kind.TextIn fills {0}. The words without the number stay the email choices' names for each kind.
INSERT INTO translation_keys (id, key, description) VALUES
    ('a4fe5cd2-4ff2-4c7a-b93f-d27872182003', 'notifications.entrySubmittedNumbered', ''),
    ('8935c389-53c4-499e-bf34-d587affeb4e8', 'notifications.entryApprovedNumbered', ''),
    ('64af1b8d-5fae-4c7d-a74a-2a0b8773fe75', 'notifications.entryRejectedNumbered', '');
INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('e642e059-6b51-4dd7-9822-268fba3963da', (SELECT id FROM translation_keys WHERE key = 'notifications.entrySubmittedNumbered'), 'ar', 'القيد {0} ينتظر قرارك'),
    ('f44a0bbe-f69a-48e1-b028-a6f5bca8ea31', (SELECT id FROM translation_keys WHERE key = 'notifications.entrySubmittedNumbered'), 'en', 'Entry {0} waits for your decision'),
    ('2d4b468f-52c0-4c5c-a4a4-80f1f40b6e1d', (SELECT id FROM translation_keys WHERE key = 'notifications.entryApprovedNumbered'), 'ar', 'اعتُمد قيدك {0}'),
    ('f9862a9a-16e6-42e3-8b77-551255129349', (SELECT id FROM translation_keys WHERE key = 'notifications.entryApprovedNumbered'), 'en', 'Your entry {0} was approved'),
    ('6ba27832-7e8f-43cf-ae1e-83025f299ba3', (SELECT id FROM translation_keys WHERE key = 'notifications.entryRejectedNumbered'), 'ar', 'رُفض قيدك {0}'),
    ('455df68d-ee9a-4453-b66b-668b3336c29a', (SELECT id FROM translation_keys WHERE key = 'notifications.entryRejectedNumbered'), 'en', 'Your entry {0} was rejected');

-- +goose Down
SELECT 1;
