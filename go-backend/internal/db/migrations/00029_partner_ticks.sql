-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- A partner is a table a person sees when it is ticked for them, as every other table (the owner, 24 Nov 2026, redix-api #184 D1): the
-- capital permissions «رأس مال كل الشركاء» and «رأس مال شركاء محددين» and the partners chosen under them go. Who saw every partner sees every
-- partner's table, who saw chosen ones sees those, who saw none has every partner unticked (D4), so nobody gains or loses sight. A retrieved
-- archive of an earlier release is brought up through this migration too, its chosen partners converted the same way.
CREATE TABLE unseen_partners (
    id TEXT NOT NULL,
    project_id TEXT NOT NULL,
    user_id TEXT NOT NULL,
    partner_id TEXT NOT NULL,
    PRIMARY KEY (id),
    FOREIGN KEY (project_id) REFERENCES projects (id),
    FOREIGN KEY (user_id) REFERENCES users (id),
    FOREIGN KEY (partner_id) REFERENCES partners (id) ON DELETE CASCADE
) STRICT;
CREATE UNIQUE INDEX ix_unseen_partners_project_id_user_id_partner_id ON unseen_partners (project_id, user_id, partner_id);
CREATE INDEX ix_unseen_partners_user_id ON unseen_partners (user_id);
CREATE INDEX ix_unseen_partners_partner_id ON unseen_partners (partner_id);

INSERT INTO unseen_partners (id, project_id, user_id, partner_id)
SELECT lower(substr(h, 1, 8) || '-' || substr(h, 9, 4) || '-' || substr(h, 13, 4) || '-' || substr(h, 17, 4) || '-' || substr(h, 21, 12)),
       project_id, user_id, partner_id
FROM (SELECT hex(randomblob(16)) AS h, members.project_id, members.user_id, partners.id AS partner_id
      FROM project_permissions AS members JOIN partners ON partners.project_id = members.project_id
      WHERE members.permission = 'ReadProject'
        AND NOT EXISTS (SELECT 1 FROM project_permissions AS held WHERE held.project_id = members.project_id AND held.user_id = members.user_id
                        AND held.permission = 'SeeAllCapital')
        AND NOT EXISTS (SELECT 1 FROM project_permissions AS held JOIN chosen_partners ON chosen_partners.project_id = held.project_id
                        AND chosen_partners.user_id = held.user_id
                        WHERE held.project_id = members.project_id AND held.user_id = members.user_id AND held.permission = 'SeeChosenCapital'
                          AND chosen_partners.partner_id = partners.id));

-- A request waiting with a capital permission asks it no more.
UPDATE permission_requests SET
    gives = (SELECT json_group_array(value) FROM json_each(permission_requests.gives) WHERE value NOT IN ('SeeAllCapital', 'SeeChosenCapital')),
    takes = (SELECT json_group_array(value) FROM json_each(permission_requests.takes) WHERE value NOT IN ('SeeAllCapital', 'SeeChosenCapital'));

-- An entry's table, the one owner of it every sum reads (#106 G1): a capital movement's is its partner's now, as Go's facts.tableOf counts it
-- (#76 row 359), so an unticked partner leaves a person's sums as any table does (#184 D5).
DROP VIEW entry_tables;
CREATE VIEW entry_tables AS
SELECT entry_id, contract_id AS table_id FROM contractor_payment_details
UNION ALL
SELECT entry_id, subgroup_id FROM expense_details WHERE entry_id NOT IN (SELECT entry_id FROM contractor_payment_details)
UNION ALL
SELECT entry_id, subgroup_id FROM revenue_details
UNION ALL
SELECT entry_id, partner_id FROM capital_movement_details;

-- project_permissions is rebuilt for its CHECK without the two capital permissions, as 00008 and 00009 did, with user_projects around it,
-- which tells each person the tables they do not see from unseen_tables, and no chosen partners.
DROP VIEW user_projects;
DELETE FROM project_permissions WHERE permission IN ('SeeAllCapital', 'SeeChosenCapital');
CREATE TABLE project_permissions_new (
    id TEXT NOT NULL,
    project_id TEXT NOT NULL,
    user_id TEXT NOT NULL,
    permission TEXT CHECK (length(permission) <= 30) NOT NULL,
    PRIMARY KEY (id),
    FOREIGN KEY (project_id) REFERENCES projects (id),
    FOREIGN KEY (user_id) REFERENCES users (id),
    CHECK ((permission='GenerateReports' OR permission='SeeReports' OR permission='MoveMoney' OR permission='ApproveEntries' OR permission='AttachFiles' OR permission='RemoveApprovedEntries' OR permission='DeleteEntries' OR permission='ManageAnyEntry' OR permission='RecordEntries' OR permission='ChargeAnyAccount' OR permission='AddSupplier' OR permission='ManageSettings' OR permission='ManageStructure' OR permission='ManageProject' OR permission='ReadProject' OR permission='ManageUsers' OR permission='ApproveProjects' OR permission='SeeProjectHistory' OR permission='ManageProjectFiles') AND permission<>'ApproveProjects')
) STRICT;
INSERT INTO project_permissions_new (id, project_id, user_id, permission) SELECT id, project_id, user_id, permission FROM project_permissions;
DROP TABLE project_permissions;
ALTER TABLE project_permissions_new RENAME TO project_permissions;
CREATE UNIQUE INDEX ix_project_permissions_project_id_user_id_permission ON project_permissions (project_id, user_id, permission);
CREATE INDEX ix_project_permissions_user_id ON project_permissions (user_id);
DROP TABLE chosen_partners;

-- The tables a person does not see, the one answer every reader asks (D2, D3): the groups, the contracts and the partners unticked for them,
-- but none in a project whose users they manage, who see every table so a waiting entry always has someone to approve it, and never the
-- partner they sign in as.
CREATE VIEW unseen_tables AS
SELECT project_id, user_id, table_id FROM (
    SELECT project_id, user_id, subgroup_id AS table_id FROM unseen_groups
    UNION ALL
    SELECT project_id, user_id, contract_id FROM unseen_contracts
    UNION ALL
    SELECT unseen_partners.project_id, unseen_partners.user_id, unseen_partners.partner_id FROM unseen_partners
    WHERE NOT EXISTS (SELECT 1 FROM partner_users WHERE partner_users.partner_id = unseen_partners.partner_id
                      AND partner_users.user_id = unseen_partners.user_id)) AS unticked
WHERE NOT EXISTS (SELECT 1 FROM project_permissions WHERE project_permissions.project_id = unticked.project_id
                  AND project_permissions.user_id = unticked.user_id AND project_permissions.permission = 'ManageUsers');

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

-- The words the capital ticks showed go with them; their names stay, which a History line given or taken before still says. The two rules the
-- ticks follow get their words.
DELETE FROM translations WHERE translation_key_id IN (SELECT id FROM translation_keys WHERE key IN
    ('permissions.seeAllCapitalHint', 'permissions.seeChosenCapitalHint', 'permissions.capitalGroup'));
DELETE FROM translation_keys WHERE key IN ('permissions.seeAllCapitalHint', 'permissions.seeChosenCapitalHint', 'permissions.capitalGroup');
INSERT INTO translation_keys (id, key, description) VALUES
    ('5c7f3d2e-9b41-4e8a-a6d3-1f0b2c4e6a71', 'permissions.managerSeesEveryTable', ''),
    ('8e2a6b14-3d5c-4f97-b1a8-6c0d9e7f2b35', 'permissions.partnerSeesOwnTable', '');
INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('a41d7e93-6c2b-4f05-8e1a-3b9c5d7f0e26', '5c7f3d2e-9b41-4e8a-a6d3-1f0b2c4e6a71', 'ar', 'من يدير المستخدمين يرى كل الجداول.'),
    ('b62e8f04-7d3c-4a16-9f2b-4c0d6e8a1f37', '5c7f3d2e-9b41-4e8a-a6d3-1f0b2c4e6a71', 'en', 'Whoever manages the users sees every table.'),
    ('c73f9a15-8e4d-4b27-a03c-5d1e7f9b2a48', '8e2a6b14-3d5c-4f97-b1a8-6c0d9e7f2b35', 'ar', 'يرى الشريك جدوله دائماً.'),
    ('d84a0b26-9f5e-4c38-b14d-6e2f8a0c3b59', '8e2a6b14-3d5c-4f97-b1a8-6c0d9e7f2b35', 'en', 'A partner always sees their own table.');
