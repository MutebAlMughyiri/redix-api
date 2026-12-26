-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- Partners' equity (redix-api #226): «رأس المال» and «توزيعات الأرباح» built into every approved project on a third side, each partner's table
-- in «توزيعات الأرباح» naming their capital table, and the table percentages mark (AC-46.9) gone (D0, D2, D11).

-- One side for items and main categories, as lk_side names it, 0 expenses and 1 revenue, and for an item 2 partners' equity, which holds the two
-- built-in items and nothing else: the side was an item's type and a category's is_revenue (findings row 610). A category stays of expenses or
-- revenue, as is_revenue's own check keeps it.
ALTER TABLE lk_item_type RENAME TO lk_side;
DROP INDEX ak_lk_item_type_name;
CREATE UNIQUE INDEX ak_lk_side_name ON lk_side (name);
INSERT INTO lk_side (id, name) VALUES (2, 'PartnersEquity');
ALTER TABLE items RENAME COLUMN type TO side;
ALTER TABLE categories RENAME COLUMN is_revenue TO side;

-- Which built-in item an item is, 1 capital and 2 profit distributions, 0 for every item the owner adds; an item is on the partners' side exactly
-- when it is built in, and a project holds each built-in item once.
ALTER TABLE items ADD COLUMN built_in INTEGER NOT NULL DEFAULT 0 CHECK (built_in IN (0, 1, 2) AND (built_in = 0) = (side <> 2));
CREATE UNIQUE INDEX ix_items_project_id_built_in ON items (project_id, built_in) WHERE built_in <> 0;

-- A partner's table in «توزيعات الأرباح» and the capital table it is for, one each (D2, D6); a capital table so named cannot be removed (G3).
CREATE TABLE distribution_tables (
    table_id TEXT NOT NULL,
    capital_table_id TEXT NOT NULL,
    PRIMARY KEY (table_id),
    FOREIGN KEY (table_id) REFERENCES item_tables (id) ON DELETE CASCADE,
    FOREIGN KEY (capital_table_id) REFERENCES item_tables (id)
) STRICT;
CREATE UNIQUE INDEX ix_distribution_tables_capital_table_id ON distribution_tables (capital_table_id);

-- A partners' equity entry, capital paid in or a distribution taken out as «سحب مبلغ»: money of the partners, never revenue (R4).
INSERT INTO lk_entry_kind (id, name) VALUES (3, 'PartnersEquity');

-- The words the two built-in items are named by, and the third side's.
INSERT INTO translation_keys (id, key, description) VALUES
    ('0194f6a1-3c2e-7d10-8a41-5b6c7d8e9f01', 'items.capital', ''),
    ('0194f6a1-3c2e-7d10-8a41-5b6c7d8e9f02', 'items.distributions', ''),
    ('0194f6a1-3c2e-7d10-8a41-5b6c7d8e9f03', 'categories.sidePartnersEquity', '');

INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('0194f6a1-3c2e-7d10-8a42-5b6c7d8e9f01', (SELECT id FROM translation_keys WHERE key = 'items.capital'), 'ar', 'رأس المال'),
    ('0194f6a1-3c2e-7d10-8a42-5b6c7d8e9f02', (SELECT id FROM translation_keys WHERE key = 'items.capital'), 'en', 'Capital'),
    ('0194f6a1-3c2e-7d10-8a42-5b6c7d8e9f03', (SELECT id FROM translation_keys WHERE key = 'items.distributions'), 'ar', 'توزيعات الأرباح'),
    ('0194f6a1-3c2e-7d10-8a42-5b6c7d8e9f04', (SELECT id FROM translation_keys WHERE key = 'items.distributions'), 'en', 'Profit distributions'),
    ('0194f6a1-3c2e-7d10-8a42-5b6c7d8e9f05', (SELECT id FROM translation_keys WHERE key = 'categories.sidePartnersEquity'), 'ar', 'حقوق الشركاء'),
    ('0194f6a1-3c2e-7d10-8a42-5b6c7d8e9f06', (SELECT id FROM translation_keys WHERE key = 'categories.sidePartnersEquity'), 'en', 'Partners'' equity');

