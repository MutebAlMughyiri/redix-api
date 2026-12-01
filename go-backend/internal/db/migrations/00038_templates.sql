-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- Each project manager's own templates (redix-api #111): a template is a hidden project, as the default template already is, and this table
-- names its maker. Its name is the project's; the default template has no row here, since it is everyone's.
CREATE TABLE templates (
    project_id TEXT NOT NULL PRIMARY KEY REFERENCES projects (id) ON DELETE CASCADE,
    owner_id TEXT NOT NULL REFERENCES users (id),
    created_at TEXT NOT NULL
) STRICT;
CREATE INDEX ix_templates_owner_id ON templates (owner_id);

-- A new project copies only the tables and columns of its template (the owner, 1 Dec 2026), so the default template's payment methods, which
-- every new project took until now, are read by nothing.
DELETE FROM payment_method_accounts WHERE payment_method_id IN (SELECT id FROM payment_methods WHERE project_id = 'f11ea9ed-0623-ebf7-abff-3f4e8714248a');
DELETE FROM payment_methods WHERE project_id = 'f11ea9ed-0623-ebf7-abff-3f4e8714248a';

-- A registration's choice of structure is kept only while it waits for the admin, and only a template can be chosen now (redix-api #111 D1,
-- D5): every choice kept so far names an earlier project or the default, or belongs to a project already decided, so it goes (the owner,
-- 2 Dec 2026: old data the new rules do not match is deleted, never kept). A project still waiting starts from the default template.
DELETE FROM project_structure_sources;

-- The words of the templates, of a column's deletion, and of a template's History line.
INSERT INTO translation_keys (id, key, description) VALUES
    ('1724b8bb-d889-414b-b6f0-e0e49fcb24a5', 'templates.title', ''),
    ('132dc05e-9f69-4f11-b55e-f660c4387b85', 'templates.default', ''),
    ('79370ea2-0b5c-4334-a43b-8eb4cacdf9e9', 'templates.new', ''),
    ('1c915600-6323-4f13-9846-dc99eba9c00e', 'templates.saveAs', ''),
    ('da4919ae-bf77-4ec4-91d4-18fe745d344f', 'templates.saveAsHint', ''),
    ('c6416283-9577-44fb-a35c-8045305bb8b6', 'templates.name', ''),
    ('51185616-40f7-4188-bff0-11a1d12438fa', 'templates.saved', ''),
    ('8b687b59-9857-46af-8759-a5f134026c0f', 'templates.deleteQuestion', ''),
    ('bf137e3d-1df2-4688-b783-a8189c247962', 'templates.empty', ''),
    ('afd3a0cf-a8a6-40fb-bf99-b9672dc89d7e', 'templates.templateNameTaken', ''),
    ('5c653b61-639d-43be-8c40-b8a9d36beb74', 'templates.templateInUse', ''),
    ('bfe64961-f032-4177-90b9-6a27496ab8c1', 'templates.invalidName', ''),
    ('83f773d2-54bc-47fe-8a44-3641d751e3f8', 'templates.counts', ''),
    ('f24a028d-4b62-4c4e-9d30-d5e262eafb38', 'templates.rename', ''),
    ('dff07013-4e54-4eff-a79c-9630845b0ad9', 'templates.mine', ''),
    ('d4462dec-a452-4ae2-8fe5-625d1cc3797a', 'columns.removeQuestion', ''),
    ('5886fc25-8595-4213-a509-e7c7818f3b86', 'history.thing.template', '');
INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('cc5942ea-fe5c-47a0-a875-6327e9741df9', (SELECT id FROM translation_keys WHERE key = 'templates.title'), 'ar', 'القوالب'),
    ('4472b2cf-b039-4105-a4f8-fdadaee55c72', (SELECT id FROM translation_keys WHERE key = 'templates.title'), 'en', 'Templates'),
    ('2293f330-5d74-4821-baa9-ffd1a7510531', (SELECT id FROM translation_keys WHERE key = 'templates.default'), 'ar', 'القالب الافتراضي، للجميع'),
    ('f6c3fc72-259e-4bc2-b713-cf1d2fea2559', (SELECT id FROM translation_keys WHERE key = 'templates.default'), 'en', 'The default template, for everyone'),
    ('d170f558-cdbe-47ec-a24b-960499807a33', (SELECT id FROM translation_keys WHERE key = 'templates.new'), 'ar', 'قالب جديد'),
    ('a2ed2394-38c0-4dee-8654-b9051495fef3', (SELECT id FROM translation_keys WHERE key = 'templates.new'), 'en', 'New template'),
    ('36c075e8-be7a-4c36-98d7-be5cdef4406b', (SELECT id FROM translation_keys WHERE key = 'templates.saveAs'), 'ar', 'حفظ كقالب'),
    ('4a6b8e5b-95e0-418c-afc2-559e4041207b', (SELECT id FROM translation_keys WHERE key = 'templates.saveAs'), 'en', 'Save as template'),
    ('d4ece7f4-865d-425b-ad60-b38e2463536d', (SELECT id FROM translation_keys WHERE key = 'templates.saveAsHint'), 'ar', 'تُحفظ التصنيفات والبنود وجداولها وأعمدتها، دون القيود وطرق الدفع والموردين.'),
    ('bfc09d22-2229-4d2b-94e1-de72e31a33f4', (SELECT id FROM translation_keys WHERE key = 'templates.saveAsHint'), 'en', 'Categories, items, their tables and columns are kept; never entries, payment methods or suppliers.'),
    ('6d9c4712-8f23-4bf0-9d94-d00b27d05742', (SELECT id FROM translation_keys WHERE key = 'templates.name'), 'ar', 'اسم القالب'),
    ('760b08d8-a799-475a-a0fd-aecfa903e5b0', (SELECT id FROM translation_keys WHERE key = 'templates.name'), 'en', 'Template name'),
    ('a0f57b0c-8f55-492b-9f0f-9df5fa6749c4', (SELECT id FROM translation_keys WHERE key = 'templates.saved'), 'ar', 'حُفظ كقالب «{0}»'),
    ('ad4a83fd-edd1-4edd-85da-0ae521fb6c58', (SELECT id FROM translation_keys WHERE key = 'templates.saved'), 'en', 'Saved as the template {0}'),
    ('b38591c0-c8d1-4b1a-a3cb-0f0d0835b0ec', (SELECT id FROM translation_keys WHERE key = 'templates.deleteQuestion'), 'ar', 'حذف القالب «{0}»؟ تبقى بنية المشاريع التي أُنشئت منه كما هي.'),
    ('1a773401-65d4-401f-8b20-48b1fb4f3fca', (SELECT id FROM translation_keys WHERE key = 'templates.deleteQuestion'), 'en', 'Delete the template {0}? Projects made from it keep their structure.'),
    ('6f3a6cc9-d032-4103-a331-265ebf17ef86', (SELECT id FROM translation_keys WHERE key = 'templates.empty'), 'ar', 'لا قوالب بعد: احفظ مشروعًا كقالب، أو ابدأ من القالب الافتراضي.'),
    ('9d50421b-fc5c-41bf-aeec-9cc25fc777b7', (SELECT id FROM translation_keys WHERE key = 'templates.empty'), 'en', 'No template yet: save a project as one, or start from the default.'),
    ('fce875ff-7bfc-4875-8d35-414930ed7adc', (SELECT id FROM translation_keys WHERE key = 'templates.templateNameTaken'), 'ar', 'لديك قالب بهذا الاسم'),
    ('64208673-c5ce-455b-bd4d-ad379ad9b65a', (SELECT id FROM translation_keys WHERE key = 'templates.templateNameTaken'), 'en', 'You have a template with this name'),
    ('fafc26b5-af8c-4d87-bcaf-980f5ad38f7c', (SELECT id FROM translation_keys WHERE key = 'templates.templateInUse'), 'ar', 'مشروع بانتظار الموافقة يبدأ من هذا القالب'),
    ('a24e7fe0-c05d-48b7-9d82-29d007adba9b', (SELECT id FROM translation_keys WHERE key = 'templates.templateInUse'), 'en', 'A project waiting for approval starts from this template'),
    ('d1a3baf8-bc55-42a9-bd2b-ba960b40985c', (SELECT id FROM translation_keys WHERE key = 'templates.invalidName'), 'ar', 'أدخل اسماً من 1 إلى 100 حرف.'),
    ('ba969f7c-5367-4d1d-a40e-52cdd48cf9ed', (SELECT id FROM translation_keys WHERE key = 'templates.invalidName'), 'en', 'Enter a name of 1 to 100 characters.'),
    ('eaa95dec-9352-4d58-b05e-43253929c9bb', (SELECT id FROM translation_keys WHERE key = 'templates.counts'), 'ar', 'التصنيفات {0}، البنود {1}'),
    ('05d3b52c-6617-4831-999e-7792b52e58f1', (SELECT id FROM translation_keys WHERE key = 'templates.counts'), 'en', 'Categories {0}, items {1}'),
    ('efdf69a1-4857-4e20-9049-c7dccd914ba8', (SELECT id FROM translation_keys WHERE key = 'templates.rename'), 'ar', 'إعادة تسمية'),
    ('5fb83fcc-b66f-4629-aced-1c24b6d81def', (SELECT id FROM translation_keys WHERE key = 'templates.rename'), 'en', 'Rename'),
    ('5ba75914-9e6e-4793-bc9c-f17d90ae6956', (SELECT id FROM translation_keys WHERE key = 'templates.mine'), 'ar', 'قوالبي'),
    ('c9e56d9a-4696-4f58-a22e-238043713cd2', (SELECT id FROM translation_keys WHERE key = 'templates.mine'), 'en', 'My templates'),
    ('51816758-bbf9-4840-9791-0b5d2eed356e', (SELECT id FROM translation_keys WHERE key = 'columns.removeQuestion'), 'ar', 'حذف العمود «{0}»؟ تُحذف قيمه من {1} قيدًا، ويبقى في السجل ما كان عليه.'),
    ('42a61b6e-b3ae-4d14-993c-d371dd9aa21a', (SELECT id FROM translation_keys WHERE key = 'columns.removeQuestion'), 'en', 'Delete the column {0}? Its values go from {1} entries; History keeps what was there.'),
    ('2e182992-dfab-481a-a459-d68ada9729f6', (SELECT id FROM translation_keys WHERE key = 'history.thing.template'), 'ar', 'قالب'),
    ('07b4f3fb-c447-4e9d-9aa5-0b7afe3d2e21', (SELECT id FROM translation_keys WHERE key = 'history.thing.template'), 'en', 'template');

-- A new project's structure comes from a template now, the default or one of its maker's (redix-api #111 D1): a source that is neither is
-- refused unknownSource, whose words say so.
UPDATE translations SET value = 'اختر القالب الافتراضي أو أحد قوالبك' WHERE translation_key_id = (SELECT id FROM translation_keys WHERE key = 'projects.unknownSource') AND language = 'ar';
UPDATE translations SET value = 'Choose the default template or one of yours' WHERE translation_key_id = (SELECT id FROM translation_keys WHERE key = 'projects.unknownSource') AND language = 'en';
