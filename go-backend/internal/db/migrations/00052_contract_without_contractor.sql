-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- A contract asks no contractor and no open-value tick: it is named by its table, and a value of 0 is one with no value set yet (redix-api #197).
-- A contract table that showed its contractor's name keeps it as its own, so no contract changes name on the screen.
UPDATE item_tables SET name = (SELECT suppliers.name FROM contracts JOIN suppliers ON suppliers.id = contracts.supplier_id WHERE contracts.id = item_tables.id)
WHERE name = '' AND id IN (SELECT id FROM contracts);

CREATE TEMP TABLE kept_contract_attachments AS SELECT contract_id, attachment_id FROM contract_attachments;
DELETE FROM contract_attachments;
CREATE TABLE contracts_new (
    id TEXT NOT NULL,
    project_id TEXT NOT NULL,
    value INTEGER NOT NULL,
    unit_price INTEGER NOT NULL,
    quantity INTEGER NOT NULL,
    notes TEXT CHECK (length(notes) <= 1000) NOT NULL,
    is_active INTEGER CHECK (is_active IN (0, 1)) NOT NULL,
    PRIMARY KEY (id),
    FOREIGN KEY (id) REFERENCES item_tables (id),
    FOREIGN KEY (project_id) REFERENCES projects (id)
) STRICT;
INSERT INTO contracts_new (id, project_id, value, unit_price, quantity, notes, is_active)
SELECT id, project_id, CASE WHEN is_open_value = 1 THEN 0 ELSE value END, unit_price, quantity, notes, is_active FROM contracts;
DROP TABLE contracts;
ALTER TABLE contracts_new RENAME TO contracts;
CREATE INDEX ix_contracts_project_id ON contracts (project_id);
INSERT INTO contract_attachments (contract_id, attachment_id) SELECT contract_id, attachment_id FROM kept_contract_attachments;
DROP TABLE kept_contract_attachments;

-- The refusal of a contractor who is no active supplier, and the word of the contractor, are asked nowhere now.
DELETE FROM translations WHERE translation_key_id IN (SELECT id FROM translation_keys WHERE key IN ('contracts.unknownSupplier', 'contracts.contractor', 'entryShare.contractor'));
DELETE FROM translation_keys WHERE key IN ('contracts.unknownSupplier', 'contracts.contractor', 'entryShare.contractor');

-- A contract's name is its table's, refused on Contracts as on the table's popup.
INSERT INTO translation_keys (id, key, description) VALUES
    ('37a75b84-dd82-42f7-8607-1190124b0a54', 'contracts.invalidName', ''),
    ('2e215a0c-2f94-4771-bcf2-2f9223b62916', 'contracts.tableNameTaken', '');
INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('5cfe68d6-0c48-4609-9df1-a7accface0b9', '37a75b84-dd82-42f7-8607-1190124b0a54', 'ar', 'أدخل اسماً من 1 إلى 100 حرف.'),
    ('2397a8d2-caaf-4e45-a725-614a5739c340', '37a75b84-dd82-42f7-8607-1190124b0a54', 'en', 'Enter a name of 1 to 100 characters.'),
    ('bd0ca24c-ed28-4265-b9d2-5687fc27ec59', '2e215a0c-2f94-4771-bcf2-2f9223b62916', 'ar', 'يوجد جدول بهذا الاسم.'),
    ('4bc0831d-e64a-4255-93ed-80f67e1a3b8c', '2e215a0c-2f94-4771-bcf2-2f9223b62916', 'en', 'A table with this name exists.');

-- A contract with no value is one whose value was left empty, no longer an open-value one.
UPDATE translations SET value = CASE language WHEN 'ar' THEN 'بدون قيمة' ELSE 'No value yet' END
WHERE translation_key_id IN (SELECT id FROM translation_keys WHERE key IN ('contracts.openValue', 'contracts.filterOpenValue'));
UPDATE translations SET value = CASE language WHEN 'ar' THEN 'غير محددة' ELSE 'Not set' END
WHERE translation_key_id IN (SELECT id FROM translation_keys WHERE key IN ('contracts.open', 'reports.openValue'));

-- A value is refused only when typed wrong, and a contract with payments keeps its item alone, having no contractor.
UPDATE translations SET value = CASE language WHEN 'ar' THEN 'أدخل قيمة العقد بالأرقام، بخانتين عشريتين على الأكثر، أو اتركها فارغة.'
    ELSE 'Enter the contract value in figures, with at most two decimals, or leave it empty.' END
WHERE translation_key_id IN (SELECT id FROM translation_keys WHERE key IN ('contracts.invalidValue', 'categories.invalidValue'));
UPDATE translations SET value = CASE language WHEN 'ar' THEN 'لهذا العقد دفعات، فلا يتغير بنده.' ELSE 'This contract has payments, so its item cannot change.' END
WHERE translation_key_id = (SELECT id FROM translation_keys WHERE key = 'contracts.contractHasPayments');

-- +goose Down
SELECT 1;