-- Each approved project's item marked for table percentages, the first of them in its order, becomes its built-in capital, standing alone under the
-- word's name; a main category it alone was in is left holding nothing, and goes (D11). qa held one such item in each of two projects.
CREATE TABLE marked_capital (
    item_id TEXT NOT NULL,
    category_id TEXT NOT NULL,
    PRIMARY KEY (item_id)
) STRICT;
INSERT INTO marked_capital (item_id, category_id)
SELECT items.id, COALESCE(item_categories.category_id, '') FROM items
    JOIN projects ON projects.id = items.project_id
    LEFT JOIN item_categories ON item_categories.item_id = items.id
WHERE projects.status IN (0, 1) AND items.shows_table_percentages = 1
    AND NOT EXISTS (SELECT 1 FROM items earlier WHERE earlier.project_id = items.project_id AND earlier.shows_table_percentages = 1
                    AND (earlier.sort_order, earlier.id) < (items.sort_order, items.id));
DELETE FROM item_categories WHERE item_id IN (SELECT item_id FROM marked_capital);
DELETE FROM categories WHERE id IN (SELECT category_id FROM marked_capital)
    AND NOT EXISTS (SELECT 1 FROM item_categories WHERE item_categories.category_id = categories.id);
UPDATE items SET side = 2, built_in = 1, sort_order = 0, is_active = 1,
    name = (SELECT value FROM translations JOIN translation_keys ON translation_keys.id = translations.translation_key_id
            WHERE translation_keys.key = 'items.capital' AND translations.language = 'ar')
WHERE id IN (SELECT item_id FROM marked_capital);
DROP TABLE marked_capital;

-- Every other approved project's capital, and every approved project's distributions, with no table yet, as project approval adds them (D0).
INSERT INTO items (id, project_id, name, side, sort_order, is_active, shows_table_percentages, built_in)
SELECT lower(hex(randomblob(4)) || '-' || hex(randomblob(2)) || '-7' || substr(hex(randomblob(2)), 2) || '-8' || substr(hex(randomblob(2)), 2) || '-' || hex(randomblob(6))),
       projects.id, words.value, 2, words.place, 1, 0, words.built_in
FROM projects
    JOIN (SELECT translations.value, 0 AS place, 1 AS built_in FROM translations JOIN translation_keys ON translation_keys.id = translations.translation_key_id
          WHERE translation_keys.key = 'items.capital' AND translations.language = 'ar'
          UNION ALL
          SELECT translations.value, 1, 2 FROM translations JOIN translation_keys ON translation_keys.id = translations.translation_key_id
          WHERE translation_keys.key = 'items.distributions' AND translations.language = 'ar') AS words
WHERE projects.status IN (0, 1)
    AND NOT EXISTS (SELECT 1 FROM items WHERE items.project_id = projects.id AND items.built_in = words.built_in);

-- The capital's entries become partners' equity entries, so revenue holds no capital and the surplus keeps its figure (R4, R10).
UPDATE entries SET kind = 3
WHERE kind = 2 AND id IN (SELECT entry_tables.entry_id FROM entry_tables JOIN item_tables ON item_tables.id = entry_tables.table_id
                          JOIN items ON items.id = item_tables.item_id WHERE items.built_in = 1);

-- The mark is gone: the built-in capital alone shows each table's share (R7).
ALTER TABLE items DROP COLUMN shows_table_percentages;
DELETE FROM translations WHERE translation_key_id IN
    (SELECT id FROM translation_keys WHERE key IN ('categories.tablePercentages', 'projectWorkbook.showsTablePercentages'));
