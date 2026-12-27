-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- A check of the accounts keeps the total it counted and the difference it found, as its screen showed them when it was saved, so no entry
-- approved after it moves them; a periodic report prints each account as the approved entries say now, and the check's difference with its
-- date (the owner, 27 Dec 2026, redix-api #227 D1). Each check made before is given the figures it showed then, worked out from the entries
-- approved and the transfers made by its time: an account it counted at what it counted, any other at its books, the difference that total less
-- the surplus. Kinds 0 and 1, a purchase and a contractor's payment, go out; every other kind comes in (ledger.Kind.Signed).
ALTER TABLE reconciliations ADD COLUMN actual_total INTEGER NOT NULL DEFAULT 0;
ALTER TABLE reconciliations ADD COLUMN difference INTEGER NOT NULL DEFAULT 0;

UPDATE reconciliations SET actual_total = (
    SELECT COALESCE(SUM(COALESCE(
        (SELECT reconciliation_balances.actual_balance FROM reconciliation_balances
            WHERE reconciliation_balances.reconciliation_id = reconciliations.id AND reconciliation_balances.account_id = accounts.id),
        (SELECT COALESCE(SUM(CASE WHEN entries.kind IN (0, 1) THEN -entries.amount ELSE entries.amount END), 0)
            FROM entries JOIN entry_accounts ON entry_accounts.entry_id = entries.id
            WHERE entry_accounts.account_id = accounts.id AND entries.status = 2 AND entries.approved_at <= reconciliations.at)
        + (SELECT COALESCE(SUM(transfers.amount), 0) FROM transfers
            WHERE transfers.to_account_id = accounts.id AND transfers.created_at <= reconciliations.at)
        - (SELECT COALESCE(SUM(transfers.amount), 0) FROM transfers
            WHERE transfers.from_account_id = accounts.id AND transfers.created_at <= reconciliations.at))), 0)
    FROM accounts WHERE accounts.project_id = reconciliations.project_id);

UPDATE reconciliations SET difference = actual_total - (
    SELECT COALESCE(SUM(CASE WHEN entries.kind IN (0, 1) THEN -entries.amount ELSE entries.amount END), 0) FROM entries
    WHERE entries.project_id = reconciliations.project_id AND entries.status = 2 AND entries.approved_at <= reconciliations.at);

INSERT INTO translation_keys (id, key, description) VALUES
    ('7f3e9b2a-41c6-4d0e-9a85-2c6b1f0d7e43', 'reports.accountsTotal', '');

INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('b8d1c5e7-2f4a-4c93-8e16-5a0f9d3b6c21', (SELECT id FROM translation_keys WHERE key = 'reports.accountsTotal'), 'ar', 'إجمالي الحسابات'),
    ('3c9a7e15-6b2d-4f08-a4e9-d17c0b5f8a36', (SELECT id FROM translation_keys WHERE key = 'reports.accountsTotal'), 'en', 'Accounts total');

UPDATE translations SET value = 'ويحمل كل حساب كما تقوله القيود المعتمدة الآن، ووجدت آخر مطابقة في {0} فرقًا قدره {2}.'
WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'reports.issueBalances');
UPDATE translations SET value = 'It carries each account as the approved entries say now; the last check, on {0}, found a difference of {2}.'
WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'reports.issueBalances');

-- +goose Down
SELECT 1;
