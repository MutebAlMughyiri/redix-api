-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- A table moves to another enabled item of its side with its entries, and a contract with its payments (redix-api #200 D1, D3): the item a
-- table's popup asks, the refusal of an item it cannot move to, and the refusal of a contract with payments, which is gone.
INSERT INTO translation_keys (id, key, description) VALUES
    ('4c4c9e67-88b6-4b2e-b93d-a41808a6cd49', 'tables.item', ''),
    ('d437a379-2d00-4323-9081-e71b2bf4f073', 'categories.tableItemNotOffered', '');
INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('a84d6245-03a6-436e-8f42-dea542c457af', '4c4c9e67-88b6-4b2e-b93d-a41808a6cd49', 'ar', 'البند'),
    ('bbcb720b-c3fc-44b6-8501-75e89f343b3f', '4c4c9e67-88b6-4b2e-b93d-a41808a6cd49', 'en', 'Item'),
    ('1abaf773-dff0-4a9b-880c-155e549e4055', 'd437a379-2d00-4323-9081-e71b2bf4f073', 'ar', 'اختر بندًا غير معطّل من الجانب نفسه.'),
    ('df48fb2f-2c1c-4a00-a582-93392fb70721', 'd437a379-2d00-4323-9081-e71b2bf4f073', 'en', 'Choose an item of the same side that is not disabled.');

DELETE FROM translations WHERE translation_key_id IN (SELECT id FROM translation_keys WHERE key IN ('categories.contractHasPayments', 'contracts.contractHasPayments'));
DELETE FROM translation_keys WHERE key IN ('categories.contractHasPayments', 'contracts.contractHasPayments');

-- +goose Down
SELECT 1;
