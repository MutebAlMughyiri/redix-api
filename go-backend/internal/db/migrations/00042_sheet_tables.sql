-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- A sheet holds tables, and a table has a name and its columns; nothing else decides what can be recorded in it (the owner, 3 Dec 2026, redix-api
-- #193 R21 to R32). A named table and a contract are one list, item_tables, a contract under the id it has, and an entry is in one table. Capital is
-- a sheet as any other, its partners its tables (R33, R35). Every row is brought up in place and every table keeps its id, so no amount moves (R28,
-- R29, R41): a sheet's nameless table shows the sheet's name (R30), and one no entry could go into - of a sheet that takes contractor payments
-- alone, or of the capital - goes, and so does a deleted partner no entry names (R42).
DROP VIEW user_projects;
DROP VIEW unseen_tables;
DROP VIEW entry_tables;

CREATE TABLE item_tables (
    id TEXT NOT NULL,
    item_id TEXT NOT NULL,
    name TEXT CHECK (length(name) <= 100) NOT NULL,
    set_id TEXT NOT NULL,
    sort_order INTEGER NOT NULL,
    PRIMARY KEY (id),
    FOREIGN KEY (item_id) REFERENCES items (id),
    FOREIGN KEY (set_id) REFERENCES column_sets (id)
) STRICT;
CREATE INDEX ix_item_tables_item_id ON item_tables (item_id);
CREATE INDEX ix_item_tables_set_id ON item_tables (set_id);
INSERT INTO item_tables (id, item_id, name, set_id, sort_order)
SELECT subgroups.id, items.id, subgroups.name, item_column_sets.set_id, subgroups.sort_order
FROM subgroups JOIN items ON items.id = subgroups.item_id JOIN item_column_sets ON item_column_sets.item_id = items.id
WHERE item_column_sets.is_contracts = (items.type = 1) AND items.type <> 6 AND (items.type <> 1 OR subgroups.name <> '');
INSERT INTO item_tables (id, item_id, name, set_id, sort_order)
SELECT contracts.id, contracts.item_id, '', item_column_sets.set_id, contracts.sort_order
FROM contracts JOIN item_column_sets ON item_column_sets.item_id = contracts.item_id AND item_column_sets.is_contracts = 1;
INSERT INTO item_tables (id, item_id, name, set_id, sort_order)
SELECT partners.id, items.id, CASE partners.name WHEN items.name THEN '' ELSE partners.name END, item_column_sets.set_id, partners.sort_order
FROM partners JOIN items ON items.project_id = partners.project_id AND items.type = 6 JOIN item_column_sets ON item_column_sets.item_id = items.id
WHERE partners.is_deleted = 0 OR partners.id IN (SELECT partner_id FROM capital_movement_details);

CREATE TABLE entry_tables (
    entry_id TEXT NOT NULL,
    table_id TEXT NOT NULL,
    is_outside_contract INTEGER CHECK (is_outside_contract IN (0, 1)) NOT NULL,
    PRIMARY KEY (entry_id),
    FOREIGN KEY (entry_id) REFERENCES entries (id),
    FOREIGN KEY (table_id) REFERENCES item_tables (id)
) STRICT;
CREATE INDEX ix_entry_tables_table_id ON entry_tables (table_id);
INSERT INTO entry_tables (entry_id, table_id, is_outside_contract)
SELECT entry_id, contract_id, is_outside_contract FROM contractor_payment_details
UNION ALL SELECT entry_id, subgroup_id, 0 FROM expense_details WHERE entry_id NOT IN (SELECT entry_id FROM contractor_payment_details)
UNION ALL SELECT entry_id, subgroup_id, 0 FROM revenue_details
UNION ALL SELECT entry_id, partner_id, 0 FROM capital_movement_details;

CREATE TABLE unticked_tables (
    id TEXT NOT NULL,
    project_id TEXT NOT NULL,
    user_id TEXT NOT NULL,
    table_id TEXT NOT NULL,
    PRIMARY KEY (id),
    FOREIGN KEY (project_id) REFERENCES projects (id),
    FOREIGN KEY (user_id) REFERENCES users (id),
    FOREIGN KEY (table_id) REFERENCES item_tables (id) ON DELETE CASCADE
) STRICT;
CREATE UNIQUE INDEX ix_unticked_tables_project_id_user_id_table_id ON unticked_tables (project_id, user_id, table_id);
CREATE INDEX ix_unticked_tables_user_id ON unticked_tables (user_id);
CREATE INDEX ix_unticked_tables_table_id ON unticked_tables (table_id);
INSERT INTO unticked_tables (id, project_id, user_id, table_id)
SELECT id, project_id, user_id, subgroup_id FROM unseen_groups WHERE subgroup_id IN (SELECT item_tables.id FROM item_tables)
UNION ALL SELECT id, project_id, user_id, contract_id FROM unseen_contracts
UNION ALL SELECT id, project_id, user_id, partner_id FROM unseen_partners WHERE partner_id IN (SELECT item_tables.id FROM item_tables)
    AND NOT EXISTS (SELECT 1 FROM partner_users WHERE partner_users.partner_id = unseen_partners.partner_id AND partner_users.user_id = unseen_partners.user_id);

DROP TABLE expense_details;
DROP TABLE revenue_details;
DROP TABLE contractor_payment_details;
DROP TABLE capital_movement_details;
DROP TABLE unseen_groups;
DROP TABLE unseen_contracts;
DROP TABLE unseen_partners;
DROP TABLE subgroups;
DROP TABLE item_column_sets;
DROP TABLE partner_users;
DROP TABLE partners;

-- A contract is its table, so it is rebuilt without what its table keeps, the rows naming it set aside meanwhile.
CREATE TEMP TABLE kept_contract_attachments AS SELECT contract_id, attachment_id FROM contract_attachments;
DELETE FROM contract_attachments;
CREATE TABLE contracts_new (
    id TEXT NOT NULL,
    project_id TEXT NOT NULL,
    supplier_id TEXT NOT NULL,
    value INTEGER NOT NULL,
    is_open_value INTEGER CHECK (is_open_value IN (0, 1)) NOT NULL,
    unit_price INTEGER NOT NULL,
    quantity INTEGER NOT NULL,
    notes TEXT CHECK (length(notes) <= 1000) NOT NULL,
    is_active INTEGER CHECK (is_active IN (0, 1)) NOT NULL,
    PRIMARY KEY (id),
    FOREIGN KEY (id) REFERENCES item_tables (id),
    FOREIGN KEY (project_id) REFERENCES projects (id),
    FOREIGN KEY (supplier_id) REFERENCES suppliers (id)
) STRICT;
INSERT INTO contracts_new (id, project_id, supplier_id, value, is_open_value, unit_price, quantity, notes, is_active)
SELECT id, project_id, supplier_id, value, is_open_value, unit_price, quantity, notes, is_active FROM contracts;
DROP TABLE contracts;
ALTER TABLE contracts_new RENAME TO contracts;
CREATE INDEX ix_contracts_project_id ON contracts (project_id);
CREATE INDEX ix_contracts_supplier_id ON contracts (supplier_id);
INSERT INTO contract_attachments (contract_id, attachment_id) SELECT contract_id, attachment_id FROM kept_contract_attachments;
DROP TABLE kept_contract_attachments;

-- The seven types of sheet are its two sides (R21, R27, R33), and money in and out of the capital is revenue: what came out takes away (R36).
UPDATE items SET type = CASE WHEN type < 3 THEN 0 ELSE 1 END;
DELETE FROM lk_item_type WHERE id > 1;
UPDATE lk_item_type SET name = CASE id WHEN 0 THEN 'Expenses' ELSE 'Revenue' END;
UPDATE entries SET amount = -amount WHERE kind = 3;
UPDATE entries SET kind = 2 WHERE kind > 2;
DELETE FROM lk_entry_kind WHERE id > 2;
UPDATE lk_entry_kind SET name = 'Revenue' WHERE id = 2;
UPDATE entry_attachments SET role = 2 WHERE role = 3;
DELETE FROM lk_entry_attachment_role WHERE id = 3;
UPDATE lk_entry_attachment_role SET name = 'Other' WHERE id = 2;

-- The tables a person does not see, the one answer every reader asks (#106, #184): those unticked for them, but none in a project whose users they
-- manage.
CREATE VIEW unseen_tables AS
SELECT unticked_tables.project_id, unticked_tables.user_id, unticked_tables.table_id FROM unticked_tables
WHERE NOT EXISTS (SELECT 1 FROM project_permissions WHERE project_permissions.project_id = unticked_tables.project_id
                  AND project_permissions.user_id = unticked_tables.user_id AND project_permissions.permission = 'ManageUsers');
CREATE VIEW user_projects AS
SELECT project_permissions.user_id,
       project_permissions.project_id,
       projects.name AS project_name,
       json_group_array(project_permissions.permission) AS permissions,
       COALESCE((SELECT role_name FROM project_role_names
                 WHERE project_role_names.project_id = project_permissions.project_id AND project_role_names.user_id = project_permissions.user_id), '') AS role_name,
       EXISTS (SELECT 1 FROM inactive_members
               WHERE inactive_members.project_id = project_permissions.project_id AND inactive_members.user_id = project_permissions.user_id) AS is_inactive,
       (SELECT json_group_array(table_id) FROM (
                 SELECT table_id FROM unseen_tables
                 WHERE unseen_tables.project_id = project_permissions.project_id AND unseen_tables.user_id = project_permissions.user_id
                 ORDER BY 1)) AS unseen_tables
FROM project_permissions JOIN projects ON projects.id = project_permissions.project_id
GROUP BY project_permissions.user_id, project_permissions.project_id;

-- A report issued before opens as any other (G18): its sheets' tables are one list in the sheet's order, a contract's among them, its types are
-- the two sides, and the totals of each kind of revenue and the partners' lines, which its capital's sheet says, go. No figure changes.
UPDATE periodic_reports SET snapshot = json_set(json_remove(snapshot, '$.capital', '$.vatRefunds', '$.sales', '$.otherRevenue', '$.capitalTotal', '$.partners'),
    '$.categories', json(CASE WHEN json_type(snapshot, '$.categories') IS 'array' THEN
        (SELECT json_group_array(json_set(line.value, '$.items', json((SELECT json_group_array(json_set(item.value, '$.type', 'expenses'))
            FROM json_each(line.value, '$.items') AS item)))) FROM json_each(snapshot, '$.categories') AS line) ELSE '[]' END),
    '$.revenueCategories', json(CASE WHEN json_type(snapshot, '$.revenueCategories') IS 'array' THEN
        (SELECT json_group_array(json_set(line.value, '$.items', json((SELECT json_group_array(json_set(item.value, '$.type', 'revenue'))
            FROM json_each(line.value, '$.items') AS item)))) FROM json_each(snapshot, '$.revenueCategories') AS line) ELSE '[]' END),
    '$.items', json(CASE WHEN json_type(snapshot, '$.items') IS 'array' THEN
        (SELECT json_group_array(json_set(json_remove(item.value, '$.subgroups', '$.contracts', '$.showsEveryTable'),
            '$.type', CASE WHEN item.value ->> '$.type' IN ('capital', 'sale', 'vatRefund', 'otherRevenue') THEN 'revenue' ELSE 'expenses' END,
            '$.tables', json((SELECT json_group_array(json(placed.shown)) FROM (
                SELECT json_remove(json_set(one.value, '$.kind', 'table',
                    '$.name', CASE WHEN one.value ->> '$.name' = '' THEN item.value ->> '$.itemName' ELSE one.value ->> '$.name' END), '$.sortOrder') AS shown,
                    one.value ->> '$.sortOrder' AS place
                FROM json_each(item.value, '$.subgroups') AS one
                UNION ALL
                SELECT json_remove(json_set(one.value, '$.kind', 'contract', '$.name', one.value ->> '$.contractorName',
                    '$.total', json(one.value -> '$.paymentsTotal'), '$.rows', json(one.value -> '$.payments')),
                    '$.sortOrder', '$.contractorName', '$.paymentsTotal', '$.payments'), one.value ->> '$.sortOrder'
                FROM json_each(item.value, '$.contracts') AS one
                ORDER BY 2) AS placed))))
        FROM json_each(snapshot, '$.items') AS item) ELSE '[]' END));

-- The words: of what went, what is new, and what now says something else.
CREATE TEMP TABLE gone_words AS SELECT id FROM translation_keys WHERE key IN (
    'capital.contribution', 'capital.imageTooLarge', 'capital.invalidFileType', 'capital.loadFailed', 'capital.movements',
    'capital.noMovements', 'capital.pendingEntries', 'capital.receiptAttached', 'capital.receiptHint', 'capital.total',
    'capital.withdrawal', 'categories.capitalItemExists', 'categories.changeType', 'categories.generalSubgroup',
    'categories.itemHasPartners', 'categories.itemTakesNoPurchases', 'categories.itemType', 'categories.subgroupInUse',
    'categories.subgroupName', 'categories.tableCapital', 'categories.tableContract', 'categories.tablePurchases',
    'categories.tableRevenue', 'categories.typeBoth', 'categories.typeCapital', 'categories.typeContractorPayments',
    'categories.typeOtherRevenue', 'categories.typePurchases', 'categories.typeSale', 'categories.typeVatRefund', 'columnSets.ofContracts',
    'columnSets.ofTables', 'columnSets.own', 'entries.fileBankReceipt', 'entryShare.partner', 'history.area.partners', 'history.capitalIn',
    'history.capitalOut', 'history.partner', 'history.partnerAccount', 'history.partnerChanged', 'history.partnerCreated',
    'history.partnerDeleted', 'history.thing.partner', 'history.thing.partnerLogin', 'history.thing.partnerSight',
    'history.thing.subgroup', 'history.unknownPartner', 'partners.delete', 'partners.deleteKeepsMovements', 'partners.deleteQuestion',
    'partners.deleteRemovesMyDrafts', 'partners.deleted', 'partners.draftsBy', 'partners.edit', 'partners.empty', 'partners.history',
    'partners.invalidName', 'partners.itemNotOffered', 'partners.loadFailed', 'partners.login', 'partners.loginHint',
    'partners.myDraftsNeedDeleteEntries', 'partners.name', 'partners.new', 'partners.noConnection', 'partners.noLogin',
    'partners.partnerNotDeletable', 'partners.projectFinished', 'partners.refused', 'partners.save', 'partners.title',
    'partners.unknownUser', 'partners.userTaken', 'permissions.partnerSeesOwnTable', 'projects.retrieve.part.partners',
    'reports.generalSubgroup', 'reports.partners', 'subgroups.new', 'summary.surplusWithoutSales', 'users.unknownPartner');
DELETE FROM translations WHERE translation_key_id IN (SELECT id FROM gone_words);
DELETE FROM translation_keys WHERE id IN (SELECT id FROM gone_words);
DROP TABLE gone_words;
INSERT INTO translation_keys (id, key, description) VALUES
    ('e545e4ef-0b72-467e-a024-02d9e16b004a', 'categories.changeSide', ''),
    ('4f302b5e-4562-4792-8f6f-01842cc39122', 'categories.contractHasPayments', ''),
    ('5d1949bf-e569-417f-8b20-c88415e94b56', 'categories.invalidValue', ''),
    ('a229b752-17ec-4704-9971-4b4021745a1c', 'categories.itemNotOffered', ''),
    ('70e9f528-e871-4b4b-ace3-f756894d8c64', 'categories.tableHasEntries', ''),
    ('2682b219-ae4b-40a2-bdb3-4903b0a1885b', 'categories.tableNameTaken', ''),
    ('2cc790db-4e9a-4344-ac49-5e59bff8ab80', 'categories.unknownSupplier', ''),
    ('70e5825c-8fe8-439f-84ee-e4c38eb8d330', 'history.thing.table', ''),
    ('64d63e71-a429-4f27-a1a1-6d70867244be', 'tables.add', ''),
    ('8479dd9e-c39f-4a02-a4f1-8bf809001b0d', 'tables.columnsOf', ''),
    ('734a9b85-fe0b-4599-89a9-4993762843dc', 'tables.isContract', ''),
    ('93698fa0-e107-451d-aabe-9e8a00798bc7', 'tables.name', ''),
    ('4bc18241-4c48-4a27-aaa3-16d470b30f9c', 'tables.numbered', ''),
    ('468fbb25-4069-4939-93dc-a0f0cb362882', 'tables.own', '');
INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('4310be70-ea3a-4afa-9464-7e3bde5aaec8', 'e545e4ef-0b72-467e-a024-02d9e16b004a', 'ar', 'تغيير الجانب'),
    ('da10dbb6-1edd-4470-91ca-28866accf3cb', 'e545e4ef-0b72-467e-a024-02d9e16b004a', 'en', 'Change side'),
    ('bfe45462-1c1f-46f3-af25-99646e1a9345', '4f302b5e-4562-4792-8f6f-01842cc39122', 'ar', 'لهذا العقد دفعات، فلا يتغير مقاوله ولا بنده.'),
    ('98dd0471-17aa-4189-81a8-f7824c7cebc7', '4f302b5e-4562-4792-8f6f-01842cc39122', 'en', 'This contract has payments, so its contractor and item cannot change.'),
    ('4b14817b-2938-4435-a482-700553693a24', '5d1949bf-e569-417f-8b20-c88415e94b56', 'ar', 'أدخل قيمة عقد أكبر من صفر، بخانتين عشريتين على الأكثر.'),
    ('98ea2568-c51d-441c-8842-3671bc06b31c', '5d1949bf-e569-417f-8b20-c88415e94b56', 'en', 'Enter a contract value above zero, with at most two decimals.'),
    ('0a9f1eba-e4fe-4b25-9c45-00527651c91f', 'a229b752-17ec-4704-9971-4b4021745a1c', 'ar', 'اختر بند مصروفات غير معطّل.'),
    ('fc7a43f5-d0fd-4c24-90ce-4c8f135f514d', 'a229b752-17ec-4704-9971-4b4021745a1c', 'en', 'Choose an expense item that is not disabled.'),
    ('1c62a59e-6b0d-40e2-bcc0-9172058e4b4f', '70e9f528-e871-4b4b-ace3-f756894d8c64', 'ar', 'في هذا الجدول قيود، فلا يُحذف ولا يتحوّل إلى عقد أو العكس.'),
    ('3851b138-00e2-45bd-a69c-1f5115153382', '70e9f528-e871-4b4b-ace3-f756894d8c64', 'en', 'This table has entries, so it is not removed, does not become a contract and does not stop being one.'),
    ('cf5d2daf-7e46-4844-a4ef-38b6979da42f', '2682b219-ae4b-40a2-bdb3-4903b0a1885b', 'ar', 'يوجد جدول بهذا الاسم.'),
    ('63defc39-6948-413d-b936-645b232a05b9', '2682b219-ae4b-40a2-bdb3-4903b0a1885b', 'en', 'A table with this name exists.'),
    ('28eb7074-eb62-4161-99da-e0439e520404', '2cc790db-4e9a-4344-ac49-5e59bff8ab80', 'ar', 'اختر مقاولاً من الموردين.'),
    ('bbf14b86-b2bb-41b8-bec3-5494f6ed3851', '2cc790db-4e9a-4344-ac49-5e59bff8ab80', 'en', 'Choose a contractor from the suppliers.'),
    ('350863c1-8667-48ca-beab-15794c109c1f', '70e5825c-8fe8-439f-84ee-e4c38eb8d330', 'ar', 'الجدول'),
    ('8d3cbf0f-09f3-41a8-aaf0-1efd137eafa3', '70e5825c-8fe8-439f-84ee-e4c38eb8d330', 'en', 'table'),
    ('544969e2-ae4a-4190-aae1-0e45213ec174', '64d63e71-a429-4f27-a1a1-6d70867244be', 'ar', 'إضافة جدول'),
    ('4c8e9c0a-3534-41f0-b36a-af7eb93f8544', '64d63e71-a429-4f27-a1a1-6d70867244be', 'en', 'Add table'),
    ('34cb993b-30a1-4b0b-b056-5581d19057c3', '8479dd9e-c39f-4a02-a4f1-8bf809001b0d', 'ar', 'إعداد الأعمدة'),
    ('1a950e17-94da-4075-b940-70f6c3612df8', '8479dd9e-c39f-4a02-a4f1-8bf809001b0d', 'en', 'Set up the columns'),
    ('f114af1e-944c-463d-8551-225f2fcd67cf', '734a9b85-fe0b-4599-89a9-4993762843dc', 'ar', 'عقد'),
    ('37a191b5-d4b2-4ca7-926b-a40b207f84ee', '734a9b85-fe0b-4599-89a9-4993762843dc', 'en', 'Contract'),
    ('88815bf2-9bbd-447f-80dc-850254b826f9', '93698fa0-e107-451d-aabe-9e8a00798bc7', 'ar', 'اسم الجدول'),
    ('b140d912-6464-451c-a21b-53aadd8c01d7', '93698fa0-e107-451d-aabe-9e8a00798bc7', 'en', 'Table name'),
    ('6cdc1c3b-e717-4793-80f7-fd93d8e48a01', '4bc18241-4c48-4a27-aaa3-16d470b30f9c', 'ar', 'جدول {0}'),
    ('c30db8f7-2e32-49d1-9087-129c7e0435f1', '4bc18241-4c48-4a27-aaa3-16d470b30f9c', 'en', 'Table {0}'),
    ('b912e471-3ea0-4ef7-98d9-be375ac6cef7', '468fbb25-4069-4939-93dc-a0f0cb362882', 'ar', 'أعمدة خاصة بهذا الجدول'),
    ('09ba194e-9bc1-4957-9e38-fc3aee7bdc27', '468fbb25-4069-4939-93dc-a0f0cb362882', 'en', 'Its own columns');
UPDATE translations SET value = 'في هذا البند عقد، فلا يتغيّر جانبه.' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'categories.itemHasContract');
UPDATE translations SET value = 'A contract is in this item, so its side cannot change.' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'categories.itemHasContract');
UPDATE translations SET value = 'هذا البند عليه قيود، فلا يتغيّر جانبه.' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'categories.itemHasEntries');
UPDATE translations SET value = 'This item has entries, so its side cannot change.' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'categories.itemHasEntries');
UPDATE translations SET value = 'الأعمدة: {0} · الجداول: {1}' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'columnSets.counts');
UPDATE translations SET value = 'Columns: {0} · Tables: {1}' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'columnSets.counts');
UPDATE translations SET value = 'تستخدمها جداول. اختر لها مجموعة أخرى أولًا.' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'columnSets.setInUse');
UPDATE translations SET value = 'Tables use it. Give them another set first.' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'columnSets.setInUse');
UPDATE translations SET value = 'حذف «{0}»؟ يُحذف من الجداول ({1})، وتُحذف قيمته من القيود ({2}). يبقى ما كان في السجل.' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'columns.removeValues');
UPDATE translations SET value = 'Remove {0}? It goes from {1} tables and its value from {2} entries. History keeps them.' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'columns.removeValues');
UPDATE translations SET value = 'اختر بند مصروفات غير معطّل.' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'contracts.itemNotOffered');
UPDATE translations SET value = 'Choose an expense item that is not disabled.' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'contracts.itemNotOffered');
UPDATE translations SET value = 'التصنيفات والبنود والجداول والأعمدة.' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'permissions.manageStructureHint');
UPDATE translations SET value = 'Categories, items, tables and columns.' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'permissions.manageStructureHint');
UPDATE translations SET value = 'يُصدر التقرير الدوري ويأخذ ملف Excel وPDF لكل تقرير.' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'permissions.generateReportsHint');
UPDATE translations SET value = 'Issues the periodic report and takes every report''s Excel and PDF.' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'permissions.generateReportsHint');
UPDATE translations SET value = 'يأخذ أرشيف المشروع كاملًا ويسترجعه فوقه، ويحمّل ملف مشروع من Excel. في الأرشيف كل شيء، ومنه كل الجداول والسجل.' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'permissions.manageProjectFilesHint');
UPDATE translations SET value = 'Takes the whole project''s archive and retrieves it over the project, and loads a project file from Excel. The archive holds everything, every table and the history included.' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'permissions.manageProjectFilesHint');
UPDATE translations SET value = 'طرق الدفع ونسبة الضريبة والحسابات والموردون والعقود.' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'permissions.manageSettingsHint');
UPDATE translations SET value = 'Payment methods, VAT rate, accounts, suppliers and contracts.' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'permissions.manageSettingsHint');
UPDATE translations SET value = 'الإيرادات والمطابقة.' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'permissions.moveMoneyHint');
UPDATE translations SET value = 'Revenue and reconciling.' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'permissions.moveMoneyHint');
UPDATE translations SET value = 'يشمل المعتمد الآن ولا يتغير بعد إصداره. والقيود المنتظرة للاعتماد ({0}) تظهر منفصلة: المصروفات في سطر، والإيرادات في سطر.' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'reports.issueExplain');
UPDATE translations SET value = 'It holds what is approved now and never changes. Entries waiting for approval ({0}) show apart: expenses on one line, revenue on another.' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'reports.issueExplain');
UPDATE translations SET value = 'إيرادات بانتظار الاعتماد' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'reports.pendingRevenue');
UPDATE translations SET value = 'Revenue waiting for approval' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'reports.pendingRevenue');

-- +goose Down
SELECT 1;
