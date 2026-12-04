-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- Every set has «نوع الحركة», whether an entry adds money or takes it out, after its date (redix-api #193 R47). A set's own list of that name becomes it, with
-- its values off the entries, whose amounts say it already (R50), and a list no column offers any more goes.
INSERT INTO lk_column_holds (id, name) VALUES (13, 'Movement');
UPDATE entries SET column_values = (SELECT json_remove(entries.column_values, '$."' || c.key || '"') FROM entry_tables e JOIN item_tables t ON t.id = e.table_id
        JOIN set_columns c ON c.set_id = t.set_id AND c.holds = 4 AND c.name = 'نوع الحركة' WHERE e.entry_id = entries.id)
    WHERE id IN (SELECT e.entry_id FROM entry_tables e JOIN item_tables t ON t.id = e.table_id
        JOIN set_columns c ON c.set_id = t.set_id AND c.holds = 4 AND c.name = 'نوع الحركة');
DELETE FROM column_lists WHERE column_id IN (SELECT id FROM set_columns WHERE holds = 4 AND name = 'نوع الحركة');
UPDATE set_columns SET holds = 13, is_required = 1, show_in_reports = 1 WHERE holds = 4 AND name = 'نوع الحركة';
UPDATE set_columns SET sort_order = sort_order + 1 WHERE set_id NOT IN (SELECT set_id FROM set_columns WHERE holds = 13)
    AND sort_order > (SELECT d.sort_order FROM set_columns d WHERE d.set_id = set_columns.set_id AND d.holds = 5);
INSERT INTO set_columns (id, set_id, key, name, holds, is_required, show_in_reports, sort_order)
    SELECT lower(hex(randomblob(4)) || '-' || hex(randomblob(2)) || '-7' || substr(hex(randomblob(2)), 2) || '-8' || substr(hex(randomblob(2)), 2) || '-' || hex(randomblob(6))),
        d.set_id, lower(hex(randomblob(16))), 'نوع الحركة' || CASE WHEN EXISTS (SELECT 1 FROM set_columns o WHERE o.set_id = d.set_id AND o.name = 'نوع الحركة') THEN ' 2' ELSE '' END,
        13, 1, 1, d.sort_order + 1
    FROM set_columns d WHERE d.holds = 5 AND d.set_id NOT IN (SELECT set_id FROM set_columns WHERE holds = 13);
-- Every set has «الحساب» too, after its movement type, always asked and always printed (R60).
UPDATE set_columns SET is_required = 1, show_in_reports = 1 WHERE holds = 9;
UPDATE set_columns SET sort_order = sort_order + 1 WHERE set_id NOT IN (SELECT set_id FROM set_columns WHERE holds = 9)
    AND sort_order > (SELECT d.sort_order FROM set_columns d WHERE d.set_id = set_columns.set_id AND d.holds = 13);
INSERT INTO set_columns (id, set_id, key, name, holds, is_required, show_in_reports, sort_order)
    SELECT lower(hex(randomblob(4)) || '-' || hex(randomblob(2)) || '-7' || substr(hex(randomblob(2)), 2) || '-8' || substr(hex(randomblob(2)), 2) || '-' || hex(randomblob(6))),
        d.set_id, lower(hex(randomblob(16))), 'الحساب' || CASE WHEN EXISTS (SELECT 1 FROM set_columns o WHERE o.set_id = d.set_id AND o.name = 'الحساب') THEN ' 2' ELSE '' END,
        9, 1, 1, d.sort_order + 1
    FROM set_columns d WHERE d.holds = 13 AND d.set_id NOT IN (SELECT set_id FROM set_columns WHERE holds = 9);
DELETE FROM list_choices WHERE list_id IN (SELECT l.id FROM lists l WHERE l.name = 'نوع الحركة' AND NOT EXISTS (SELECT 1 FROM column_lists u WHERE u.list_id = l.id));
DELETE FROM lists WHERE name = 'نوع الحركة' AND NOT EXISTS (SELECT 1 FROM column_lists u WHERE u.list_id = lists.id);
-- A list's choice gives no sign any more (R49).
ALTER TABLE list_choices DROP COLUMN sign;
-- The words.
DELETE FROM translations WHERE translation_key_id IN (SELECT id FROM translation_keys WHERE key IN ('lists.plus', 'lists.minus', 'lists.none', 'lists.signedListExists', 'columns.signedListExists', 'columns.removeAccount', 'columns.optional', 'columns.showInReports', 'columns.holds'));
DELETE FROM translation_keys WHERE key IN ('lists.plus', 'lists.minus', 'lists.none', 'lists.signedListExists', 'columns.signedListExists', 'columns.removeAccount', 'columns.optional', 'columns.showInReports', 'columns.holds');
INSERT INTO translation_keys (id, key, description) VALUES
    ('c466c799-3409-45c8-b9f3-3659a62416ea', 'columns.addHere', ''),
    ('e5141230-5898-4110-ab30-2b9a1d29b91e', 'columns.asPrinted', ''),
    ('42cdcdd4-9396-4435-9bcb-e1eedd011fc9', 'columns.nameFile', ''),
    ('bdafa123-79f8-4166-91d4-3e09c4e86e9c', 'columns.namePaymentMethod', ''),
    ('72eece9f-c7aa-4c74-927c-c37131d41372', 'columns.nameSupplier', ''),
    ('554aa2ab-5e19-4d56-8cbb-dc6e949829f0', 'columns.newSet', ''),
    ('bda41f04-34e9-4d36-910a-156dc4d07fa6', 'columns.typeMovement', ''),
    ('24f40a42-6990-484d-9261-c6fc2f62c825', 'columns.usedBy', ''),
    ('028b52d8-68ab-44ba-95b3-f885d5c1ec3c', 'expenses.movementNeeded', ''),
    ('1a849ec7-25cf-4957-9d92-7128a22115b2', 'lists.anotherChoice', ''),
    ('666851f0-0b47-4da8-a6b3-3ea3dfed4d13', 'lists.columnNameTaken', ''),
    ('c53e5552-7b9a-4ae8-931c-0916a739d988', 'movement.minus', ''),
    ('74f9b8ed-b3e3-4392-b19b-83486e9319f4', 'movement.plus', '');
INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('a6d5ded2-e519-4c4c-811b-bdfdb22f72ca', 'c466c799-3409-45c8-b9f3-3659a62416ea', 'ar', 'أضف الأعمدة'),
    ('bc749567-f265-4fa5-831e-584803bf835e', 'c466c799-3409-45c8-b9f3-3659a62416ea', 'en', 'Add columns'),
    ('da7567d0-6717-48a9-a144-866d298374e0', 'e5141230-5898-4110-ab30-2b9a1d29b91e', 'ar', 'كما يظهر في التقرير'),
    ('4b3eac4a-318f-4571-a870-8cd652917840', 'e5141230-5898-4110-ab30-2b9a1d29b91e', 'en', 'As the report prints it'),
    ('fce04330-9b05-4402-91fc-676a2d12b00a', '42cdcdd4-9396-4435-9bcb-e1eedd011fc9', 'ar', 'المرفق'),
    ('f909e157-237a-4cad-918b-e30525d7b08a', '42cdcdd4-9396-4435-9bcb-e1eedd011fc9', 'en', 'Attachment'),
    ('4ea1c907-2124-4bef-a366-2f6746764c16', 'bdafa123-79f8-4166-91d4-3e09c4e86e9c', 'ar', 'طريقة الدفع'),
    ('718d76d0-41ae-428e-9bf2-1f7e2a330777', 'bdafa123-79f8-4166-91d4-3e09c4e86e9c', 'en', 'Payment method'),
    ('404ddb4e-19c7-4119-954f-d3617026cc1e', '72eece9f-c7aa-4c74-927c-c37131d41372', 'ar', 'المورد'),
    ('13bcbd53-c977-4e93-b88e-c722b924c375', '72eece9f-c7aa-4c74-927c-c37131d41372', 'en', 'Supplier'),
    ('31c03a8b-94f9-4ff7-bacf-7bc8fc3dfe20', '554aa2ab-5e19-4d56-8cbb-dc6e949829f0', 'ar', 'أعمدة جديدة'),
    ('89f6e3c5-ad0e-4110-b894-782a0313d383', '554aa2ab-5e19-4d56-8cbb-dc6e949829f0', 'en', 'New columns'),
    ('9ba4d650-3dff-48e1-abe3-c7dbec748811', 'bda41f04-34e9-4d36-910a-156dc4d07fa6', 'ar', 'نوع الحركة'),
    ('8418f599-6e32-430d-be3a-e6a73a35b023', 'bda41f04-34e9-4d36-910a-156dc4d07fa6', 'en', 'Movement type'),
    ('3269226c-4fe8-4793-85a5-201aee172208', '24f40a42-6990-484d-9261-c6fc2f62c825', 'ar', 'الجداول التي تستخدمها: {0}. أي تغيير هنا يغيّرها.'),
    ('f8e9b075-5be8-42e4-bd55-d13e9ead8ff9', '24f40a42-6990-484d-9261-c6fc2f62c825', 'en', 'Tables using it: {0}. A change here changes them.'),
    ('bd75e78c-ede4-48e3-992c-bd45e51814da', '028b52d8-68ab-44ba-95b3-f885d5c1ec3c', 'ar', 'اختر نوع الحركة: إضافة مبلغ أو سحب مبلغ.'),
    ('05bfab56-d3bd-45c4-a0e4-9d9c9e805586', '028b52d8-68ab-44ba-95b3-f885d5c1ec3c', 'en', 'Choose the movement type: money added or money taken out.'),
    ('59ec863b-0c49-4cbd-a6fa-8f1e815a538d', '1a849ec7-25cf-4957-9d92-7128a22115b2', 'ar', 'خيار آخر'),
    ('0797817e-ae69-430e-a460-6250b5a8cf34', '1a849ec7-25cf-4957-9d92-7128a22115b2', 'en', 'Another choice'),
    ('4a96d5ff-ada1-4ecc-8a61-b416efb6163d', '666851f0-0b47-4da8-a6b3-3ea3dfed4d13', 'ar', 'يوجد عمود بهذا الاسم.'),
    ('b94a3355-4426-4279-a6a6-8d4b22e03ead', '666851f0-0b47-4da8-a6b3-3ea3dfed4d13', 'en', 'A column has this name.'),
    ('9cbd7397-4e9c-4dbc-ae1e-fb03252036ed', 'c53e5552-7b9a-4ae8-931c-0916a739d988', 'ar', 'سحب مبلغ'),
    ('042faa7c-bb23-43a1-9637-eac90f8a9c09', 'c53e5552-7b9a-4ae8-931c-0916a739d988', 'en', 'Money taken out'),
    ('193acc53-ccb7-4338-9194-aa782f265e86', '74f9b8ed-b3e3-4392-b19b-83486e9319f4', 'ar', 'إضافة مبلغ'),
    ('bb4c9a28-3a48-4cba-a528-ff19b5521f3d', '74f9b8ed-b3e3-4392-b19b-83486e9319f4', 'en', 'Money added');
UPDATE translations SET value = 'أضف أعمدة هذا الجدول أولًا.' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'categories.setNeeded');
UPDATE translations SET value = 'Add this table''s columns first.' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'categories.setNeeded');
UPDATE translations SET value = 'التاريخ ونوع الحركة والحساب والمبلغ لا تُحذف.' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'columns.fixedColumn');
UPDATE translations SET value = 'The date, the movement type, the account and the amount are not removed.' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'columns.fixedColumn');
UPDATE translations SET value = 'إلزامي' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'columns.required');
UPDATE translations SET value = 'Required' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'columns.required');
UPDATE translations SET value = 'أضف أعمدة هذا الجدول أولًا.' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'contracts.setNeeded');
UPDATE translations SET value = 'Add this table''s columns first.' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'contracts.setNeeded');
UPDATE translations SET value = 'اذكر سبب سحب المبلغ في الوصف.' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'expenses.deductionNeedsDescription');
UPDATE translations SET value = 'Say in the description why the money was taken out.' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'expenses.deductionNeedsDescription');

-- +goose Down
SELECT 1;
