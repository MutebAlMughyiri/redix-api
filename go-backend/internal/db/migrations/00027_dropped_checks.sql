-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- Three checks the owner dropped (24 Nov 2026, redix-api #107 D1: "drop all"): two suppliers of a project may share a VAT number, one file may be
-- kept as two documents, and a count of the actual balances may leave accounts out. Their unique indexes become plain ones, still serving the
-- lookups, and their words go with what was built on them - the VAT number's holder and Use the existing one. A count with no account is
-- refused instead (the owner's follow-up): nothingCounted.
DROP INDEX ix_suppliers_project_id_vat_number;
CREATE INDEX ix_suppliers_project_id_vat_number ON suppliers (project_id, vat_number);
DROP INDEX ix_documents_project_id_attachment_id;
CREATE INDEX ix_documents_project_id_attachment_id ON documents (project_id, attachment_id);

DELETE FROM translations WHERE translation_key_id IN (SELECT id FROM translation_keys WHERE key IN
    ('suppliers.vatNumberTaken', 'suppliers.holder', 'suppliers.useExisting', 'documents.documentAlreadyKept', 'reconciliations.accountMissing'));
DELETE FROM translation_keys WHERE key IN
    ('suppliers.vatNumberTaken', 'suppliers.holder', 'suppliers.useExisting', 'documents.documentAlreadyKept', 'reconciliations.accountMissing');

INSERT INTO translation_keys (id, key, description) VALUES ('91426c34-de65-4387-b5e7-dfbed1aa1169', 'reconciliations.nothingCounted', '');
INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('b1712354-9a11-4c2c-a1ba-3b661e523c98', (SELECT id FROM translation_keys WHERE key = 'reconciliations.nothingCounted'), 'ar', 'اكتب رصيد حساب واحد على الأقل.'),
    ('297c77d6-cf85-4d39-a6f2-1d6d4bbc169c', (SELECT id FROM translation_keys WHERE key = 'reconciliations.nothingCounted'), 'en', 'Type the balance of at least one account.');
