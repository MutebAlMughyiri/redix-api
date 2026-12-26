-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- An item is deleted while it holds no table, asked first, under a permission of its own, «حذف البنود» (the owner, 26 Dec 2026: every create,
-- read, update and delete has its own permission); whoever deletes categories today is given it, so nobody loses what they could do.
-- project_permissions is rebuilt with it in its CHECK, as SQLite cannot change a CHECK in place, and the two views reading it with it.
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
        'ArchiveProject', 'RetrieveProject', 'RecordPartnersEquity', 'SeePartnersEquity', 'DeleteItems'))
) STRICT;
INSERT INTO project_permissions_new (id, project_id, user_id, permission)
SELECT id, project_id, user_id, permission FROM project_permissions;
INSERT INTO project_permissions_new (id, project_id, user_id, permission)
SELECT lower(hex(randomblob(4)) || '-' || hex(randomblob(2)) || '-7' || substr(hex(randomblob(2)), 2) || '-8' || substr(hex(randomblob(2)), 2) || '-' || hex(randomblob(6))),
       project_id, user_id, 'DeleteItems'
FROM project_permissions WHERE permission = 'DeleteCategories';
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

-- The permission's words, and why an item holding a table is not deleted.
INSERT INTO translation_keys (id, key, description) VALUES
    ('68e7e61d-a6f4-4e21-928e-d217ef371d7e', 'permissions.deleteItems', ''),
    ('bc8b04bf-3ab0-4f5a-8484-e0830e0f3eab', 'permissions.deleteItemsHint', ''),
    ('32dabee1-2b9b-48d0-a1fa-7f31c6bee158', 'categories.itemHasTables', '');

INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('5cde3f84-d002-4870-8ec3-4cf3b42e0157', (SELECT id FROM translation_keys WHERE key = 'permissions.deleteItems'), 'ar', 'حذف البنود'),
    ('0087b26b-3da3-4490-a5fc-dd63bd03f9a1', (SELECT id FROM translation_keys WHERE key = 'permissions.deleteItems'), 'en', 'Delete items'),
    ('503da8ad-b1cc-47f1-aee2-93dd8fc42c69', (SELECT id FROM translation_keys WHERE key = 'permissions.deleteItemsHint'), 'ar', 'يحذف بنداً لا جداول فيه.'),
    ('f1005651-9082-4ec1-93c1-858265ecad3b', (SELECT id FROM translation_keys WHERE key = 'permissions.deleteItemsHint'), 'en', 'Deletes an item holding no table.'),
    ('8e4c012f-1019-4ea0-9ee3-67f2d68f88ad', (SELECT id FROM translation_keys WHERE key = 'categories.itemHasTables'), 'ar', 'احذف جداوله أولًا.'),
    ('0214b708-7013-4475-ba33-5399260d0129', (SELECT id FROM translation_keys WHERE key = 'categories.itemHasTables'), 'en', 'Delete its tables first.');

-- +goose Down
SELECT 1;
