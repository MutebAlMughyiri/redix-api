-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- The VAT rate changed on the web by whoever holds ChangeVatRate, a server-wide permission kept as ApproveProjects is (redix-api #198 R1, R7,
-- D2). system_permissions is rebuilt with a CHECK of the two names alone, since SQLite cannot change a CHECK in place; a row naming any other
-- is deleted (none is given since #208), and every ApproveProjects holder is given ChangeVatRate. Then the panel's words.
CREATE TABLE system_permissions_new (
    id TEXT NOT NULL,
    user_id TEXT NOT NULL,
    permission TEXT CHECK (length(permission) <= 30) NOT NULL,
    PRIMARY KEY (id),
    FOREIGN KEY (user_id) REFERENCES users (id),
    CHECK (permission IN ('ApproveProjects', 'ChangeVatRate'))
) STRICT;
INSERT INTO system_permissions_new (id, user_id, permission)
SELECT id, user_id, permission FROM system_permissions WHERE permission = 'ApproveProjects';
INSERT INTO system_permissions_new (id, user_id, permission)
SELECT lower(hex(randomblob(4)) || '-' || hex(randomblob(2)) || '-7' || substr(hex(randomblob(2)), 2) || '-8' || substr(hex(randomblob(2)), 2) || '-' || hex(randomblob(6))),
       user_id, 'ChangeVatRate' FROM system_permissions WHERE permission = 'ApproveProjects';
DROP TABLE system_permissions;
ALTER TABLE system_permissions_new RENAME TO system_permissions;
CREATE UNIQUE INDEX ix_system_permissions_user_id_permission ON system_permissions (user_id, permission);

INSERT INTO translation_keys (id, key, description) VALUES
    ('93f92261-a178-41ff-ac54-55a65398a330', 'sharedSettings.vatRate', ''),
    ('43e80d07-d91c-483f-bfda-c52affd5ac8c', 'vatRate.percent', ''),
    ('6c15ed2e-f248-4b06-9cd7-631ca23860a5', 'vatRate.rate', ''),
    ('bb67632d-1c21-405d-bf06-2ec4698f334c', 'vatRate.explain', ''),
    ('e24ffda2-8b49-40ca-a2de-d5d5355f00fc', 'vatRate.save', ''),
    ('63eaa81f-001f-42ef-b43f-8351f33d1cd8', 'vatRate.invalidVatRate', ''),
    ('6e49657f-6212-4dae-bca7-c81819d5d823', 'vatRate.refused', ''),
    ('221d18a5-0d3a-4abc-a005-e3613f87d58f', 'vatRate.changes', ''),
    ('9a51f1d5-21de-4342-a0fd-ca3053377388', 'vatRate.noChanges', ''),
    ('b71c7d0c-ccb8-4a77-b5c7-57c608f63ea2', 'permissions.changeVatRate', '');

INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('e8156032-aba1-4336-9710-0e7e7178783e', (SELECT id FROM translation_keys WHERE key = 'sharedSettings.vatRate'), 'ar', 'نسبة ضريبة القيمة المضافة'),
    ('5ed90453-0089-4909-99dd-1f73b97537cc', (SELECT id FROM translation_keys WHERE key = 'sharedSettings.vatRate'), 'en', 'VAT rate'),
    ('59960104-baae-4578-a74c-e3225a594e9c', (SELECT id FROM translation_keys WHERE key = 'vatRate.percent'), 'ar', '{0}%'),
    ('06f09c1f-6bd8-48d5-bff8-dd4345c8ac71', (SELECT id FROM translation_keys WHERE key = 'vatRate.percent'), 'en', '{0}%'),
    ('3a19382c-7bf6-401b-ac0f-d3478896a9b6', (SELECT id FROM translation_keys WHERE key = 'vatRate.rate'), 'ar', 'النسبة (%)'),
    ('4da3d059-8ffb-466f-8cbc-691c45b2b2cd', (SELECT id FROM translation_keys WHERE key = 'vatRate.rate'), 'en', 'Rate (%)'),
    ('386e4aee-01ca-418b-8901-9c7e5062b754', (SELECT id FROM translation_keys WHERE key = 'vatRate.explain'), 'ar', 'يُحسب بها كل كشف ضريبة يُنزَّل من الآن، للفترات السابقة أيضًا.'),
    ('fc806eca-712c-4522-a520-a9a556839e5d', (SELECT id FROM translation_keys WHERE key = 'vatRate.explain'), 'en', 'Every VAT statement downloaded from now on is worked out at this rate, older periods too.'),
    ('43ca3803-a6a6-4e2c-999d-475a3338f6dd', (SELECT id FROM translation_keys WHERE key = 'vatRate.save'), 'ar', 'حفظ'),
    ('79dbaf1b-2243-437e-bd34-7f32fd31258f', (SELECT id FROM translation_keys WHERE key = 'vatRate.save'), 'en', 'Save'),
    ('0dfdb140-7208-4acb-a33e-93caccf35524', (SELECT id FROM translation_keys WHERE key = 'vatRate.invalidVatRate'), 'ar', 'النسبة رقم من 0 إلى 100، بمنزلتين عشريتين على الأكثر.'),
    ('c69ee424-ae9e-4236-946f-7f4146fb233a', (SELECT id FROM translation_keys WHERE key = 'vatRate.invalidVatRate'), 'en', 'The rate is a number from 0 to 100, with at most two decimals.'),
    ('ab938b38-a8c5-4ee5-bef2-08b014e376e6', (SELECT id FROM translation_keys WHERE key = 'vatRate.refused'), 'ar', 'تعذّر حفظ النسبة.'),
    ('2125f2c8-91db-4db3-931d-16126b69f772', (SELECT id FROM translation_keys WHERE key = 'vatRate.refused'), 'en', 'The rate could not be saved.'),
    ('ce9ee88f-b841-4adf-9d46-0b7e550a24c4', (SELECT id FROM translation_keys WHERE key = 'vatRate.changes'), 'ar', 'التغييرات'),
    ('7c1a3205-66d5-4bcb-879d-63b17c45e6f3', (SELECT id FROM translation_keys WHERE key = 'vatRate.changes'), 'en', 'Changes'),
    ('852944ef-8638-4c2d-8b45-e3956559faf9', (SELECT id FROM translation_keys WHERE key = 'vatRate.noChanges'), 'ar', 'لم تتغير النسبة منذ البداية.'),
    ('09017830-2ba7-4856-aa06-3ccdf8d36ad4', (SELECT id FROM translation_keys WHERE key = 'vatRate.noChanges'), 'en', 'The rate has not changed since the start.'),
    ('954a58b0-b53e-4b7c-a301-b43628dd9084', (SELECT id FROM translation_keys WHERE key = 'permissions.changeVatRate'), 'ar', 'تغيير نسبة ضريبة القيمة المضافة'),
    ('c89ff1a7-ce26-4174-aa8d-db5d5dbddf8b', (SELECT id FROM translation_keys WHERE key = 'permissions.changeVatRate'), 'en', 'Change the VAT rate');

-- +goose Down
SELECT 1;
