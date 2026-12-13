-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- One word for a finished project (findings row 529): a change refused projectFinished reads projects.projectFinished on every screen, the app's
-- refusalOf and the web's refusalKey mapping the code to it whatever area refused, so the twelve other keys that said the same sentence in three
-- other wordings go. The hints on Import and Retrieve, projects.loadFile.projectFinished and projects.retrieve.projectFinished, say what a finished
-- project refuses there and stay.
DELETE FROM translations WHERE translation_key_id IN (SELECT id FROM translation_keys WHERE key IN ('accounts.projectFinished',
    'attachments.projectFinished', 'categories.projectFinished', 'columns.projectFinished', 'contracts.projectFinished', 'documents.projectFinished',
    'expenses.projectFinished', 'paymentMethods.projectFinished', 'reconciliations.projectFinished', 'reports.projectFinished',
    'suppliers.projectFinished', 'transfers.projectFinished'));
DELETE FROM translation_keys WHERE key IN ('accounts.projectFinished', 'attachments.projectFinished', 'categories.projectFinished',
    'columns.projectFinished', 'contracts.projectFinished', 'documents.projectFinished', 'expenses.projectFinished', 'paymentMethods.projectFinished',
    'reconciliations.projectFinished', 'reports.projectFinished', 'suppliers.projectFinished', 'transfers.projectFinished');

-- +goose Down
SELECT 1;
