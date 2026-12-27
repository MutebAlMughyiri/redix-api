-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- Deleting a contract and taking a person out of a project each have a permission of their own, «حذف العقود» and «إزالة المستخدمين» (the owner,
-- 27 Dec 2026, findings rows 668 and 669: every create, read, update, delete and disable of a thing has its own permission, 26 Dec 2026); whoever
-- edits contracts and whoever grants permissions today are given them, so nobody loses what they could do. project_permissions is rebuilt with them
-- in its CHECK, as SQLite cannot change a CHECK in place, and the two views reading it with it.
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
        'ArchiveProject', 'RetrieveProject', 'RecordPartnersEquity', 'SeePartnersEquity', 'DeleteItems',
        'DeleteContracts', 'RemoveUsers'))
) STRICT;
INSERT INTO project_permissions_new (id, project_id, user_id, permission)
SELECT id, project_id, user_id, permission FROM project_permissions;
INSERT INTO project_permissions_new (id, project_id, user_id, permission)
SELECT lower(hex(randomblob(4)) || '-' || hex(randomblob(2)) || '-7' || substr(hex(randomblob(2)), 2) || '-8' || substr(hex(randomblob(2)), 2) || '-' || hex(randomblob(6))),
       project_id, user_id, CASE permission WHEN 'EditContracts' THEN 'DeleteContracts' ELSE 'RemoveUsers' END
FROM project_permissions WHERE permission IN ('EditContracts', 'GrantPermissions');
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


-- The two permissions' words; editing contracts no longer deletes a contract's table.
INSERT INTO translation_keys (id, key, description) VALUES
    ('8d1233c0-035e-4404-be2a-40e2fe263513', 'permissions.deleteContracts', ''),
    ('957af116-a487-4e51-a75f-b29b55ffcd62', 'permissions.deleteContractsHint', ''),
    ('90519ce6-e7ac-4e91-8b49-35448374aa97', 'permissions.removeUsers', ''),
    ('63e17469-31cd-4db8-9811-ccb84a1761cc', 'permissions.removeUsersHint', '');

INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('b3f3e890-cbe1-47ec-b3d7-4db495727ba9', (SELECT id FROM translation_keys WHERE key = 'permissions.deleteContracts'), 'ar', 'حذف العقود'),
    ('aa1ec1fb-fe81-4f20-aa5b-9b147de69b31', (SELECT id FROM translation_keys WHERE key = 'permissions.deleteContracts'), 'en', 'Delete contracts'),
    ('cf127b6f-d389-4f78-827a-b5a8d09ed0b1', (SELECT id FROM translation_keys WHERE key = 'permissions.deleteContractsHint'), 'ar', 'يحذف جدول عقد لا قيود فيه.'),
    ('319da976-a5a0-45fb-a700-291efa77f2d6', (SELECT id FROM translation_keys WHERE key = 'permissions.deleteContractsHint'), 'en', 'Deletes a contract table holding no entry.'),
    ('14cabf6b-e0a6-4161-9db5-0cd7d79e8e1b', (SELECT id FROM translation_keys WHERE key = 'permissions.removeUsers'), 'ar', 'إزالة المستخدمين'),
    ('5065d315-4eae-4cfd-b3ac-88fc677484b4', (SELECT id FROM translation_keys WHERE key = 'permissions.removeUsers'), 'en', 'Remove users'),
    ('2ad959cd-c3a4-4c8e-86c9-35097a0add65', (SELECT id FROM translation_keys WHERE key = 'permissions.removeUsersHint'), 'ar', 'يُخرج شخصاً من المشروع.'),
    ('a05151e4-380b-4402-afcc-ba1de1dfd7de', (SELECT id FROM translation_keys WHERE key = 'permissions.removeUsersHint'), 'en', 'Takes a person out of the project.');

UPDATE translations SET value = 'يعدّل العقد وشروطه.'
WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'permissions.editContractsHint');
UPDATE translations SET value = 'Changes a contract and its terms.'
WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'permissions.editContractsHint');

-- +goose Down
SELECT 1;