DELETE FROM translation_keys WHERE key IN ('categories.tablePercentages', 'projectWorkbook.showsTablePercentages');

-- Two permissions of their own, «تسجيل حقوق الشركاء» and «يرى حقوق الشركاء», given to whoever records or sees the revenue (D9, R11).
-- project_permissions is rebuilt with them in its CHECK, as SQLite cannot change a CHECK in place, and the two views reading it with it.
DROP VIEW user_projects;
DROP VIEW unseen_tables;
CREATE TABLE project_permissions_new (
    id TEXT NOT NULL,
    project_id TEXT NOT NULL,
    user_id TEXT NOT NULL,
    permission TEXT CHECK (length(permission) <= 30) NOT NULL,
    PRIMARY KEY (id),
    FOREIGN KEY (project_id) REFERENCES projects (id),
    FOREIGN KEY (user_id) REFERENCES users (id),
    CHECK (permission IN ('ReadProject', 'SeeSummary', 'SeeOthersEntries', 'RecordEntries', 'RecordRevenue', 'SendEntries', 'DescribeEntries',
        'AttachInvoices', 'ManageAnyEntry', 'DeleteEntries', 'RemoveApprovedEntries', 'RestoreEntries', 'SeeApprovals', 'ApproveEntries',
        'RejectEntries', 'SeeApprovalHistory', 'SeeAccounts', 'SeeAccountHistory', 'AddAccounts', 'EditAccounts', 'DisableAccounts',
        'DeleteAccounts', 'TransferMoney', 'ReconcileAccounts', 'ChargeAnyAccount', 'SeeSuppliers', 'AddSupplier', 'EditSuppliers',
        'DisableSuppliers', 'ApproveSuppliers', 'SeeContracts', 'AddContracts', 'EditContracts', 'DisableContracts', 'AttachContractDocuments',
        'SeeExpenses', 'SeeRevenue', 'SeeItemReports', 'SeeContractReports', 'SeeReports', 'GenerateReports', 'DownloadReports', 'SeeVat',
        'DownloadVatStatement', 'SeeProjectHistory', 'SeeUsers', 'AddUsers', 'EditUsers', 'GrantPermissions', 'TickTables', 'NameRoles',
        'DisableUsers', 'SeePermissionRequests', 'ApprovePermissionRequests', 'RejectPermissionRequests', 'SeeJoinRequests', 'ApproveJoinRequests',
        'RejectJoinRequests', 'SeeStructure', 'AddCategories', 'EditCategories', 'DisableCategories', 'DeleteCategories', 'AddItems', 'EditItems',
        'DisableItems', 'AddTables', 'EditTables', 'DeleteTables', 'AddColumns', 'EditColumns', 'DeleteColumns', 'SeePaymentMethods',
        'AddPaymentMethods', 'EditPaymentMethods', 'DisablePaymentMethods', 'DeletePaymentMethods', 'EditProject', 'AddUnits', 'EditUnits',
        'DeleteUnits', 'CloseProject', 'SeeDocuments', 'AddDocuments', 'DeleteDocuments', 'ExportProjectFile', 'ImportProjectFile',
        'ArchiveProject', 'RetrieveProject', 'RecordPartnersEquity', 'SeePartnersEquity'))
) STRICT;
INSERT INTO project_permissions_new (id, project_id, user_id, permission)
SELECT id, project_id, user_id, permission FROM project_permissions;
INSERT INTO project_permissions_new (id, project_id, user_id, permission)
SELECT lower(hex(randomblob(4)) || '-' || hex(randomblob(2)) || '-7' || substr(hex(randomblob(2)), 2) || '-8' || substr(hex(randomblob(2)), 2) || '-' || hex(randomblob(6))),
       project_id, user_id, CASE permission WHEN 'RecordRevenue' THEN 'RecordPartnersEquity' ELSE 'SeePartnersEquity' END
