-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- A column says what it holds, and an entry is read from its columns, never from their names (redix-api #193 R15). A project keeps named sets of
-- columns, each item pointing at one for its tables and one for its contracts (R11), and lists of its own whose choices carry a sign (R9); a
-- set's column holds one of lk_column_holds, the date and the amount once in every set (R7). An item is the project's, standing alone in the
-- summary or in a main category of its side (R18, R19). An entry's account, method and supplier are rows of their own, so an entry without one
-- has no row (R8). The templates, the default columns and a registration's choice of structure go (R12, R14). Every instance starts fresh, so
-- nothing is converted (D15): an instance still holding entries or items is refused here by the foreign keys on the tables dropped.
DROP VIEW entry_tables;
DROP TABLE entries;
DROP TABLE purchase_details;
DROP TABLE expense_details;
DROP TABLE project_structure_sources;
DROP TABLE item_columns;
DROP TABLE default_columns;
DROP TABLE lk_column_data_type;
DELETE FROM subgroups WHERE item_id IN (SELECT items.id FROM items JOIN categories ON categories.id = items.category_id
    JOIN projects ON projects.id = categories.project_id WHERE projects.is_template = 1);
DELETE FROM items WHERE category_id IN (SELECT categories.id FROM categories JOIN projects ON projects.id = categories.project_id WHERE projects.is_template = 1);
DELETE FROM categories WHERE project_id IN (SELECT id FROM projects WHERE is_template = 1);
DELETE FROM project_permissions WHERE project_id IN (SELECT id FROM projects WHERE is_template = 1);
DROP TABLE templates;
DELETE FROM projects WHERE is_template = 1;
ALTER TABLE projects DROP COLUMN is_template;
DROP TABLE items;

ALTER TABLE categories ADD COLUMN is_revenue INTEGER CHECK (is_revenue IN (0, 1)) NOT NULL DEFAULT 0;
CREATE TABLE items (
    id TEXT NOT NULL,
    project_id TEXT NOT NULL,
    name TEXT CHECK (length(name) <= 100) NOT NULL,
    type INTEGER NOT NULL,
    sort_order INTEGER NOT NULL,
    is_active INTEGER CHECK (is_active IN (0, 1)) NOT NULL,
    shows_table_percentages INTEGER CHECK (shows_table_percentages IN (0, 1)) NOT NULL,
    PRIMARY KEY (id),
    FOREIGN KEY (project_id) REFERENCES projects (id),
    FOREIGN KEY (type) REFERENCES lk_item_type (id)
) STRICT;
CREATE INDEX ix_items_project_id ON items (project_id);
CREATE INDEX ix_items_type ON items (type);
CREATE TABLE item_categories (
    item_id TEXT NOT NULL,
    category_id TEXT NOT NULL,
    PRIMARY KEY (item_id),
    FOREIGN KEY (item_id) REFERENCES items (id),
    FOREIGN KEY (category_id) REFERENCES categories (id)
) STRICT;
CREATE INDEX ix_item_categories_category_id ON item_categories (category_id);

CREATE TABLE lists (
    id TEXT NOT NULL,
    project_id TEXT NOT NULL,
    name TEXT CHECK (length(name) <= 100) NOT NULL,
    sort_order INTEGER NOT NULL,
    PRIMARY KEY (id),
    FOREIGN KEY (project_id) REFERENCES projects (id)
) STRICT;
CREATE UNIQUE INDEX ix_lists_project_id_name ON lists (project_id, name);
CREATE TABLE list_choices (
    id TEXT NOT NULL,
    list_id TEXT NOT NULL,
    name TEXT CHECK (length(name) <= 100) NOT NULL,
    sign INTEGER CHECK (sign IN (0, 1, 2)) NOT NULL,
    sort_order INTEGER NOT NULL,
    is_offered INTEGER CHECK (is_offered IN (0, 1)) NOT NULL,
    PRIMARY KEY (id),
    FOREIGN KEY (list_id) REFERENCES lists (id)
) STRICT;
CREATE UNIQUE INDEX ix_list_choices_list_id_name ON list_choices (list_id, name);

CREATE TABLE lk_column_holds (
    id INTEGER NOT NULL,
    name TEXT CHECK (length(name) <= 30) NOT NULL,
    PRIMARY KEY (id)
) STRICT;
CREATE UNIQUE INDEX ak_lk_column_holds_name ON lk_column_holds (name);
INSERT INTO lk_column_holds (id, name) VALUES (0, 'Text'), (1, 'Number'), (2, 'Money'), (3, 'Date'), (4, 'List'), (5, 'EntryDate'), (6, 'EntryAmount'),
    (7, 'Description'), (8, 'Supplier'), (9, 'Account'), (10, 'PaymentMethod'), (11, 'Agreement'), (12, 'File');
CREATE TABLE column_sets (
    id TEXT NOT NULL,
    project_id TEXT NOT NULL,
    name TEXT CHECK (length(name) <= 100) NOT NULL,
    sort_order INTEGER NOT NULL,
    PRIMARY KEY (id),
    FOREIGN KEY (project_id) REFERENCES projects (id)
) STRICT;
CREATE UNIQUE INDEX ix_column_sets_project_id_name ON column_sets (project_id, name);
CREATE TABLE set_columns (
    id TEXT NOT NULL,
    set_id TEXT NOT NULL,
    key TEXT CHECK (length(key) <= 50) NOT NULL,
    name TEXT CHECK (length(name) <= 100) NOT NULL,
    holds INTEGER NOT NULL,
    is_required INTEGER CHECK (is_required IN (0, 1)) NOT NULL,
    show_in_reports INTEGER CHECK (show_in_reports IN (0, 1)) NOT NULL,
    sort_order INTEGER NOT NULL,
    PRIMARY KEY (id),
    FOREIGN KEY (set_id) REFERENCES column_sets (id),
    FOREIGN KEY (holds) REFERENCES lk_column_holds (id)
) STRICT;
CREATE UNIQUE INDEX ix_set_columns_set_id_key ON set_columns (set_id, key);
CREATE UNIQUE INDEX ix_set_columns_set_id_name ON set_columns (set_id, name);
CREATE UNIQUE INDEX ix_set_columns_set_id_holds ON set_columns (set_id, holds) WHERE holds > 4;
CREATE INDEX ix_set_columns_holds ON set_columns (holds);
CREATE TABLE column_lists (
    column_id TEXT NOT NULL,
    list_id TEXT NOT NULL,
    PRIMARY KEY (column_id),
    FOREIGN KEY (column_id) REFERENCES set_columns (id),
    FOREIGN KEY (list_id) REFERENCES lists (id)
) STRICT;
CREATE INDEX ix_column_lists_list_id ON column_lists (list_id);
CREATE TABLE item_column_sets (
    item_id TEXT NOT NULL,
    is_contracts INTEGER CHECK (is_contracts IN (0, 1)) NOT NULL,
    set_id TEXT NOT NULL,
    PRIMARY KEY (item_id, is_contracts),
    FOREIGN KEY (item_id) REFERENCES items (id),
    FOREIGN KEY (set_id) REFERENCES column_sets (id)
) STRICT;
CREATE INDEX ix_item_column_sets_set_id ON item_column_sets (set_id);

CREATE TABLE entries (
    id TEXT NOT NULL,
    project_id TEXT NOT NULL,
    kind INTEGER NOT NULL,
    status INTEGER NOT NULL,
    entry_date TEXT NOT NULL,
    amount INTEGER NOT NULL,
    description TEXT CHECK (length(description) <= 2000) NOT NULL,
    created_by_user_id TEXT NOT NULL,
    created_at TEXT NOT NULL,
    approved_at TEXT NOT NULL,
    column_values TEXT CHECK (json_valid(column_values)) NOT NULL DEFAULT '{}',
    number INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (id),
    FOREIGN KEY (kind) REFERENCES lk_entry_kind (id),
    FOREIGN KEY (status) REFERENCES lk_entry_status (id),
    FOREIGN KEY (project_id) REFERENCES projects (id),
    FOREIGN KEY (created_by_user_id) REFERENCES users (id)
) STRICT;
CREATE INDEX ix_entries_created_by_user_id ON entries (created_by_user_id);
CREATE INDEX ix_entries_kind ON entries (kind);
CREATE UNIQUE INDEX ix_entries_project_id_number ON entries (project_id, number);
CREATE INDEX ix_entries_status ON entries (status);
CREATE INDEX ix_entries_project_id_created_at_number ON entries (project_id, created_at, number);
CREATE INDEX ix_entries_project_id_status_created_at_number ON entries (project_id, status, created_at, number, kind, amount, id);
CREATE TABLE expense_details (
    entry_id TEXT NOT NULL,
    item_id TEXT NOT NULL,
    subgroup_id TEXT NOT NULL,
    PRIMARY KEY (entry_id),
    FOREIGN KEY (entry_id) REFERENCES entries (id),
    FOREIGN KEY (item_id) REFERENCES items (id),
    FOREIGN KEY (subgroup_id) REFERENCES subgroups (id)
) STRICT;
CREATE INDEX ix_expense_details_item_id ON expense_details (item_id);
CREATE INDEX ix_expense_details_subgroup_id ON expense_details (subgroup_id);
CREATE TABLE entry_accounts (
    entry_id TEXT NOT NULL,
    account_id TEXT NOT NULL,
    PRIMARY KEY (entry_id),
    FOREIGN KEY (entry_id) REFERENCES entries (id),
    FOREIGN KEY (account_id) REFERENCES accounts (id)
) STRICT;
CREATE INDEX ix_entry_accounts_account_id ON entry_accounts (account_id);
CREATE TABLE entry_payment_methods (
    entry_id TEXT NOT NULL,
    payment_method_id TEXT NOT NULL,
    PRIMARY KEY (entry_id),
    FOREIGN KEY (entry_id) REFERENCES entries (id),
    FOREIGN KEY (payment_method_id) REFERENCES payment_methods (id)
) STRICT;
CREATE INDEX ix_entry_payment_methods_payment_method_id ON entry_payment_methods (payment_method_id);
CREATE TABLE entry_suppliers (
    entry_id TEXT NOT NULL,
    supplier_id TEXT NOT NULL,
    PRIMARY KEY (entry_id),
    FOREIGN KEY (entry_id) REFERENCES entries (id),
    FOREIGN KEY (supplier_id) REFERENCES suppliers (id)
) STRICT;
CREATE INDEX ix_entry_suppliers_supplier_id ON entry_suppliers (supplier_id);
CREATE VIEW entry_tables AS
SELECT entry_id, contract_id AS table_id FROM contractor_payment_details
UNION ALL
SELECT entry_id, subgroup_id FROM expense_details WHERE entry_id NOT IN (SELECT entry_id FROM contractor_payment_details)
UNION ALL
SELECT entry_id, subgroup_id FROM revenue_details
UNION ALL
SELECT entry_id, partner_id FROM capital_movement_details;

-- The words: of what went, what is new, and what now says something else.
DELETE FROM translations WHERE translation_key_id IN (SELECT id FROM translation_keys WHERE key LIKE 'templates.%' OR key IN (
    'columns.template', 'columns.templateOnly', 'columns.thisItem', 'columns.applyQuestion',
    'columns.applyExplain', 'columns.applyToAll', 'columns.core', 'columns.coreColumn',
    'columns.custom', 'columns.invalidOptions', 'columns.invalidDataType', 'columns.revenueTakesNoColumns',
    'columns.newChoices', 'columns.type', 'columns.typeAmount', 'columns.signPlus',
    'columns.signMinus', 'columns.signNone', 'columns.removeQuestion', 'projects.structureSource',
    'projects.defaultTemplate', 'projects.loadFile', 'projects.loadFileConfirm', 'history.thing.defaultColumn',
    'history.thing.template', 'attachments.invoicePhoto', 'capital.receiptHint', 'contractorPayments.kind',
    'contractorPayments.receipt', 'expenses.paidFrom', 'revenue.file', 'projects.unknownSource'));
DELETE FROM translation_keys WHERE key LIKE 'templates.%' OR key IN (
    'columns.template', 'columns.templateOnly', 'columns.thisItem', 'columns.applyQuestion',
    'columns.applyExplain', 'columns.applyToAll', 'columns.core', 'columns.coreColumn',
    'columns.custom', 'columns.invalidOptions', 'columns.invalidDataType', 'columns.revenueTakesNoColumns',
    'columns.newChoices', 'columns.type', 'columns.typeAmount', 'columns.signPlus',
    'columns.signMinus', 'columns.signNone', 'columns.removeQuestion', 'projects.structureSource',
    'projects.defaultTemplate', 'projects.loadFile', 'projects.loadFileConfirm', 'history.thing.defaultColumn',
    'history.thing.template', 'attachments.invoicePhoto', 'capital.receiptHint', 'contractorPayments.kind',
    'contractorPayments.receipt', 'expenses.paidFrom', 'revenue.file', 'projects.unknownSource');
INSERT INTO translation_keys (id, key, description) VALUES
    ('ee753da6-e2db-4424-b63a-1cce8fd1a660', 'columnSets.title', ''),
    ('4c055244-f8bd-4bf0-ac55-ab55c3717022', 'columnSets.new', ''),
    ('e7e6a486-86aa-40f9-8544-228e8ee53e18', 'columnSets.name', ''),
    ('27c9c162-4fd8-49c1-863a-908b39ebb0c6', 'columnSets.open', ''),
    ('aa70c938-8bd6-413d-b43c-428bec8e88db', 'columnSets.counts', ''),
    ('99b16f3a-eeca-4321-bfb0-5b59ff1519e1', 'columnSets.ofTables', ''),
    ('cebf78ea-372e-40c9-aff3-eff23561ef28', 'columnSets.ofContracts', ''),
    ('8ebe5428-80d4-4369-bcdb-a4aad81347dd', 'columnSets.own', ''),
    ('8e19578a-52db-4148-a852-236447c1553f', 'columnSets.setNameTaken', ''),
    ('8ef960d5-e19c-483c-9054-368958482255', 'columnSets.setInUse', ''),
    ('377f8623-ba7c-402e-b65b-937b3b4ee1af', 'columnSets.invalidName', ''),
    ('48721d54-2e59-4fc7-b627-fcb242779e94', 'columnSets.projectFinished', ''),
    ('c842fc74-6e16-440a-8373-e484f14a14e6', 'columnSets.refused', ''),
    ('5b377f8a-a661-47af-98c1-00c2cfce8341', 'columnSets.loadFailed', ''),
    ('558b9d56-94ed-4d45-969f-7d07efaa530f', 'columnSets.noConnection', ''),
    ('81004964-1716-45a5-b6ef-db2e8537e1e8', 'columns.holds', ''),
    ('620a0ab8-5514-4ef6-b4ad-77738bfafee3', 'columns.holdsValues', ''),
    ('33d9a160-803f-4340-8f75-4b0cd7c24c01', 'columns.holdsLists', ''),
    ('9d36de4e-2781-46b1-b629-58a3bcebdb23', 'columns.holdsEntry', ''),
    ('e70f7ce7-4833-4376-9ae8-01f3d86ad684', 'columns.holdsTaken', ''),
    ('5da6fe73-da39-4ed9-a876-576a15630d37', 'columns.invalidHolds', ''),
    ('b525919c-a651-47cd-b1f5-146f245f2223', 'columns.typeMoney', ''),
    ('7a86a544-ab21-48f8-9f71-9219cb6cf709', 'columns.typeEntryDate', ''),
    ('7a130069-e52f-46f5-9be6-25c47fa89d92', 'columns.typeEntryAmount', ''),
    ('b830a61e-702c-438b-85aa-8aa3260aa955', 'columns.typeDescription', ''),
    ('cf10ad3d-0516-48cc-af83-eaebe95c91f8', 'columns.typeSupplier', ''),
    ('380b33a9-c0ea-4400-9345-261295dfeaad', 'columns.typeAccount', ''),
    ('98b60a26-5ba2-45e6-a8f8-06d666474506', 'columns.typePaymentMethod', ''),
    ('db91b6d6-ade3-4838-afe6-dd138f4334ab', 'columns.typeAgreement', ''),
    ('202f270a-c74e-4abe-8ee3-6307dd599e51', 'columns.fixed', ''),
    ('e87ac273-573a-4a5e-be7d-7d196d0d2f0b', 'columns.fixedColumn', ''),
    ('0db8b433-9b68-4753-8d6f-a9fb3b3e0a15', 'columns.columnNameTaken', ''),
    ('b45add83-6492-4821-85d2-e632ae3ef932', 'columns.removeValues', ''),
    ('8634d7b3-809d-42be-ab40-ef612e928870', 'columns.removeFact', ''),
    ('10f00ee2-1f06-4c1a-a604-70f36a5e14a8', 'columns.removeAccount', ''),
    ('6c81497d-f948-4698-b927-cfee36bf0c70', 'lists.title', ''),
    ('11019dc7-1012-480f-9d2c-528986fab504', 'lists.new', ''),
    ('749f42f0-b329-49b8-ad6e-1d26da4998a3', 'lists.name', ''),
    ('d93eec3d-ef4b-47a0-b157-1eb686c5b3b4', 'lists.open', ''),
    ('edb6f6bf-9595-4ad2-8db7-595c9b88cbe6', 'lists.newChoice', ''),
    ('33629984-1e81-4af8-ad56-53aa8d5ea859', 'lists.choiceName', ''),
    ('9bdafda3-5ace-4ffe-9405-e1e5d4b9928e', 'lists.plus', ''),
    ('2bdb2c26-f9db-44dd-840d-9cb5581b25e2', 'lists.minus', ''),
    ('2d814a20-72d7-440f-9d9f-97b86ad030ba', 'lists.none', ''),
    ('879c91f5-7473-49bb-bc8c-f7a5a4878344', 'lists.stop', ''),
    ('09410d33-d228-4041-9c1e-ac6d122422a4', 'lists.offer', ''),
    ('0e9ecdf9-43ed-40ce-860e-fd19cf5c44cd', 'lists.stopped', ''),
    ('10e599fa-b389-468c-81a5-ebfa69eac0dc', 'lists.listInUse', ''),
    ('61660b3f-321c-4e82-b26a-a5a8880a904d', 'lists.listNameTaken', ''),
    ('43c97b22-c7ee-4721-bda2-ebca017adca5', 'lists.choiceNameTaken', ''),
    ('ebb39aca-7f46-4f9b-9aa3-7ba2424df946', 'lists.signedListExists', ''),
    ('07b05637-c630-4165-9958-52f08fde4199', 'lists.invalidName', ''),
    ('618d93bc-e710-48b3-9c64-25fa0c41c1dd', 'lists.invalidOrder', ''),
    ('cb774503-45f3-4579-8ca1-40e98ef13d14', 'lists.projectFinished', ''),
    ('e29febb7-c75c-4207-853a-15193f147a3b', 'lists.refused', ''),
    ('0fe9ef2e-4977-4545-9f20-6fbe53ae8859', 'lists.loadFailed', ''),
    ('6c423c76-68d6-465d-b086-7b2b66b26534', 'lists.noConnection', ''),
    ('1e7eeb3c-750b-4105-8121-2403caaee4e6', 'categories.mainCategory', ''),
    ('bbc6d4a8-879e-40fb-afb2-1aaab884357a', 'categories.standsAlone', ''),
    ('8ee50b4f-ffea-4d33-ac92-6903fed99dfe', 'categories.itemOfOtherSide', ''),
    ('6b5a977b-28e2-4a8a-9ffc-0ca93c5283f6', 'categories.categoryHasItems', ''),
    ('d20567a9-a873-4084-a695-03fd8f135f26', 'expenses.none', ''),
    ('e84dbb6a-ec75-4557-b1cd-1e0a353e12c9', 'projects.exportTables', ''),
    ('52d75165-6a24-4640-acb9-58f09ce92273', 'projects.tablesFileName', ''),
    ('b00ad064-340c-4879-8264-da0de3cddccc', 'projects.importFile', ''),
    ('7b14d2c8-74b7-4216-ad4e-1c33d1f17b87', 'projects.importAdds', ''),
    ('795ff45f-2889-47de-8f80-603f99c4c025', 'projects.importNothing', ''),
    ('49def1e1-c42d-4ca2-936b-26d71fdb8c2e', 'projects.importPart.categories', ''),
    ('17c24270-87fa-4061-8d53-0a602bf6fe61', 'projects.importPart.items', ''),
    ('f4c2cf57-2acb-40d9-a508-de0ccfe9f668', 'projects.importPart.tables', ''),
    ('b966d1b7-0f59-4763-b3f1-4933f5f755b5', 'projects.importPart.columnSets', ''),
    ('7f9b004d-9b0e-4e23-868b-e20f4630b2ff', 'projects.importPart.columns', ''),
    ('6efd9d61-81ed-4b9a-9a5e-7fa505b521a0', 'projects.importPart.lists', ''),
    ('91cfcb74-a32f-41f9-90be-fcaf9aba42de', 'projects.importPart.choices', ''),
    ('587552bb-ab1a-4610-9908-21e835c7c6e4', 'projects.importPart.accounts', ''),
    ('bdfca322-87ab-4293-8fd9-7401f047b5b9', 'projects.importPart.paymentMethods', ''),
    ('ce251b64-dc24-4c3c-90d1-877f9a292f7d', 'projects.importPart.suppliers', ''),
    ('500884f4-57c8-4c0a-a457-a725472037d1', 'projects.importPart.actualBalances', ''),
    ('9218fae9-62bd-4422-ab2f-2932bb65d967', 'projects.loadFile.columnHoldsOther', ''),
    ('ca5b610f-df4b-400e-9d0a-57b794dded46', 'projects.loadFile.unknownSet', ''),
    ('95a4ac17-bc2a-4c81-9675-7da415e63654', 'history.thing.columnSet', ''),
    ('69874f37-3b48-4e2f-a4c9-f6ede0d57d00', 'history.thing.list', ''),
    ('88f10e9c-1a1b-4ee1-ab28-d95459547e7a', 'history.thing.listChoice', '');
INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('d5fb2135-3d86-4dee-abd3-06c5af1525dd', 'ee753da6-e2db-4424-b63a-1cce8fd1a660', 'ar', 'مجموعات الأعمدة'),
    ('a2b03ce5-2082-4970-9967-0e66ae04e5c2', 'ee753da6-e2db-4424-b63a-1cce8fd1a660', 'en', 'Column sets'),
    ('952a2610-dd03-4775-b820-058a41ed4e7c', '4c055244-f8bd-4bf0-ac55-ab55c3717022', 'ar', 'مجموعة جديدة'),
    ('423257f4-669e-406d-a651-ccdbab807b54', '4c055244-f8bd-4bf0-ac55-ab55c3717022', 'en', 'New set'),
    ('b3caab78-f687-40f5-981f-dd0e66ced7b1', 'e7e6a486-86aa-40f9-8544-228e8ee53e18', 'ar', 'اسم المجموعة'),
    ('2b8657ed-a865-4f04-b6b3-7b3ce86c8247', 'e7e6a486-86aa-40f9-8544-228e8ee53e18', 'en', 'Set name'),
    ('f58781f4-397b-46fd-8c64-92213ffba281', '27c9c162-4fd8-49c1-863a-908b39ebb0c6', 'ar', 'فتح أعمدتها'),
    ('cbcdbba5-e41d-4045-9bbb-3d252c0b2551', '27c9c162-4fd8-49c1-863a-908b39ebb0c6', 'en', 'Open its columns'),
    ('46c56807-ef1f-44dd-bfe4-60abca67f2eb', 'aa70c938-8bd6-413d-b43c-428bec8e88db', 'ar', 'الأعمدة: {0} · البنود: {1}'),
    ('d733f4c1-ba6f-48af-ba12-18b375d32196', 'aa70c938-8bd6-413d-b43c-428bec8e88db', 'en', 'Columns: {0} · Items: {1}'),
    ('98f10112-9679-48ce-bb1f-845cc007bc0a', '99b16f3a-eeca-4321-bfb0-5b59ff1519e1', 'ar', 'أعمدة الجداول'),
    ('2840ccf7-ce01-41c9-9f94-ad3632798135', '99b16f3a-eeca-4321-bfb0-5b59ff1519e1', 'en', 'Columns of its tables'),
    ('5e9243c7-09a5-40f3-ae2f-b378c8f9bfe1', 'cebf78ea-372e-40c9-aff3-eff23561ef28', 'ar', 'أعمدة العقود'),
    ('85db1f1d-89f5-4748-88ac-26f0cefb5bad', 'cebf78ea-372e-40c9-aff3-eff23561ef28', 'en', 'Columns of its contracts'),
    ('1bc59621-22ff-49ed-80fb-e59d7355ccf1', '8ebe5428-80d4-4369-bcdb-a4aad81347dd', 'ar', 'أعمدة خاصة بهذا البند'),
    ('6641b4a4-6c97-448a-b34a-09578bab71c7', '8ebe5428-80d4-4369-bcdb-a4aad81347dd', 'en', 'Its own columns'),
    ('cd3f619a-5165-4328-a25a-187a88b4a972', '8e19578a-52db-4148-a852-236447c1553f', 'ar', 'توجد مجموعة بهذا الاسم.'),
    ('5768ed59-3e01-4550-92e4-f2c4cb766dc0', '8e19578a-52db-4148-a852-236447c1553f', 'en', 'A set has this name.'),
    ('1943f6a1-e320-4210-bc77-694e4b1bf681', '8ef960d5-e19c-483c-9054-368958482255', 'ar', 'تستخدمها بنود. اختر لها مجموعة أخرى أولًا.'),
    ('2e1949bd-c01a-4172-a5da-ce4dc407393c', '8ef960d5-e19c-483c-9054-368958482255', 'en', 'Items use it. Give them another set first.'),
    ('8ebaf183-b5f5-4d89-9790-5e2e9c89c289', '377f8623-ba7c-402e-b65b-937b3b4ee1af', 'ar', 'أدخل اسماً من 1 إلى 100 حرف.'),
    ('0926b2ce-9663-4715-8887-6d5435a83a4b', '377f8623-ba7c-402e-b65b-937b3b4ee1af', 'en', 'Enter a name of 1 to 100 characters.'),
    ('372622b8-4647-42b6-857e-9ea8d06f1b2f', '48721d54-2e59-4fc7-b627-fcb242779e94', 'ar', 'هذا المشروع منتهٍ، فلا يتغير فيه شيء.'),
    ('bd17c259-4699-47ad-a163-12ad62c4c7ed', '48721d54-2e59-4fc7-b627-fcb242779e94', 'en', 'This project is finished, so nothing in it changes.'),
    ('2ff04a28-09d3-4390-b65d-94caa2a0f263', 'c842fc74-6e16-440a-8373-e484f14a14e6', 'ar', 'رُفض هذا التغيير.'),
    ('3622397c-eb16-49c0-9c2b-d48868b4d7f1', 'c842fc74-6e16-440a-8373-e484f14a14e6', 'en', 'This change was refused.'),
    ('6a8d5654-e7cd-4962-8020-00af3b7b5739', '5b377f8a-a661-47af-98c1-00c2cfce8341', 'ar', 'تعذّرت قراءة مجموعات الأعمدة. تحقق من الشبكة وحاول مرة أخرى.'),
    ('6e0a3a19-02d9-4d28-b2ef-84359afd871d', '5b377f8a-a661-47af-98c1-00c2cfce8341', 'en', 'Could not read the column sets. Check the network and try again.'),
    ('0db22ee3-df27-4dc0-a630-fe155f19882e', '558b9d56-94ed-4d45-969f-7d07efaa530f', 'ar', 'لا يوجد اتصال بالخادم. حاول مرة أخرى.'),
    ('ad0037fb-839e-4cc2-82e0-22019219b747', '558b9d56-94ed-4d45-969f-7d07efaa530f', 'en', 'No connection to the server. Try again.'),
    ('ae6605f8-ced7-4363-97fd-a093666a269a', '81004964-1716-45a5-b6ef-db2e8537e1e8', 'ar', 'ماذا يحمل العمود'),
    ('7088750a-eceb-4f3d-b647-dccaf7df6de0', '81004964-1716-45a5-b6ef-db2e8537e1e8', 'en', 'What it holds'),
    ('7549adbc-d7f6-44a5-afdb-587c59f00b32', '620a0ab8-5514-4ef6-b4ad-77738bfafee3', 'ar', 'قيم'),
    ('f28665ee-e126-4541-8da0-d7c162f7ff4f', '620a0ab8-5514-4ef6-b4ad-77738bfafee3', 'en', 'Values'),
    ('759f1b39-fbd2-4d39-9618-16bbe3fb8578', '33d9a160-803f-4340-8f75-4b0cd7c24c01', 'ar', 'قوائم'),
    ('862c8d67-901e-4dcc-863c-e24e97f8eb48', '33d9a160-803f-4340-8f75-4b0cd7c24c01', 'en', 'Lists'),
    ('b907819c-a02e-4688-ac65-ce0371e43804', '9d36de4e-2781-46b1-b629-58a3bcebdb23', 'ar', 'من القيد'),
    ('33e02eb2-3d6c-4c4b-a68a-1203b22f15b9', '9d36de4e-2781-46b1-b629-58a3bcebdb23', 'en', 'Of the entry'),
    ('d87036ad-ac2c-4cbd-93a9-ed0fb875560e', 'e70f7ce7-4833-4376-9ae8-01f3d86ad684', 'ar', 'في المجموعة عمود يحمله.'),
    ('dee793f3-6f00-4c1c-93d4-4f1045676fca', 'e70f7ce7-4833-4376-9ae8-01f3d86ad684', 'en', 'A column of this set holds it.'),
    ('f0b46605-355b-466a-b9f3-9c5dd8901a61', '5da6fe73-da39-4ed9-a876-576a15630d37', 'ar', 'اختر مما هو معروض.'),
    ('b234ee35-6307-483d-9f44-407a6aa7bc67', '5da6fe73-da39-4ed9-a876-576a15630d37', 'en', 'Choose one of what is offered.'),
    ('07a65040-e15f-438c-a154-162ff3cc34a8', 'b525919c-a651-47cd-b1f5-146f245f2223', 'ar', 'مبلغ'),
    ('607ded42-7fe0-483a-8975-d3abd9b563f6', 'b525919c-a651-47cd-b1f5-146f245f2223', 'en', 'Money'),
    ('d623f73d-a83b-4e56-8907-e3db142cf7d7', '7a86a544-ab21-48f8-9f71-9219cb6cf709', 'ar', 'تاريخ القيد'),
    ('53eff6e6-8c10-4841-9f9f-0272776ac119', '7a86a544-ab21-48f8-9f71-9219cb6cf709', 'en', 'The entry''s date'),
    ('e1b4528d-0883-44da-aced-58359c4264cc', '7a130069-e52f-46f5-9be6-25c47fa89d92', 'ar', 'مبلغ القيد'),
    ('247567f8-54af-4113-b204-2a9bc4e5b970', '7a130069-e52f-46f5-9be6-25c47fa89d92', 'en', 'The entry''s amount'),
    ('fbb08354-6e0f-46eb-8957-336b067510fc', 'b830a61e-702c-438b-85aa-8aa3260aa955', 'ar', 'الوصف'),
    ('91e4ab2e-91be-4712-b5ce-43bd18d94fe0', 'b830a61e-702c-438b-85aa-8aa3260aa955', 'en', 'Description'),
    ('983b4de5-e143-4fbe-b2e9-82dbe0b4ce9c', 'cf10ad3d-0516-48cc-af83-eaebe95c91f8', 'ar', 'الموردون'),
    ('a91b6c51-3e4a-4c06-8805-21486297da7c', 'cf10ad3d-0516-48cc-af83-eaebe95c91f8', 'en', 'Suppliers'),
    ('47b25585-61b6-4a6b-9f2c-8d661940abe4', '380b33a9-c0ea-4400-9345-261295dfeaad', 'ar', 'الحسابات'),
    ('747cb010-37e7-48c8-be4b-8da38a2bfb00', '380b33a9-c0ea-4400-9345-261295dfeaad', 'en', 'Accounts'),
    ('5ecc4b32-3a5f-4eb6-bd84-bc5c201b5e00', '98b60a26-5ba2-45e6-a8f8-06d666474506', 'ar', 'طرق الدفع'),
    ('be5a2af4-4ca6-4c6c-84d5-c9040ff2422d', '98b60a26-5ba2-45e6-a8f8-06d666474506', 'en', 'Payment methods'),
    ('c89e3b77-fdfd-434e-834b-e52072c391b1', 'db91b6d6-ade3-4838-afe6-dd138f4334ab', 'ar', 'داخل الاتفاق أو خارجه'),
    ('649bbfba-cc46-4297-a46d-ea72e085dc3f', 'db91b6d6-ade3-4838-afe6-dd138f4334ab', 'en', 'Inside or outside the contract'),
    ('5594bd1d-1b3a-4a3d-823e-d09794c93e9d', '202f270a-c74e-4abe-8ee3-6307dd599e51', 'ar', 'ثابت'),
    ('2fdcffe6-e28e-49a0-a214-e0381ba94ac0', '202f270a-c74e-4abe-8ee3-6307dd599e51', 'en', 'Fixed'),
    ('e31a96fc-6295-4bd3-9589-bc6e5ceb3d6c', 'e87ac273-573a-4a5e-be7d-7d196d0d2f0b', 'ar', 'التاريخ والمبلغ لا يُحذفان.'),
    ('2395e0b8-4afd-4b69-af1a-282f278b4f89', 'e87ac273-573a-4a5e-be7d-7d196d0d2f0b', 'en', 'The date and the amount are not removed.'),
    ('7381bba3-e3b6-441c-a388-4b4e58bb17ca', '0db8b433-9b68-4753-8d6f-a9fb3b3e0a15', 'ar', 'يوجد عمود بهذا الاسم.'),
    ('0b24a6e4-66f7-41bc-9af3-106eb22d0e0b', '0db8b433-9b68-4753-8d6f-a9fb3b3e0a15', 'en', 'A column has this name.'),
    ('abcc031c-55f5-4673-829b-5a8802d89e47', 'b45add83-6492-4821-85d2-e632ae3ef932', 'ar', 'حذف «{0}»؟ يُحذف من البنود ({1})، وتُحذف قيمته من القيود ({2}). يبقى ما كان في السجل.'),
    ('7aaa7829-4817-406c-aed0-c0f2b80b6990', 'b45add83-6492-4821-85d2-e632ae3ef932', 'en', 'Remove {0}? It goes from {1} items and its value from {2} entries. History keeps them.'),
    ('47e2dd95-1e2e-4fb3-916d-6e6a4f1771e2', '8634d7b3-809d-42be-ab40-ef612e928870', 'ar', 'حذف «{0}»؟ لن يُسأل عنه ولن يُطبع. القيود المسجلة ({1}) تبقى على حالها.'),
    ('c22325b8-0444-4a94-ab11-1b35cfe0a603', '8634d7b3-809d-42be-ab40-ef612e928870', 'en', 'Remove {0}? It is no longer asked or printed. Recorded entries ({1}) keep it.'),
    ('45dc5627-297a-4980-9071-bb88d71b3c8d', '10f00ee2-1f06-4c1a-a604-70f36a5e14a8', 'ar', 'القيود الجديدة لن تحرّك أي حساب، وقد لا يطابق الفائضُ الحسابات.'),
    ('a9e8f420-e9e0-4854-a258-691babd3541a', '10f00ee2-1f06-4c1a-a604-70f36a5e14a8', 'en', 'New entries will move no account, so the surplus may not match the accounts.'),
    ('fe618931-f2fa-44a7-82a7-c5bfb5eb4806', '6c81497d-f948-4698-b927-cfee36bf0c70', 'ar', 'القوائم'),
    ('0f4e1eaf-2ad1-4f68-a142-4ccd3afa0486', '6c81497d-f948-4698-b927-cfee36bf0c70', 'en', 'Lists'),
    ('294126c5-de0f-41cf-84c0-d29aa21ddf69', '11019dc7-1012-480f-9d2c-528986fab504', 'ar', 'قائمة جديدة'),
    ('f3a3fe0a-ee51-469c-9f49-f723f7cf4dbf', '11019dc7-1012-480f-9d2c-528986fab504', 'en', 'New list'),
    ('284b28c5-32f4-4095-a222-0577ef79c8ca', '749f42f0-b329-49b8-ad6e-1d26da4998a3', 'ar', 'اسم القائمة'),
    ('eef21496-ebd0-4c33-b836-1df50427ee3c', '749f42f0-b329-49b8-ad6e-1d26da4998a3', 'en', 'List name'),
    ('e4cd2c2d-5664-42a3-8016-44e3fce9348a', 'd93eec3d-ef4b-47a0-b157-1eb686c5b3b4', 'ar', 'فتح خياراتها'),
    ('852b8c79-a183-429f-9086-353149a50761', 'd93eec3d-ef4b-47a0-b157-1eb686c5b3b4', 'en', 'Open its choices'),
    ('747c0a5a-003e-44ea-bcd0-ed3059626e37', 'edb6f6bf-9595-4ad2-8db7-595c9b88cbe6', 'ar', 'خيار جديد'),
    ('ef71082c-eef2-402f-9d95-770acfe192c1', 'edb6f6bf-9595-4ad2-8db7-595c9b88cbe6', 'en', 'New choice'),
    ('a2ae948e-d7b9-42f1-8469-fef68f0e44b1', '33629984-1e81-4af8-ad56-53aa8d5ea859', 'ar', 'اسم الخيار'),
    ('14c9e30d-b1e5-46ab-836b-be419bfaf71b', '33629984-1e81-4af8-ad56-53aa8d5ea859', 'en', 'Choice name'),
    ('456b6203-d816-4b84-a933-68edb634ca41', '9bdafda3-5ace-4ffe-9405-e1e5d4b9928e', 'ar', 'يضيف إلى المبلغ (+)'),
    ('d4e3a697-643a-484e-b8dd-a5be3b8ed072', '9bdafda3-5ace-4ffe-9405-e1e5d4b9928e', 'en', 'Adds to the amount (+)'),
    ('9694565e-36b9-4b91-8de1-588ee18fe1f9', '2bdb2c26-f9db-44dd-840d-9cb5581b25e2', 'ar', 'يطرح من المبلغ (−)'),
    ('bc2ac812-e228-4b37-b360-959fb0aad0d6', '2bdb2c26-f9db-44dd-840d-9cb5581b25e2', 'en', 'Takes from the amount (−)'),
    ('2a93cddf-7050-45cc-bd66-b4ee68fcaf7f', '2d814a20-72d7-440f-9d9f-97b86ad030ba', 'ar', 'بلا إشارة'),
    ('b6dd94b2-799b-4c54-8ffe-da96521825ba', '2d814a20-72d7-440f-9d9f-97b86ad030ba', 'en', 'No sign'),
    ('e435ba44-358c-4c90-bcd8-4301083ac816', '879c91f5-7473-49bb-bc8c-f7a5a4878344', 'ar', 'إيقاف'),
    ('7aa099e2-4188-4511-b9ad-0b63b6041a6e', '879c91f5-7473-49bb-bc8c-f7a5a4878344', 'en', 'Stop'),
    ('f6225e42-bca2-4065-a347-38f7f6244108', '09410d33-d228-4041-9c1e-ac6d122422a4', 'ar', 'إتاحة'),
    ('e200a3f9-81ee-4a64-890c-6a66049b3586', '09410d33-d228-4041-9c1e-ac6d122422a4', 'en', 'Offer again'),
    ('9f196b05-c432-4672-97c3-b806f0588c33', '0e9ecdf9-43ed-40ce-860e-fd19cf5c44cd', 'ar', 'موقوف'),
    ('de8fd60b-96b5-4f34-8e6d-04f3460e4aab', '0e9ecdf9-43ed-40ce-860e-fd19cf5c44cd', 'en', 'Stopped'),
    ('a487475b-c3e2-4cd1-9ad5-538062369ba5', '10e599fa-b389-468c-81a5-ebfa69eac0dc', 'ar', 'يستخدمها عمود.'),
    ('b19f0fc8-ab27-4b83-b9b0-84c22e8fa4ad', '10e599fa-b389-468c-81a5-ebfa69eac0dc', 'en', 'A column uses it.'),
    ('5b587f38-41da-4743-b650-50178cba0c15', '61660b3f-321c-4e82-b26a-a5a8880a904d', 'ar', 'توجد قائمة بهذا الاسم.'),
    ('b74a970b-515d-4bbf-ad4f-6faf7b3b4c02', '61660b3f-321c-4e82-b26a-a5a8880a904d', 'en', 'A list has this name.'),
    ('3e7241e3-7125-4884-bca9-a61bc7f2335b', '43c97b22-c7ee-4721-bda2-ebca017adca5', 'ar', 'يوجد خيار بهذا الاسم.'),
    ('be69d18a-9bde-4402-a679-519117095f50', '43c97b22-c7ee-4721-bda2-ebca017adca5', 'en', 'A choice has this name.'),
    ('e8513fb5-65fc-4ae7-a3c0-af35aba43022', 'ebb39aca-7f46-4f9b-9aa3-7ba2424df946', 'ar', 'في المجموعة «{0}» قائمة تعطي خياراتها المبلغ إشارة، والمجموعة تأخذ قائمة واحدة.'),
    ('1822bac1-7f8f-41cf-badd-360660348262', 'ebb39aca-7f46-4f9b-9aa3-7ba2424df946', 'en', 'The set {0} already has a list whose choices give the amount a sign, and a set takes one.'),
    ('2ec4c249-6962-4f85-baab-a450f38c71a0', '07b05637-c630-4165-9958-52f08fde4199', 'ar', 'أدخل اسماً من 1 إلى 100 حرف.'),
    ('fb115529-6db5-41b2-9880-bb124cb2d0e1', '07b05637-c630-4165-9958-52f08fde4199', 'en', 'Enter a name of 1 to 100 characters.'),
    ('d1f74102-fb0b-4b80-9a9c-df52cabe1cac', '618d93bc-e710-48b3-9c64-25fa0c41c1dd', 'ar', 'تغيّرت القائمة. حاول مرة أخرى.'),
    ('0b92aa91-019f-459c-9c70-f6ff7bd0c0a0', '618d93bc-e710-48b3-9c64-25fa0c41c1dd', 'en', 'The list has changed. Try again.'),
    ('7cdb1611-4c83-4ae8-99ec-300a22e58da6', 'cb774503-45f3-4579-8ca1-40e98ef13d14', 'ar', 'هذا المشروع منتهٍ، فلا يتغير فيه شيء.'),
    ('852536bf-a0ab-4667-b781-de6aad2a305b', 'cb774503-45f3-4579-8ca1-40e98ef13d14', 'en', 'This project is finished, so nothing in it changes.'),
    ('dbe1fd91-bcc1-4000-a63b-dbb6f74f8789', 'e29febb7-c75c-4207-853a-15193f147a3b', 'ar', 'رُفض هذا التغيير.'),
    ('46a6e632-02e6-4c9a-a365-741a42451514', 'e29febb7-c75c-4207-853a-15193f147a3b', 'en', 'This change was refused.'),
    ('7048a256-1e5b-45fb-8e17-d08d126188d7', '0fe9ef2e-4977-4545-9f20-6fbe53ae8859', 'ar', 'تعذّرت قراءة القوائم. تحقق من الشبكة وحاول مرة أخرى.'),
    ('4392b3fe-1032-4c7d-8e2c-e913da58e153', '0fe9ef2e-4977-4545-9f20-6fbe53ae8859', 'en', 'Could not read the lists. Check the network and try again.'),
    ('078f88e5-e247-4f9a-8e9c-1bb03e807ec9', '6c423c76-68d6-465d-b086-7b2b66b26534', 'ar', 'لا يوجد اتصال بالخادم. حاول مرة أخرى.'),
    ('8856a892-561d-4630-b41c-9ed34a17c6c8', '6c423c76-68d6-465d-b086-7b2b66b26534', 'en', 'No connection to the server. Try again.'),
    ('74e2332c-384e-452c-ba35-77a47df9da2c', '1e7eeb3c-750b-4105-8121-2403caaee4e6', 'ar', 'التصنيف الرئيسي'),
    ('368a550f-c4cd-4e23-a93d-8329b86f7d58', '1e7eeb3c-750b-4105-8121-2403caaee4e6', 'en', 'Main category'),
    ('0c1bc522-410c-44f2-a48c-35b4d81e3b15', 'bbc6d4a8-879e-40fb-afb2-1aaab884357a', 'ar', 'بلا تصنيف رئيسي'),
    ('5e17bef1-2fb0-495f-a6d2-1c180f84c72e', 'bbc6d4a8-879e-40fb-afb2-1aaab884357a', 'en', 'No main category'),
    ('ebde9157-66f0-4bd9-baa9-4dd9d468f68f', '8ee50b4f-ffea-4d33-ac92-6903fed99dfe', 'ar', 'تصنيف المصروفات لبنود المصروفات، وتصنيف الإيرادات لبنود الإيرادات.'),
    ('2b84b9fb-d3ae-444e-935d-cd7c274130b1', '8ee50b4f-ffea-4d33-ac92-6903fed99dfe', 'en', 'An expense category takes expense items, and a revenue one revenue items.'),
    ('bdbb0c31-a914-4049-83c7-190ec6e0432a', '6b5a977b-28e2-4a8a-9ffc-0ca93c5283f6', 'ar', 'انقل بنوده منه أولًا.'),
    ('a4601c37-5829-4a9f-a745-e7d442484aa5', '6b5a977b-28e2-4a8a-9ffc-0ca93c5283f6', 'en', 'Move its items out first.'),
    ('5a26d504-50ff-461d-ab1c-df43225e7449', 'd20567a9-a873-4084-a695-03fd8f135f26', 'ar', 'بدون'),
    ('f2415495-b8da-4bc8-85da-f4a218714761', 'd20567a9-a873-4084-a695-03fd8f135f26', 'en', 'None'),
    ('f2b51089-ac87-413c-ba7c-852e1bd41cd7', 'e84dbb6a-ec75-4557-b1cd-1e0a353e12c9', 'ar', 'تصدير الجداول'),
    ('12060872-36c2-4f86-8410-9ae82bbc5983', 'e84dbb6a-ec75-4557-b1cd-1e0a353e12c9', 'en', 'Export tables'),
    ('f29bcbec-fcbe-4f1a-9fa0-8686e63081a1', '52d75165-6a24-4640-acb9-58f09ce92273', 'ar', '{0} - الجداول'),
    ('87fb491f-f892-4505-be68-9a6b7c7020a8', '52d75165-6a24-4640-acb9-58f09ce92273', 'en', '{0} - tables'),
    ('59eafbd8-232a-4395-9069-bb03271a89a9', 'b00ad064-340c-4879-8264-da0de3cddccc', 'ar', 'استيراد ملف'),
    ('70a6e34a-173e-4620-b5c6-d509cc53a3bb', 'b00ad064-340c-4879-8264-da0de3cddccc', 'en', 'Import a file'),
    ('9e65ade0-644e-4560-9307-4e2a2c169c58', '7b14d2c8-74b7-4216-ad4e-1c33d1f17b87', 'ar', 'يضيف إلى «{0}»: {1}. لا يُحذف شيء ولا يتغيّر.'),
    ('12fcffe7-ca91-4c56-95b6-8ccb9b327210', '7b14d2c8-74b7-4216-ad4e-1c33d1f17b87', 'en', 'It adds to {0}: {1}. Nothing is removed or changed.'),
    ('5385b4e9-5760-4640-bb0a-e468e021ee6a', '795ff45f-2889-47de-8f80-603f99c4c025', 'ar', 'في المشروع كل ما في هذا الملف.'),
    ('cfcea00a-b5e3-47f0-84c1-12d355af09a6', '795ff45f-2889-47de-8f80-603f99c4c025', 'en', 'The project already has everything in this file.'),
    ('b7063bed-5c31-4bab-879b-971cba5d6be2', '49def1e1-c42d-4ca2-936b-26d71fdb8c2e', 'ar', 'التصنيفات الرئيسية {0}'),
    ('3a855d7c-7a66-4520-a94e-3113922a5bf2', '49def1e1-c42d-4ca2-936b-26d71fdb8c2e', 'en', 'main categories {0}'),
    ('7085a48c-3dbe-4a77-bc55-37eb74336c45', '17c24270-87fa-4061-8d53-0a602bf6fe61', 'ar', 'البنود {0}'),
    ('0b7c2807-d7cf-4b2c-b1cb-bd50c9cb589d', '17c24270-87fa-4061-8d53-0a602bf6fe61', 'en', 'items {0}'),
    ('477c4570-fc68-4e63-a640-681f90d30c56', 'f4c2cf57-2acb-40d9-a508-de0ccfe9f668', 'ar', 'الجداول {0}'),
    ('a26292ac-b27e-4ac2-b46d-2364498604ef', 'f4c2cf57-2acb-40d9-a508-de0ccfe9f668', 'en', 'tables {0}'),
    ('e8f1bce8-c9c1-4594-9781-177d62f93371', 'b966d1b7-0f59-4763-b3f1-4933f5f755b5', 'ar', 'مجموعات الأعمدة {0}'),
    ('a71a5373-29dd-4a4c-ac1e-a57e14c78f5d', 'b966d1b7-0f59-4763-b3f1-4933f5f755b5', 'en', 'column sets {0}'),
    ('7d3afb23-c6aa-4641-9d20-6c495895b545', '7f9b004d-9b0e-4e23-868b-e20f4630b2ff', 'ar', 'الأعمدة {0}'),
    ('6bebd3f6-3d7c-4b1a-8946-99dac9708785', '7f9b004d-9b0e-4e23-868b-e20f4630b2ff', 'en', 'columns {0}'),
    ('dec17c8e-c56d-4a02-a68e-4fe1a52a48b5', '6efd9d61-81ed-4b9a-9a5e-7fa505b521a0', 'ar', 'القوائم {0}'),
    ('69cd03a4-1f16-4263-8548-2d11dd292b64', '6efd9d61-81ed-4b9a-9a5e-7fa505b521a0', 'en', 'lists {0}'),
    ('9a58fa9d-663b-4dce-844e-9930fd707614', '91cfcb74-a32f-41f9-90be-fcaf9aba42de', 'ar', 'الخيارات {0}'),
    ('21b54550-8d79-4b47-bcd8-2390462487b3', '91cfcb74-a32f-41f9-90be-fcaf9aba42de', 'en', 'choices {0}'),
    ('3cbcb378-5b5e-4b89-8128-0ae0ae0258d7', '587552bb-ab1a-4610-9908-21e835c7c6e4', 'ar', 'الحسابات {0}'),
    ('d41d8c2a-51b7-40d1-9027-03ad00d304a7', '587552bb-ab1a-4610-9908-21e835c7c6e4', 'en', 'accounts {0}'),
    ('c1c92505-d449-4408-bdc0-a85cc4e0cd48', 'bdfca322-87ab-4293-8fd9-7401f047b5b9', 'ar', 'طرق الدفع {0}'),
    ('d0589629-37e0-4575-8318-7ea0d3e68470', 'bdfca322-87ab-4293-8fd9-7401f047b5b9', 'en', 'payment methods {0}'),
    ('bad07159-1991-4d0e-b50f-6ae71188a3f6', 'ce251b64-dc24-4c3c-90d1-877f9a292f7d', 'ar', 'الموردون {0}'),
    ('6e548683-427a-4506-be1f-e1b7eafb1a28', 'ce251b64-dc24-4c3c-90d1-877f9a292f7d', 'en', 'suppliers {0}'),
    ('9a84ec98-7a5c-4b65-a17b-4fc1cd74cd8e', '500884f4-57c8-4c0a-a457-a725472037d1', 'ar', 'الأرصدة الفعلية {0}'),
    ('bd122393-4faf-468d-a7c3-b8cefce75f0e', '500884f4-57c8-4c0a-a457-a725472037d1', 'en', 'actual balances {0}'),
    ('a4c4641b-cd44-47a4-8de4-410b50993338', '9218fae9-62bd-4422-ab2f-2932bb65d967', 'ar', 'العمود «{0}» يحمل شيئًا آخر في هذا المشروع.'),
    ('ba1eef62-4c8e-49af-9b31-a1fc4433fa5f', '9218fae9-62bd-4422-ab2f-2932bb65d967', 'en', 'The column “{0}” holds something else in this project.'),
    ('3af6d36d-ff7b-463a-ad04-457efdb74a9d', 'ca5b610f-df4b-400e-9d0a-57b794dded46', 'ar', 'ليس في الملف مجموعة أعمدة باسم «{0}».'),
    ('fd279b05-f641-4bd4-b3cf-454b48ea0ba7', 'ca5b610f-df4b-400e-9d0a-57b794dded46', 'en', 'The file has no column set called “{0}”.'),
    ('6da77c44-4124-48e1-94fe-f103212508bf', '95a4ac17-bc2a-4c81-9675-7da415e63654', 'ar', 'مجموعة الأعمدة'),
    ('a84d8a71-4930-4dfc-9704-1f4d73f69f09', '95a4ac17-bc2a-4c81-9675-7da415e63654', 'en', 'column set'),
    ('353e2bb9-5749-43e4-80d8-895c1ef1078a', '69874f37-3b48-4e2f-a4c9-f6ede0d57d00', 'ar', 'القائمة'),
    ('3f723d3d-215a-405a-b448-edb270440a0c', '69874f37-3b48-4e2f-a4c9-f6ede0d57d00', 'en', 'list'),
    ('72c3d552-62b7-4b49-9a45-c6986025b0aa', '88f10e9c-1a1b-4ee1-ab28-d95459547e7a', 'ar', 'خيار القائمة'),
    ('63b4fbad-bf4e-4035-82ec-5cd8617001f6', '88f10e9c-1a1b-4ee1-ab28-d95459547e7a', 'en', 'list choice');
UPDATE translations SET value = 'اسحب لتغيير الترتيب.' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'columns.hint');
UPDATE translations SET value = 'Drag to reorder.' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'columns.hint');
UPDATE translations SET value = 'لا شيء هنا بعد.' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'columns.empty');
UPDATE translations SET value = 'Nothing here yet.' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'columns.empty');
UPDATE translations SET value = 'الخيارات' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'columns.choices');
UPDATE translations SET value = 'Choices' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'columns.choices');
UPDATE translations SET value = 'في هذه المجموعة عمود يعطي المبلغ إشارة، والمجموعة تأخذ عمودًا واحدًا.' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'columns.signedListExists');
UPDATE translations SET value = 'A column of this set already gives the amount a sign, and a set takes one.' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'columns.signedListExists');
UPDATE translations SET value = 'لا شيء هنا بعد.' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'categories.empty');
UPDATE translations SET value = 'Nothing here yet.' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'categories.empty');
UPDATE translations SET value = 'لم يعد هذا الجدول يطلب هذا الحقل. افتح القيد من جديد.' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'expenses.unknownColumn');
UPDATE translations SET value = 'This table no longer asks for that field. Open the entry again.' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'expenses.unknownColumn');
UPDATE translations SET value = 'أدخل مبلغاً أكبر من صفر بخانتين عشريتين كحد أقصى.' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'expenses.invalidAmount');
UPDATE translations SET value = 'Enter an amount above zero with at most two decimals.' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'expenses.invalidAmount');
UPDATE translations SET value = 'تُضاف الأعمدة والقوائم والتصنيفات والبنود والجداول الناقصة. وتُسجَّل قيود الملف وتُعتمد باسمك، وتُدخل أرصدته الفعلية، ويصدر تقريره. لا يُحفظ شيء إن رُفض سطر واحد.' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'projects.loadFileWhat');
UPDATE translations SET value = 'Missing columns, lists, categories, items and tables are added. The entries a file carries are recorded and approved in your name, its actual balances entered and its report issued. Nothing is saved if one row is refused.' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'projects.loadFileWhat');

-- +goose Down
SELECT 1;
