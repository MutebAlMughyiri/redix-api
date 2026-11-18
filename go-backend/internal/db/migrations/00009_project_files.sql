-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- ManageProjectFiles, «ملفات المشروع», opens a project's file: its export, whole or its settings, and its load (redix-api #130, #115, #114,
-- D2). project_permissions is rebuilt for its CHECK, as 00008 did, with user_projects around it.
DROP VIEW user_projects;
CREATE TABLE project_permissions_new (
    id TEXT NOT NULL,
    project_id TEXT NOT NULL,
    user_id TEXT NOT NULL,
    permission TEXT CHECK (length(permission) <= 30) NOT NULL,
    PRIMARY KEY (id),
    FOREIGN KEY (project_id) REFERENCES projects (id),
    FOREIGN KEY (user_id) REFERENCES users (id),
    CHECK ((permission='GenerateReports' OR permission='SeeReports' OR permission='MoveMoney' OR permission='ApproveEntries' OR permission='AttachFiles' OR permission='RemoveApprovedEntries' OR permission='DeleteEntries' OR permission='ManageAnyEntry' OR permission='RecordEntries' OR permission='ChargeAnyAccount' OR permission='AddSupplier' OR permission='ManageSettings' OR permission='ManageStructure' OR permission='ManageProject' OR permission='SeeChosenCapital' OR permission='SeeAllCapital' OR permission='ReadProject' OR permission='ManageUsers' OR permission='ApproveProjects' OR permission='SeeProjectHistory' OR permission='ManageProjectFiles') AND permission<>'ApproveProjects')
) STRICT;
INSERT INTO project_permissions_new (id, project_id, user_id, permission) SELECT id, project_id, user_id, permission FROM project_permissions;
DROP TABLE project_permissions;
ALTER TABLE project_permissions_new RENAME TO project_permissions;
CREATE UNIQUE INDEX ix_project_permissions_project_id_user_id_permission ON project_permissions (project_id, user_id, permission);
CREATE INDEX ix_project_permissions_user_id ON project_permissions (user_id);

CREATE VIEW user_projects AS
SELECT project_permissions.user_id,
       project_permissions.project_id,
       projects.name AS project_name,
       json_group_array(project_permissions.permission) AS permissions,
       COALESCE((SELECT role_name FROM project_role_names
                 WHERE project_role_names.project_id = project_permissions.project_id AND project_role_names.user_id = project_permissions.user_id), '') AS role_name,
       (SELECT json_group_array(partner_id) FROM (SELECT partner_id FROM chosen_partners
                 WHERE chosen_partners.project_id = project_permissions.project_id AND chosen_partners.user_id = project_permissions.user_id ORDER BY id)) AS partner_ids,
       EXISTS (SELECT 1 FROM inactive_members
               WHERE inactive_members.project_id = project_permissions.project_id AND inactive_members.user_id = project_permissions.user_id) AS is_inactive
FROM project_permissions JOIN projects ON projects.id = project_permissions.project_id
GROUP BY project_permissions.user_id, project_permissions.project_id;

-- Nobody loses what they could do (R17, D8): the load needed ManageProject, so whoever holds it in a project holds ManageProjectFiles there.
INSERT INTO project_permissions (id, project_id, user_id, permission)
SELECT lower(substr(h, 1, 8) || '-' || substr(h, 9, 4) || '-' || substr(h, 13, 4) || '-' || substr(h, 17, 4) || '-' || substr(h, 21, 12)),
       project_id, user_id, 'ManageProjectFiles'
FROM (SELECT hex(randomblob(16)) AS h, project_id, user_id FROM project_permissions WHERE permission = 'ManageProject');

-- The words of «تصدير ملف», of the load's preview and of the tick; «تصدير الإعدادات», the grayed button's, goes.
DELETE FROM translations WHERE translation_key_id = (SELECT id FROM translation_keys WHERE key = 'projects.exportSettings');
DELETE FROM translation_keys WHERE key = 'projects.exportSettings';

