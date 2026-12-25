-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- Approvals' Select all, ticking or clearing every entry shown (the owner, 25 Dec 2026), and Issue's line saying when the actual balances the
-- report carries were saved, their total and their difference, so a report never carries an old count unseen (the owner, 25 Dec 2026).
INSERT INTO translation_keys (id, key, description) VALUES
    ('00648dac-1cb9-411d-a090-d6ab52afecaa', 'approvals.selectAll', ''),
    ('963bc7d5-aaa3-403d-87ef-497df2db74ea', 'reports.issueBalances', '');

INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('67b8b7a4-8b68-4533-96d0-33ef166ab5e9', (SELECT id FROM translation_keys WHERE key = 'approvals.selectAll'), 'ar', 'تحديد الكل'),
    ('9d38dbf8-fdae-4f29-a4b5-c3a99600a3d5', (SELECT id FROM translation_keys WHERE key = 'approvals.selectAll'), 'en', 'Select all'),
    ('0c007dea-fa60-4fb3-9e14-1c26fe8ba48b', (SELECT id FROM translation_keys WHERE key = 'reports.issueBalances'), 'ar', 'ويحمل الأرصدة الفعلية المحفوظة في {0}: مجموعها {1}، وفرق المطابقة {2}. إن تغيّرت فحدّثها من الحسابات قبل الإصدار.'),
    ('035fcd9a-6e8b-49c4-bcb7-959a6eaef7aa', (SELECT id FROM translation_keys WHERE key = 'reports.issueBalances'), 'en', 'It carries the actual balances saved on {0}: {1} in all, a reconciliation difference of {2}. If they changed, update them from Accounts before issuing.');

-- +goose Down
SELECT 1;
