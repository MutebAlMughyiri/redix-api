-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- Sign in with Google (redix-api #188): the code REDIX's return page hands the app is kept as the emailed codes are, under its own purpose (D4);
-- the button, its two refusals and the return page's words (R1, R4, D9); and the line «أو» above the other ways in, which stood above the
-- fingerprint button alone, now names the sign-in rather than biometrics, since Google's button sits under it too.
INSERT INTO lk_email_code_purpose (id, name) VALUES (2, 'GoogleSignIn');
UPDATE translation_keys SET key = 'signIn.or' WHERE key = 'biometrics.or';
INSERT INTO translation_keys (id, key, description) VALUES
    ('e7bb4d79-bb6b-4d7d-9d37-2ed6b066c047', 'signIn.google', ''),
    ('6678915b-beea-4ae8-a552-a7d0ec70c1a7', 'signIn.googleNoAccount', ''),
    ('ed481619-58c2-4d02-85b2-f9b325ad9dd1', 'signIn.googleFailed', ''),
    ('965a7778-88b5-43c8-bf45-a07da44f1792', 'signIn.googleReturn', ''),
    ('b70c4e9e-5d9f-4395-ba35-c662e495c5a0', 'signIn.googleOpenApp', '');
INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('1f4985f9-d976-49ae-942e-0d90c4ee3053', 'e7bb4d79-bb6b-4d7d-9d37-2ed6b066c047', 'ar', 'الدخول بحساب Google'),
    ('c57979b2-efda-47a0-9fca-6abc9c11b90a', 'e7bb4d79-bb6b-4d7d-9d37-2ed6b066c047', 'en', 'Sign in with Google'),
    ('947dc35c-9252-43ed-94b0-6082da06d557', '6678915b-beea-4ae8-a552-a7d0ec70c1a7', 'ar', 'لا يوجد حساب في REDIX بهذا البريد. اطلب من مدير مشروعك إضافته.'),
    ('c3c5207a-bbb1-4fd2-ac93-b8b253676083', '6678915b-beea-4ae8-a552-a7d0ec70c1a7', 'en', 'No REDIX account has this Google account''s email. Ask your project manager to add it.'),
    ('1e414d79-8ec2-41f9-9d71-b2ff7f864987', 'ed481619-58c2-4d02-85b2-f9b325ad9dd1', 'ar', 'تعذّر الدخول بحساب Google. حاول مرة أخرى.'),
    ('da335dd8-ae52-43f1-a5bc-a96a41b53889', 'ed481619-58c2-4d02-85b2-f9b325ad9dd1', 'en', 'Signing in with Google did not finish. Try again.'),
    ('d7f8cff8-0016-4488-bffe-ab29f83608cc', '965a7778-88b5-43c8-bf45-a07da44f1792', 'ar', 'تم التحقق من حسابك في Google. ارجع إلى REDIX لإكمال الدخول.'),
    ('0391e961-bd64-43b0-9779-f00cec36606f', '965a7778-88b5-43c8-bf45-a07da44f1792', 'en', 'Your Google account is confirmed. Go back to REDIX to finish signing in.'),
    ('803e6d72-f728-46fb-b7a7-7060f54bc3a2', 'b70c4e9e-5d9f-4395-ba35-c662e495c5a0', 'ar', 'فتح REDIX'),
    ('3884c40a-29b3-4d16-97f0-9615c68ab5a4', 'b70c4e9e-5d9f-4395-ba35-c662e495c5a0', 'en', 'Open REDIX');
