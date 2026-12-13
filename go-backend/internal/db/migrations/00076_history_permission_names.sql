-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- History names a permission given or taken by its name, as the database keeps it, rather than by its place in a list the code kept (findings
-- row 551): that list had to keep nine permissions nobody holds, so a line written before still named them. Each line's number becomes the name
-- at that place, as History read it until now; a number at no place, which named nothing, becomes no name. An archive taken before keeps its
-- lines as it took them, since a retrieve keeps the server's History and never writes an archive's back. The append-only guard (AC-21.1) is
-- lifted for this one change and put back as it was, as 00047 did.
DROP TRIGGER history_is_append_only_update;
WITH named (number, name) AS (VALUES
    (0, 'ApproveProjects'), (1, 'ManageUsers'), (2, 'ReadProject'), (3, 'SeeAllCapital'), (4, 'SeeChosenCapital'), (5, 'ManageProject'),
    (6, 'ManageStructure'), (7, 'ManageSettings'), (8, 'AddSupplier'), (9, 'ChargeAnyAccount'), (10, 'RecordEntries'), (11, 'ManageAnyEntry'),
    (12, 'DeleteEntries'), (13, 'RemoveApprovedEntries'), (14, 'AttachFiles'), (15, 'ApproveEntries'), (16, 'MoveMoney'), (17, 'SeeReports'),
    (18, 'GenerateReports'), (19, 'SeeProjectHistory'), (20, 'ManageProjectFiles'), (21, 'SeeSummary'), (22, 'SeeOthersEntries'),
    (23, 'RecordRevenue'), (24, 'SendEntries'), (25, 'DescribeEntries'), (26, 'AttachInvoices'), (27, 'RestoreEntries'), (28, 'SeeApprovals'),
    (29, 'RejectEntries'), (30, 'SeeApprovalHistory'), (31, 'SeeAccounts'), (32, 'SeeAccountHistory'), (33, 'AddAccounts'), (34, 'EditAccounts'),
    (35, 'DisableAccounts'), (36, 'DeleteAccounts'), (37, 'TransferMoney'), (38, 'ReconcileAccounts'), (39, 'SeeSuppliers'), (40, 'EditSuppliers'),
    (41, 'DisableSuppliers'), (42, 'ApproveSuppliers'), (43, 'SeeContracts'), (44, 'AddContracts'), (45, 'EditContracts'), (46, 'DisableContracts'),
    (47, 'AttachContractDocuments'), (48, 'SeeExpenses'), (49, 'SeeRevenue'), (50, 'SeeItemReports'), (51, 'SeeContractReports'),
    (52, 'DownloadReports'), (53, 'SeeVat'), (54, 'DownloadVatStatement'), (55, 'SeeUsers'), (56, 'AddUsers'), (57, 'EditUsers'),
    (58, 'GrantPermissions'), (59, 'TickTables'), (60, 'NameRoles'), (61, 'DisableUsers'), (62, 'SeePermissionRequests'),
    (63, 'ApprovePermissionRequests'), (64, 'RejectPermissionRequests'), (65, 'SeeJoinRequests'), (66, 'ApproveJoinRequests'),
    (67, 'RejectJoinRequests'), (68, 'SeeStructure'), (69, 'AddCategories'), (70, 'EditCategories'), (71, 'DisableCategories'),
    (72, 'DeleteCategories'), (73, 'AddItems'), (74, 'EditItems'), (75, 'DisableItems'), (76, 'AddTables'), (77, 'EditTables'), (78, 'DeleteTables'),
    (79, 'AddColumns'), (80, 'EditColumns'), (81, 'DeleteColumns'), (82, 'SeePaymentMethods'), (83, 'AddPaymentMethods'), (84, 'EditPaymentMethods'),
    (85, 'DisablePaymentMethods'), (86, 'DeletePaymentMethods'), (87, 'EditProject'), (88, 'AddUnits'), (89, 'EditUnits'), (90, 'DeleteUnits'),
    (91, 'CloseProject'), (92, 'SeeDocuments'), (93, 'AddDocuments'), (94, 'DeleteDocuments'), (95, 'ExportProjectFile'), (96, 'ImportProjectFile'),
    (97, 'ArchiveProject'), (98, 'RetrieveProject'))
UPDATE history SET
    before = CASE WHEN json_type(before, '$.Permission') = 'integer'
        THEN json_set(before, '$.Permission', coalesce((SELECT name FROM named WHERE number = json_extract(history.before, '$.Permission')), ''))
        ELSE before END,
    after = CASE WHEN json_type(after, '$.Permission') = 'integer'
        THEN json_set(after, '$.Permission', coalesce((SELECT name FROM named WHERE number = json_extract(history.after, '$.Permission')), ''))
        ELSE after END
WHERE table_name = 'ProjectPermissions';
-- +goose StatementBegin
CREATE TRIGGER history_is_append_only_update BEFORE UPDATE ON history
BEGIN
    SELECT RAISE(ABORT, 'The History table is append-only: its rows are never changed or deleted (AC-21.1).');
END;
-- +goose StatementEnd

-- +goose Down
SELECT 1;