INSERT INTO translation_keys (id, key, description) VALUES
    ('0d5a9a83-242b-436d-b39e-0320da1165ec', 'permissions.manageProjectFiles', ''),
    ('6db54bc1-9305-460f-9e36-61b1dbf9c56b', 'permissions.manageProjectFilesHint', ''),
    ('6ad48710-caac-4666-937f-2273dca762a9', 'projects.exportFile', ''),
    ('6ea953a1-8a30-4143-bc37-90140acf22dd', 'projects.exportWhole', ''),
    ('81a4d5b0-22d9-44cf-98ac-337e8e61f83d', 'projects.exportWholeHint', ''),
    ('74993826-9766-4e34-9402-bd43467daa4b', 'projects.exportSettingsOnly', ''),
    ('6b618acb-d916-4e06-9d71-78a1998601c8', 'projects.exportSettingsHint', ''),
    ('1541a542-7e74-4618-8501-466287858754', 'projects.settingsFileName', ''),
    ('589a4d97-ff16-4e87-9300-13349c58a32f', 'projects.loadFile.adds', ''),
    ('ec94fdfe-c066-453f-8018-34db668c543f', 'projects.loadFile.skips', ''),
    ('c6b0deaf-56fa-45be-a519-9176e7b988ba', 'projects.loadFile.part.categories', ''),
    ('12d6a2b3-c215-4520-b2cf-2c2027f12f2f', 'projects.loadFile.part.items', ''),
    ('b2560f7c-1fc6-481d-b283-388be902aa4b', 'projects.loadFile.part.tables', ''),
    ('ced1c618-904c-4837-8447-630eb2c32b15', 'projects.loadFile.part.columns', ''),
    ('1f4a4624-d2f3-48c9-8a2a-e72ffdf987e3', 'projects.loadFile.part.defaultColumns', ''),
    ('0b2ea9ff-3245-4a27-a2ac-3c3d70e338b1', 'projects.loadFile.part.paymentMethods', ''),
    ('4a1a5a4a-33c1-4d25-9c69-4cc75fc5846f', 'projects.loadFile.part.suppliers', ''),
    ('01cf3afb-6fdd-4715-a174-8eff073696d7', 'projects.loadFile.part.entries', '');

INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('1ece36a1-392f-41cb-9e19-5adf312704b4', (SELECT id FROM translation_keys WHERE key = 'permissions.manageProjectFiles'), 'ar', 'ملفات المشروع'),
    ('92bc4e29-ed80-4bd3-9427-d77f143989a3', (SELECT id FROM translation_keys WHERE key = 'permissions.manageProjectFiles'), 'en', 'Project files'),
    ('f73086e4-9758-4780-864d-50c07667c068', (SELECT id FROM translation_keys WHERE key = 'permissions.manageProjectFilesHint'), 'ar', 'يصدّر ملف المشروع كاملاً أو إعداداته، ويحمّل ملفاً إلى المشروع.'),
    ('141f3873-f81c-430b-8161-a0db38174a1f', (SELECT id FROM translation_keys WHERE key = 'permissions.manageProjectFilesHint'), 'en', 'Exports the project''s file, whole or its settings, and loads a file into the project.'),
    ('755997f5-d586-4755-b657-09c8fce225f6', (SELECT id FROM translation_keys WHERE key = 'projects.exportFile'), 'ar', 'تصدير ملف'),
    ('009f7ce8-cc6d-4a45-9fde-02910ed1dd39', (SELECT id FROM translation_keys WHERE key = 'projects.exportFile'), 'en', 'Export a file'),
    ('ddf8a2b5-9cc5-4713-a723-43293e58280a', (SELECT id FROM translation_keys WHERE key = 'projects.exportWhole'), 'ar', 'المشروع كاملاً'),
    ('5a3476bd-bd0f-467e-b073-22d33bcf4ccf', (SELECT id FROM translation_keys WHERE key = 'projects.exportWhole'), 'en', 'The whole project'),
    ('e40e9259-400c-46e6-8291-9dae75c5ba6a', (SELECT id FROM translation_keys WHERE key = 'projects.exportWholeHint'), 'ar', 'التصنيفات والبنود والجداول والقيود المعتمدة والأرصدة الفعلية'),
    ('57018b2e-37e0-410d-ba63-ad446dc1a3b1', (SELECT id FROM translation_keys WHERE key = 'projects.exportWholeHint'), 'en', 'Categories, items, tables, approved entries and actual balances'),
    ('96f453ae-e7b6-478d-b218-71046acc7622', (SELECT id FROM translation_keys WHERE key = 'projects.exportSettingsOnly'), 'ar', 'الإعدادات فقط'),
    ('bc421423-0283-4a56-a286-2267df21bd68', (SELECT id FROM translation_keys WHERE key = 'projects.exportSettingsOnly'), 'en', 'Settings only'),
    ('c6cfe32e-b6ab-4ed4-975d-5efa55f6077e', (SELECT id FROM translation_keys WHERE key = 'projects.exportSettingsHint'), 'ar', 'التصنيفات والبنود والجداول والأعمدة وطرق الدفع والموردون'),
    ('40963768-0fbf-479c-992d-61d04089d989', (SELECT id FROM translation_keys WHERE key = 'projects.exportSettingsHint'), 'en', 'Categories, items, tables, columns, payment methods and suppliers'),
    ('83f39abf-9eee-4f97-a4be-16b362e5d5d9', (SELECT id FROM translation_keys WHERE key = 'projects.settingsFileName'), 'ar', '{0} - الإعدادات'),
    ('154b7e50-bf58-4a27-9559-9572a8689759', (SELECT id FROM translation_keys WHERE key = 'projects.settingsFileName'), 'en', '{0} - settings'),
    ('96249d9d-1dad-4517-8435-5f98cd1b2afa', (SELECT id FROM translation_keys WHERE key = 'projects.loadFile.adds'), 'ar', 'سيُضاف: {0}'),
    ('773ff665-670e-4d03-93d4-189af65c33ed', (SELECT id FROM translation_keys WHERE key = 'projects.loadFile.adds'), 'en', 'To add: {0}'),
    ('1b3dcf1f-e339-4a42-87da-ba571463d447', (SELECT id FROM translation_keys WHERE key = 'projects.loadFile.skips'), 'ar', 'موجود فيبقى كما هو: {0}'),
    ('a0c9f230-f552-45a5-9b6a-6993de373120', (SELECT id FROM translation_keys WHERE key = 'projects.loadFile.skips'), 'en', 'There already, left as it is: {0}'),
    ('4acedd02-80c2-4e95-b7d5-58cc45dbf719', (SELECT id FROM translation_keys WHERE key = 'projects.loadFile.part.categories'), 'ar', 'تصنيفات {0}'),
    ('c4efe5ba-349e-44d6-82a5-ed5e5e9bda84', (SELECT id FROM translation_keys WHERE key = 'projects.loadFile.part.categories'), 'en', 'categories {0}'),
    ('4a05805a-99db-4377-a123-5559e94a0edd', (SELECT id FROM translation_keys WHERE key = 'projects.loadFile.part.items'), 'ar', 'بنود {0}'),
    ('1d4fcce7-3e40-4c61-b292-ca16b31d2af6', (SELECT id FROM translation_keys WHERE key = 'projects.loadFile.part.items'), 'en', 'items {0}'),
    ('0a4d4a13-a271-4ec8-b1a4-32dd0198df9a', (SELECT id FROM translation_keys WHERE key = 'projects.loadFile.part.tables'), 'ar', 'جداول {0}'),
    ('ba0c4a94-f025-433f-a088-5d975222d991', (SELECT id FROM translation_keys WHERE key = 'projects.loadFile.part.tables'), 'en', 'tables {0}'),
    ('96b80f00-bbc9-42fa-ae9a-f256eba849e2', (SELECT id FROM translation_keys WHERE key = 'projects.loadFile.part.columns'), 'ar', 'أعمدة {0}'),
    ('153f39ea-f39e-4deb-a8ad-7ae1d5c8cde0', (SELECT id FROM translation_keys WHERE key = 'projects.loadFile.part.columns'), 'en', 'columns {0}'),
    ('3771d1d7-dce8-44a6-8966-ba269b06c782', (SELECT id FROM translation_keys WHERE key = 'projects.loadFile.part.defaultColumns'), 'ar', 'أعمدة افتراضية {0}'),
    ('71bde5ef-88d7-427a-840d-78cd74b0eaa8', (SELECT id FROM translation_keys WHERE key = 'projects.loadFile.part.defaultColumns'), 'en', 'default columns {0}'),
    ('95b73f83-079e-4d43-ba00-6d1a099b71b3', (SELECT id FROM translation_keys WHERE key = 'projects.loadFile.part.paymentMethods'), 'ar', 'طرق دفع {0}'),
    ('44422b45-4ccf-4f3e-a7bf-f16aff7fbc92', (SELECT id FROM translation_keys WHERE key = 'projects.loadFile.part.paymentMethods'), 'en', 'payment methods {0}'),
    ('6b81c177-6583-4c4f-9487-b95ab41a3742', (SELECT id FROM translation_keys WHERE key = 'projects.loadFile.part.suppliers'), 'ar', 'موردون {0}'),
    ('8b86002d-f01f-41b8-869b-d2b83d37da85', (SELECT id FROM translation_keys WHERE key = 'projects.loadFile.part.suppliers'), 'en', 'suppliers {0}'),
    ('74a12784-0285-41ea-9a18-9b8fd94d3d88', (SELECT id FROM translation_keys WHERE key = 'projects.loadFile.part.entries'), 'ar', 'قيود {0}'),
    ('5c61e228-ea83-4a5b-b5b2-5396e9d9c97f', (SELECT id FROM translation_keys WHERE key = 'projects.loadFile.part.entries'), 'en', 'entries {0}');
