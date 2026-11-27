-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- One check, one word (redix-api #107 R4): a rejection's reason answers reasonRequired when empty and invalidReason when too long, on an entry and on
-- a registered project as on a permission request. An entry's rejection gains the word for a reason too long, and a registered project's the word
-- for none.
INSERT INTO translation_keys (id, key, description) VALUES
    ('6ab944d2-0b8c-4cb2-95dc-78749cda97ae', 'approvals.invalidReason', ''),
    ('340599e4-657e-45e7-826d-f2419b432dbc', 'registered.reasonRequired', '');
INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('93b046c4-be41-428c-9bc9-02ae7e95cc39', '6ab944d2-0b8c-4cb2-95dc-78749cda97ae', 'ar', 'السبب أطول من 500 حرف'),
    ('b4c6edeb-cf26-4f8d-8c12-c0a70ac4767f', '6ab944d2-0b8c-4cb2-95dc-78749cda97ae', 'en', 'The reason is longer than 500 letters'),
    ('8369d328-eca2-4064-ae09-23c8582570bb', '340599e4-657e-45e7-826d-f2419b432dbc', 'ar', 'اذكر سبب الرفض.'),
    ('ec4d8bbf-1a0b-4071-b6a1-1cc98af94d4b', '340599e4-657e-45e7-826d-f2419b432dbc', 'en', 'Say why it is rejected.');