FROM project_permissions WHERE permission IN ('RecordRevenue', 'SeeRevenue');
DROP TABLE project_permissions;
ALTER TABLE project_permissions_new RENAME TO project_permissions;
CREATE UNIQUE INDEX ix_project_permissions_project_id_user_id_permission ON project_permissions (project_id, user_id, permission);
CREATE INDEX ix_project_permissions_user_id ON project_permissions (user_id);
CREATE VIEW unseen_tables AS
SELECT unticked_tables.project_id, unticked_tables.user_id, unticked_tables.table_id FROM unticked_tables
WHERE NOT EXISTS (SELECT 1 FROM project_permissions WHERE project_permissions.project_id = unticked_tables.project_id
                  AND project_permissions.user_id = unticked_tables.user_id AND project_permissions.permission = 'TickTables');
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

INSERT INTO translation_keys (id, key, description) VALUES
    ('0194f6a1-3c2e-7d10-8a41-5b6c7d8e9f04', 'permissions.recordPartnersEquity', ''),
    ('0194f6a1-3c2e-7d10-8a41-5b6c7d8e9f05', 'permissions.recordPartnersEquityHint', ''),
    ('0194f6a1-3c2e-7d10-8a41-5b6c7d8e9f06', 'permissions.seePartnersEquity', ''),
    ('0194f6a1-3c2e-7d10-8a41-5b6c7d8e9f07', 'permissions.seePartnersEquityHint', '');

INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('0194f6a1-3c2e-7d10-8a42-5b6c7d8e9f07', (SELECT id FROM translation_keys WHERE key = 'permissions.recordPartnersEquity'), 'ar', 'تسجيل حقوق الشركاء'),
    ('0194f6a1-3c2e-7d10-8a42-5b6c7d8e9f08', (SELECT id FROM translation_keys WHERE key = 'permissions.recordPartnersEquity'), 'en', 'Record partners'' equity'),
    ('0194f6a1-3c2e-7d10-8a42-5b6c7d8e9f09', (SELECT id FROM translation_keys WHERE key = 'permissions.recordPartnersEquityHint'), 'ar', 'يُدخل رأس المال وتوزيعات الأرباح ويعدّل ما أدخله منها.'),
    ('0194f6a1-3c2e-7d10-8a42-5b6c7d8e9f10', (SELECT id FROM translation_keys WHERE key = 'permissions.recordPartnersEquityHint'), 'en', 'Enters capital and profit distributions and changes what they entered.'),
    ('0194f6a1-3c2e-7d10-8a42-5b6c7d8e9f11', (SELECT id FROM translation_keys WHERE key = 'permissions.seePartnersEquity'), 'ar', 'يرى حقوق الشركاء'),
    ('0194f6a1-3c2e-7d10-8a42-5b6c7d8e9f12', (SELECT id FROM translation_keys WHERE key = 'permissions.seePartnersEquity'), 'en', 'See partners'' equity'),
    ('0194f6a1-3c2e-7d10-8a42-5b6c7d8e9f13', (SELECT id FROM translation_keys WHERE key = 'permissions.seePartnersEquityHint'), 'ar', 'شاشتا رأس المال وتوزيعات الأرباح.'),
    ('0194f6a1-3c2e-7d10-8a42-5b6c7d8e9f14', (SELECT id FROM translation_keys WHERE key = 'permissions.seePartnersEquityHint'), 'en', 'The Capital and Profit distributions screens.');

