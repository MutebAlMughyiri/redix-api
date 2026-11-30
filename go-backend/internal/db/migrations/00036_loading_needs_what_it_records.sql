-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- Loading a project file records its rows as entries paid from the project's accounts, so it also needs recording expenses and paying from any
-- account (the owner, 1 Dec 2026, findings row 428): the gray Load file's words name them too.
UPDATE translations SET value = 'تحميل ملف المشروع يسجل قيوده ويصرفها من حسابات المشروع ويعتمدها ويسجل الأرصدة الفعلية ويصدر تقريره، فيحتاج رؤية كل الجداول وصلاحيات تسجيل المصروفات والصرف من أي حساب واعتماد القيود وتحريك الأموال وإصدار التقارير' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'projects.loadFile.needsWhatLoadingDoes');
UPDATE translations SET value = 'Loading a project file records its entries paid from the project''s accounts, approves them, records the real balances and issues its report, so it needs every table and the permissions to record expenses, pay from any account, approve entries, move money and generate reports' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'projects.loadFile.needsWhatLoadingDoes');
