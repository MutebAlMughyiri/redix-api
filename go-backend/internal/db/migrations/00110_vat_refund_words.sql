-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- The VAT refund page's words: its list's columns, as the statement's workbook titles them, its files' button, what it says under the list and
-- of an empty period and of an entry whose file is missing (the owner, 28 Dec 2026, redix-app #113). The page fills its days from a year's quarters,
-- so the app's choice of a quarter, a half-year or custom days goes, with its words.
INSERT INTO translation_keys (id, key, description) VALUES
    ('0e31929b-ca10-4f9f-9e5b-2da010688c8e', 'vat.files', ''),
    ('19e0fac3-ab43-4541-92b3-5ec1d00af0aa', 'vat.withoutFiles', ''),
    ('5b8e1bc9-aa72-4db2-a272-db444c7d0bdc', 'vat.empty', ''),
    ('887983e8-71f3-4584-8f1d-9423da729982', 'vat.attachmentMissing', ''),
    ('5cc14985-6bb1-4a89-a33b-bb4ac9ba9c44', 'vat.date', ''),
    ('aac085da-a2ef-48bb-81c2-44bbe96684cd', 'vat.party', ''),
    ('2967582f-e3b2-4ef8-b25b-fc147b41976d', 'vat.description', ''),
    ('0addfe8b-24d4-4566-927d-b527c6ba14d0', 'vat.vatNumber', ''),
    ('e396975d-7781-4edc-bcd1-94aaf6691184', 'vat.total', '');
INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('3951831a-fa5c-4953-98f4-7cd5f294aea9', (SELECT id FROM translation_keys WHERE key = 'vat.files'), 'ar', 'المرفقات'),
    ('6879d904-7e30-494a-8b13-51d4fae1ec45', (SELECT id FROM translation_keys WHERE key = 'vat.files'), 'en', 'Attachments'),
    ('b9353425-c8ab-4012-9da8-619d1a9614c4', (SELECT id FROM translation_keys WHERE key = 'vat.withoutFiles'), 'ar', 'بلا مرفق: {0}'),
    ('bd351670-34c7-4d75-817c-adc050aff80b', (SELECT id FROM translation_keys WHERE key = 'vat.withoutFiles'), 'en', 'Without an attachment: {0}'),
    ('885e9d12-768c-4210-b532-4c55beadba46', (SELECT id FROM translation_keys WHERE key = 'vat.empty'), 'ar', 'لا مصروفات معتمدة في هذه الفترة.'),
    ('1da524b6-1600-4922-aa5f-1219ea149806', (SELECT id FROM translation_keys WHERE key = 'vat.empty'), 'en', 'No approved expenses in this period.'),
    ('ee550f70-51cc-44a5-b667-c1ea60af6b61', (SELECT id FROM translation_keys WHERE key = 'vat.attachmentMissing'), 'ar', 'مرفق القيد رقم {0} غير موجود، فلا يُنزَّل ملف المرفقات.'),
    ('4a83aade-bfe1-4f85-ba04-4a950a61634b', (SELECT id FROM translation_keys WHERE key = 'vat.attachmentMissing'), 'en', 'The attachment of entry {0} is missing, so the attachments are not downloaded.'),
    ('88f05616-dbac-430a-a343-58ac9457471f', (SELECT id FROM translation_keys WHERE key = 'vat.date'), 'ar', 'التاريخ'),
    ('20544c58-27fb-45af-9d49-915fe87d9fee', (SELECT id FROM translation_keys WHERE key = 'vat.date'), 'en', 'Date'),
    ('d6fab4c8-4e35-4440-9210-9d2741c2f888', (SELECT id FROM translation_keys WHERE key = 'vat.party'), 'ar', 'اسم الشركة'),
    ('0ff1e69f-791a-4c5b-8f3f-97c7b6baa62e', (SELECT id FROM translation_keys WHERE key = 'vat.party'), 'en', 'Company'),
    ('ac4d5ed3-8acf-41bd-b2f2-98d7a00fe9f2', (SELECT id FROM translation_keys WHERE key = 'vat.description'), 'ar', 'البيان'),
    ('3a5b43ba-1493-4994-a66e-a53cc9aaf59a', (SELECT id FROM translation_keys WHERE key = 'vat.description'), 'en', 'Description'),
    ('1a997128-6a9c-4a60-8905-290dfbf77979', (SELECT id FROM translation_keys WHERE key = 'vat.vatNumber'), 'ar', 'الرقم الضريبي'),
    ('7490d022-91b8-4483-b041-0654a776b39c', (SELECT id FROM translation_keys WHERE key = 'vat.vatNumber'), 'en', 'VAT number'),
    ('80e25868-7f01-4796-b0d7-77aa0581c2b0', (SELECT id FROM translation_keys WHERE key = 'vat.total'), 'ar', 'إجمالي قيمة الفاتورة'),
    ('970cd931-fe96-4516-90eb-23f4fb609acc', (SELECT id FROM translation_keys WHERE key = 'vat.total'), 'en', 'Invoice total');

DELETE FROM translations WHERE translation_key_id IN (SELECT id FROM translation_keys WHERE key IN ('vat.quarter', 'vat.halfYear', 'vat.custom', 'vat.h1', 'vat.h2'));
DELETE FROM translation_keys WHERE key IN ('vat.quarter', 'vat.halfYear', 'vat.custom', 'vat.h1', 'vat.h2');

-- +goose Down
SELECT 1;