-- The words of the built-in items' refusals, a partner's lines, the summary's net profit and what waits of the partners' equity.
INSERT INTO translation_keys (id, key, description) VALUES
    ('0194f6a1-3c2e-7d10-8a41-5b6c7d8e9f08', 'categories.builtInItem', ''),
    ('0194f6a1-3c2e-7d10-8a41-5b6c7d8e9f09', 'categories.partnersEquitySide', ''),
    ('0194f6a1-3c2e-7d10-8a41-5b6c7d8e9f10', 'categories.invalidCapitalTable', ''),
    ('0194f6a1-3c2e-7d10-8a41-5b6c7d8e9f11', 'categories.capitalTableTaken', ''),
    ('0194f6a1-3c2e-7d10-8a41-5b6c7d8e9f12', 'categories.capitalTableNamed', ''),
    ('0194f6a1-3c2e-7d10-8a41-5b6c7d8e9f13', 'tables.capitalTable', ''),
    ('0194f6a1-3c2e-7d10-8a41-5b6c7d8e9f14', 'summary.netProfit', ''),
    ('0194f6a1-3c2e-7d10-8a41-5b6c7d8e9f15', 'reports.pendingPartnersEquity', ''),
    ('0194f6a1-3c2e-7d10-8a41-5b6c7d8e9f16', 'reports.partnerShare', ''),
    ('0194f6a1-3c2e-7d10-8a41-5b6c7d8e9f17', 'reports.profitRate', ''),
    ('0194f6a1-3c2e-7d10-8a41-5b6c7d8e9f18', 'reports.profit', ''),
    ('0194f6a1-3c2e-7d10-8a41-5b6c7d8e9f19', 'reports.due', ''),
    ('0194f6a1-3c2e-7d10-8a41-5b6c7d8e9f20', 'reports.overdrawn', ''),
    ('0194f6a1-3c2e-7d10-8a41-5b6c7d8e9f21', 'projectWorkbook.capitalTable', '');

INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('0194f6a1-3c2e-7d10-8a42-5b6c7d8e9f15', (SELECT id FROM translation_keys WHERE key = 'categories.builtInItem'), 'ar', 'لا يتغيّر البند المدمج إلا بجداوله.'),
    ('0194f6a1-3c2e-7d10-8a42-5b6c7d8e9f16', (SELECT id FROM translation_keys WHERE key = 'categories.builtInItem'), 'en', 'A built-in item changes only by its tables.'),
    ('0194f6a1-3c2e-7d10-8a42-5b6c7d8e9f17', (SELECT id FROM translation_keys WHERE key = 'categories.partnersEquitySide'), 'ar', 'حقوق الشركاء للبندين المدمجين وحدهما.'),
    ('0194f6a1-3c2e-7d10-8a42-5b6c7d8e9f18', (SELECT id FROM translation_keys WHERE key = 'categories.partnersEquitySide'), 'en', 'Partners'' equity holds the two built-in items alone.'),
    ('0194f6a1-3c2e-7d10-8a42-5b6c7d8e9f19', (SELECT id FROM translation_keys WHERE key = 'categories.invalidCapitalTable'), 'ar', 'اختر جدول الشريك في «رأس المال».'),
    ('0194f6a1-3c2e-7d10-8a42-5b6c7d8e9f20', (SELECT id FROM translation_keys WHERE key = 'categories.invalidCapitalTable'), 'en', 'Choose the partner''s table in Capital.'),
    ('0194f6a1-3c2e-7d10-8a42-5b6c7d8e9f21', (SELECT id FROM translation_keys WHERE key = 'categories.capitalTableTaken'), 'ar', 'لهذا الشريك جدول في «توزيعات الأرباح».'),
    ('0194f6a1-3c2e-7d10-8a42-5b6c7d8e9f22', (SELECT id FROM translation_keys WHERE key = 'categories.capitalTableTaken'), 'en', 'This partner already has a table in Profit distributions.'),
    ('0194f6a1-3c2e-7d10-8a42-5b6c7d8e9f23', (SELECT id FROM translation_keys WHERE key = 'categories.capitalTableNamed'), 'ar', 'لهذا الجدول جدول شريك في «توزيعات الأرباح».'),
    ('0194f6a1-3c2e-7d10-8a42-5b6c7d8e9f24', (SELECT id FROM translation_keys WHERE key = 'categories.capitalTableNamed'), 'en', 'This table has a partner''s table in Profit distributions.'),
    ('0194f6a1-3c2e-7d10-8a42-5b6c7d8e9f25', (SELECT id FROM translation_keys WHERE key = 'tables.capitalTable'), 'ar', 'جدول رأس المال'),
    ('0194f6a1-3c2e-7d10-8a42-5b6c7d8e9f26', (SELECT id FROM translation_keys WHERE key = 'tables.capitalTable'), 'en', 'Capital table'),
    ('0194f6a1-3c2e-7d10-8a42-5b6c7d8e9f27', (SELECT id FROM translation_keys WHERE key = 'summary.netProfit'), 'ar', 'صافي الربح'),
    ('0194f6a1-3c2e-7d10-8a42-5b6c7d8e9f28', (SELECT id FROM translation_keys WHERE key = 'summary.netProfit'), 'en', 'Net profit'),
    ('0194f6a1-3c2e-7d10-8a42-5b6c7d8e9f29', (SELECT id FROM translation_keys WHERE key = 'reports.pendingPartnersEquity'), 'ar', 'حقوق الشركاء بانتظار الاعتماد'),
    ('0194f6a1-3c2e-7d10-8a42-5b6c7d8e9f30', (SELECT id FROM translation_keys WHERE key = 'reports.pendingPartnersEquity'), 'en', 'Partners'' equity waiting for approval'),
    ('0194f6a1-3c2e-7d10-8a42-5b6c7d8e9f31', (SELECT id FROM translation_keys WHERE key = 'reports.partnerShare'), 'ar', 'نسبة الشريك'),
    ('0194f6a1-3c2e-7d10-8a42-5b6c7d8e9f32', (SELECT id FROM translation_keys WHERE key = 'reports.partnerShare'), 'en', 'Partner''s share'),
    ('0194f6a1-3c2e-7d10-8a42-5b6c7d8e9f33', (SELECT id FROM translation_keys WHERE key = 'reports.profitRate'), 'ar', 'نسبة الربح'),
    ('0194f6a1-3c2e-7d10-8a42-5b6c7d8e9f34', (SELECT id FROM translation_keys WHERE key = 'reports.profitRate'), 'en', 'Profit rate'),
    ('0194f6a1-3c2e-7d10-8a42-5b6c7d8e9f35', (SELECT id FROM translation_keys WHERE key = 'reports.profit'), 'ar', 'الربح'),
    ('0194f6a1-3c2e-7d10-8a42-5b6c7d8e9f36', (SELECT id FROM translation_keys WHERE key = 'reports.profit'), 'en', 'Profit'),
    ('0194f6a1-3c2e-7d10-8a42-5b6c7d8e9f37', (SELECT id FROM translation_keys WHERE key = 'reports.due'), 'ar', 'المستحقات'),
    ('0194f6a1-3c2e-7d10-8a42-5b6c7d8e9f38', (SELECT id FROM translation_keys WHERE key = 'reports.due'), 'en', 'Due'),
    ('0194f6a1-3c2e-7d10-8a42-5b6c7d8e9f39', (SELECT id FROM translation_keys WHERE key = 'reports.overdrawn'), 'ar', 'أُخذ أكثر من المستحق'),
    ('0194f6a1-3c2e-7d10-8a42-5b6c7d8e9f40', (SELECT id FROM translation_keys WHERE key = 'reports.overdrawn'), 'en', 'Took more than is due'),
    ('0194f6a1-3c2e-7d10-8a42-5b6c7d8e9f41', (SELECT id FROM translation_keys WHERE key = 'projectWorkbook.capitalTable'), 'ar', 'جدول رأس المال'),
    ('0194f6a1-3c2e-7d10-8a42-5b6c7d8e9f42', (SELECT id FROM translation_keys WHERE key = 'projectWorkbook.capitalTable'), 'en', 'Capital table');

-- +goose Down
SELECT 1;
