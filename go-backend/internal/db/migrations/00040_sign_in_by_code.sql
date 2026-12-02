-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- Signing in by a code sent to the email, Google beside it for a day the mail is down (redix-api #190 R1, R20). The username, the password and the
-- lock go (R3, R13); an email names one account and a mobile at most one (D3, R17). A code proves an address rather than a user, so an address no
-- account holds takes one too (R19): what each row keeps of who asked - the login typed and the install it was typed on - is what the rules B1 to
-- B4 and B7 count; emails_sent counts each day's emails (B5, D8); google_codes keeps the code Google's return hands the app, for its two minutes
-- (#188 R8). Every instance starts fresh, so nothing is converted (R4).
DROP INDEX ix_users_username;
DROP INDEX ix_users_email;
ALTER TABLE users DROP COLUMN username;
ALTER TABLE users DROP COLUMN password_hash;
ALTER TABLE users DROP COLUMN must_change_password;
ALTER TABLE users DROP COLUMN failed_sign_ins;
ALTER TABLE users DROP COLUMN locked_until;
CREATE UNIQUE INDEX ix_users_email ON users (email);
CREATE UNIQUE INDEX ix_users_mobile ON users (mobile) WHERE mobile <> '';

ALTER TABLE devices ADD COLUMN install TEXT CHECK (length(install) <= 64) NOT NULL DEFAULT '';

DROP TABLE email_codes;
DROP TABLE lk_email_code_purpose;
CREATE TABLE email_codes (
    id TEXT NOT NULL,
    login TEXT COLLATE NOCASE CHECK (length(login) <= 254) NOT NULL,
    address TEXT COLLATE NOCASE CHECK (length(address) <= 254) NOT NULL,
    install TEXT CHECK (length(install) <= 64) NOT NULL,
    is_newcomers INTEGER CHECK (is_newcomers IN (0, 1)) NOT NULL,
    code_hash TEXT CHECK (length(code_hash) <= 64) NOT NULL,
    asked_at TEXT NOT NULL,
    expires_at TEXT NOT NULL,
    tries INTEGER NOT NULL,
    used_at TEXT NOT NULL,
    PRIMARY KEY (id)
) STRICT;
CREATE INDEX ix_email_codes_address ON email_codes (address, asked_at);
CREATE INDEX ix_email_codes_install ON email_codes (install, asked_at);
CREATE TABLE blocked_installs (
    install TEXT CHECK (length(install) <= 64) NOT NULL,
    ends_at TEXT NOT NULL,
    PRIMARY KEY (install)
) STRICT;
CREATE TABLE emails_sent (
    day TEXT NOT NULL,
    count INTEGER NOT NULL,
    PRIMARY KEY (day)
) STRICT;
CREATE TABLE google_codes (
    code_hash TEXT CHECK (length(code_hash) <= 64) NOT NULL,
    address TEXT COLLATE NOCASE CHECK (length(address) <= 254) NOT NULL,
    expires_at TEXT NOT NULL,
    PRIMARY KEY (code_hash)
) STRICT;

-- No one fails a sign-in, is locked out, or changes or resets a password any more; a sign-in by fingerprint or by Google is its own
-- action (R8).
DELETE FROM lk_history_action WHERE name IN ('SignInFailed', 'AccountLocked', 'ChangePassword', 'ResetPassword');
INSERT INTO lk_history_action (id, name) VALUES (27, 'SignInByFingerprint'), (28, 'SignInByGoogle');

DELETE FROM translations WHERE translation_key_id IN (SELECT id FROM translation_keys WHERE key IN (
    'auth.codeSent', 'auth.forgotPassword', 'auth.loginOrEmail', 'auth.passwordReset',
    'auth.resetWithCode', 'auth.weakPassword', 'biometrics.signIn', 'changePassword.accountLocked',
    'changePassword.confirm', 'changePassword.current', 'changePassword.hint', 'changePassword.invalidCredentials',
    'changePassword.mismatch', 'changePassword.new', 'changePassword.noConnection', 'changePassword.refused',
    'changePassword.submit', 'changePassword.title', 'changePassword.weakPassword', 'common.passwordRules',
    'email.resetBody', 'email.resetSubject', 'history.area.password', 'history.login.locked',
    'history.login.passwordChanged', 'history.login.passwordReset', 'history.login.signInFailed', 'myAccount.changePassword',
    'signIn.accountLocked', 'signIn.googleNoAccount', 'signIn.invalidCredentials', 'signIn.password',
    'signIn.registerProject', 'signIn.username', 'users.addExisting', 'users.invalidUsername',
    'users.resetExplain', 'users.resetPassword', 'users.temporaryPassword', 'users.temporaryPasswordHint',
    'users.unknownUser', 'users.username', 'users.usernameTaken', 'users.weakPassword',
    'register.hint', 'register.invalidUsername', 'register.sent', 'register.tooManyTries',
    'register.usernameTaken', 'register.weakPassword', 'auth.codeWrong', 'auth.tooManyRequests',
    'auth.noConnection', 'auth.refused', 'register.invalidDescription', 'register.invalidMobile',
    'register.invalidName', 'register.refused', 'register.unitNameTaken', 'register.noConnection',
    'projects.manager', 'legal.agreement'));
DELETE FROM translation_keys WHERE key IN (
    'auth.codeSent', 'auth.forgotPassword', 'auth.loginOrEmail', 'auth.passwordReset',
    'auth.resetWithCode', 'auth.weakPassword', 'biometrics.signIn', 'changePassword.accountLocked',
    'changePassword.confirm', 'changePassword.current', 'changePassword.hint', 'changePassword.invalidCredentials',
    'changePassword.mismatch', 'changePassword.new', 'changePassword.noConnection', 'changePassword.refused',
    'changePassword.submit', 'changePassword.title', 'changePassword.weakPassword', 'common.passwordRules',
    'email.resetBody', 'email.resetSubject', 'history.area.password', 'history.login.locked',
    'history.login.passwordChanged', 'history.login.passwordReset', 'history.login.signInFailed', 'myAccount.changePassword',
    'signIn.accountLocked', 'signIn.googleNoAccount', 'signIn.invalidCredentials', 'signIn.password',
    'signIn.registerProject', 'signIn.username', 'users.addExisting', 'users.invalidUsername',
    'users.resetExplain', 'users.resetPassword', 'users.temporaryPassword', 'users.temporaryPasswordHint',
    'users.unknownUser', 'users.username', 'users.usernameTaken', 'users.weakPassword',
    'register.hint', 'register.invalidUsername', 'register.sent', 'register.tooManyTries',
    'register.usernameTaken', 'register.weakPassword', 'auth.codeWrong', 'auth.tooManyRequests',
    'auth.noConnection', 'auth.refused', 'register.invalidDescription', 'register.invalidMobile',
    'register.invalidName', 'register.refused', 'register.unitNameTaken', 'register.noConnection',
    'projects.manager', 'legal.agreement');

INSERT INTO translation_keys (id, key, description) VALUES
    ('9be54a77-cc11-4986-82e1-6db58d48667f', 'signIn.emailOrMobile', ''),
    ('fbd15645-075e-4fbe-bde7-8fac0e8b0a4c', 'signIn.sendCode', ''),
    ('88735984-78fe-4cff-96d6-add8feac4b8e', 'signIn.codeTitle', ''),
    ('1d9116c4-5207-4d02-aa81-930eec1f7fc5', 'signIn.codeSent', ''),
    ('a1b586f3-7a8e-402e-a1f2-aea61125d3d7', 'signIn.codeSentForMobile', ''),
    ('8d41d800-46b8-4f2a-9ccf-79ea78a0d164', 'signIn.anotherCode', ''),
    ('c313d58e-072a-4dd9-aadb-a3a5094a1a0d', 'signIn.anotherCodeIn', ''),
    ('eee62c47-5595-4386-a14f-68f9bf5a4047', 'signIn.tooManyCodes', ''),
    ('f42ace2b-912c-4212-becd-3a122e91368a', 'signIn.codesPaused', ''),
    ('9beb3fb5-41bf-4245-b7d7-c4983688ab83', 'signIn.fingerprint', ''),
    ('753e3d95-d23e-4782-9a8c-2c2e2345f037', 'signIn.deviceBlocked', ''),
    ('f6fa4339-12df-4559-9606-8e07295058e9', 'signIn.invalidLogin', ''),
    ('e4542faf-b700-4121-bc80-2b799b341071', 'signIn.codeWrong', ''),
    ('57147815-2db4-4c60-afc1-5581d4ee7784', 'common.back', ''),
    ('af2ab050-d1a9-42bb-b280-8ad7d2fcc7be', 'users.mobileTaken', ''),
    ('540a87b7-a941-42af-9f89-64c74add7a8e', 'users.emailRequired', ''),
    ('22d7b43a-ec3b-438b-bc4a-84ec877db5d1', 'users.alreadyInProject', ''),
    ('31809606-62e6-489e-94fe-5362720e28ba', 'users.adminNotAdded', ''),
    ('3c59359b-ecf3-4c91-a945-cf28ff81c3b3', 'settings.myDetails', ''),
    ('f7d3db98-66ab-46aa-a257-4d6b75e25496', 'history.login.fingerprint', ''),
    ('52b192f5-dc48-49fa-8ecd-210d240053a6', 'history.login.google', ''),
    ('4be2e13f-4fe5-48a7-919f-b71cacaf6524', 'email.signInSubject', ''),
    ('c9969fd6-8c23-4a14-9731-9bb46af5b0e0', 'email.signInBody', '');
INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('dd982659-7422-4f94-99c6-b3f08dcfadf5', '9be54a77-cc11-4986-82e1-6db58d48667f', 'ar', 'البريد الإلكتروني أو رقم الجوال'),
    ('bee4853e-c8d7-4d56-b416-c388dc35553e', '9be54a77-cc11-4986-82e1-6db58d48667f', 'en', 'Email or mobile number'),
    ('4a848056-c2de-42b0-b0fe-23772f4ea9d4', 'fbd15645-075e-4fbe-bde7-8fac0e8b0a4c', 'ar', 'أرسل رمز الدخول'),
    ('978d927b-8923-451a-8802-cb773b5663b8', 'fbd15645-075e-4fbe-bde7-8fac0e8b0a4c', 'en', 'Send sign-in code'),
    ('2ca3adb1-4560-4a92-a9b9-f238e30cf229', '88735984-78fe-4cff-96d6-add8feac4b8e', 'ar', 'رمز الدخول'),
    ('48e34851-3380-48a1-84af-1e55014f24dd', '88735984-78fe-4cff-96d6-add8feac4b8e', 'en', 'Sign-in code'),
    ('32fe35b3-bcd1-4fe3-9d25-48b43274529f', '1d9116c4-5207-4d02-aa81-930eec1f7fc5', 'ar', 'أرسلنا الرمز إلى {0}. يعمل مرة واحدة خلال 15 دقيقة.'),
    ('6e6ccb5e-5d27-4c67-b752-dfd6d5d54405', '1d9116c4-5207-4d02-aa81-930eec1f7fc5', 'en', 'We sent the code to {0}. It works once within 15 minutes.'),
    ('fba428c6-9f45-4d9b-be75-15e36adfc702', 'a1b586f3-7a8e-402e-a1f2-aea61125d3d7', 'ar', 'أرسلنا الرمز إلى بريد الحساب صاحب هذا الرقم إن وُجد. يعمل مرة واحدة خلال 15 دقيقة.'),
    ('7881fe40-151a-4b5a-9ea4-74784d4ff583', 'a1b586f3-7a8e-402e-a1f2-aea61125d3d7', 'en', 'We sent the code to the email of the account holding this number, if there is one. It works once within 15 minutes.'),
    ('3f27f294-038d-4079-bb80-299b06573ab0', '8d41d800-46b8-4f2a-9ccf-79ea78a0d164', 'ar', 'أرسل رمزًا آخر'),
    ('63e4bbe5-aab9-430b-a4c5-980dace7d309', '8d41d800-46b8-4f2a-9ccf-79ea78a0d164', 'en', 'Send another code'),
    ('2367e5d8-39fc-4544-ac24-0dc3825719ce', 'c313d58e-072a-4dd9-aadb-a3a5094a1a0d', 'ar', 'أرسل رمزًا آخر بعد {0}'),
    ('0b2b14d8-1025-4a7a-86f4-213636be2726', 'c313d58e-072a-4dd9-aadb-a3a5094a1a0d', 'en', 'Send another code in {0}'),
    ('1100ebfd-1d8a-493e-a4cb-91aeec29ea40', 'eee62c47-5595-4386-a14f-68f9bf5a4047', 'ar', 'طلبت رموزًا كثيرة لهذا البريد. حاول لاحقًا.'),
    ('4a2abdc6-4675-4c16-930a-e195fbc3e4cc', 'eee62c47-5595-4386-a14f-68f9bf5a4047', 'en', 'You asked for many codes for this email. Try again later.'),
    ('a614d250-1b47-4732-a294-71ce7ba88c11', 'f42ace2b-912c-4212-becd-3a122e91368a', 'ar', 'توقف إرسال رموز الدخول حتى الغد. ادخل بطريقة أخرى أو حاول غدًا.'),
    ('959875c5-2fb1-41d9-8d88-4e795cfd5f94', 'f42ace2b-912c-4212-becd-3a122e91368a', 'en', 'Sign-in codes are paused until tomorrow. Sign in another way or try tomorrow.'),
    ('7e8912ce-69f6-4f97-b3ed-352eb3b6fcc7', '9beb3fb5-41bf-4245-b7d7-c4983688ab83', 'ar', 'الدخول بالبصمة'),
    ('709a1f40-0fc2-4c50-ba7c-ab877db2a949', '9beb3fb5-41bf-4245-b7d7-c4983688ab83', 'en', 'Sign in with your fingerprint'),
    ('7d2cb274-cf02-4219-9f1f-bf9a43c4e497', '753e3d95-d23e-4782-9a8c-2c2e2345f037', 'ar', 'جرّبت عناوين كثيرة من هذا الجهاز. حاول بعد ساعة.'),
    ('faaaef10-1751-4079-8053-cb8a3d6a3968', '753e3d95-d23e-4782-9a8c-2c2e2345f037', 'en', 'Too many different addresses from this device. Try again in an hour.'),
    ('666c9cfa-9ddc-4e03-b3e3-715cbdfd1190', 'f6fa4339-12df-4559-9606-8e07295058e9', 'ar', 'أدخل بريدًا إلكترونيًا أو رقم جوال.'),
    ('462215d5-c5c5-42df-be35-25290d301a4b', 'f6fa4339-12df-4559-9606-8e07295058e9', 'en', 'Enter an email or a mobile number.'),
    ('e789c548-5737-4fa4-b56e-1f5a720e40eb', 'e4542faf-b700-4121-bc80-2b799b341071', 'ar', 'الرمز غير صحيح أو انتهت صلاحيته.'),
    ('d686dc45-ff86-46db-b22a-3a195cabf207', 'e4542faf-b700-4121-bc80-2b799b341071', 'en', 'The code is wrong or has expired.'),
    ('6623c566-c7d9-4b13-bc22-d1e16e98ae23', '57147815-2db4-4c60-afc1-5581d4ee7784', 'ar', 'رجوع'),
    ('2e9b44dd-af36-4f93-a27d-c134bdd91ae0', '57147815-2db4-4c60-afc1-5581d4ee7784', 'en', 'Back'),
    ('cc0c6978-a344-44c6-a2f8-255102d9deff', 'af2ab050-d1a9-42bb-b280-8ad7d2fcc7be', 'ar', 'رقم الجوال لشخص آخر.'),
    ('fad3a54e-9ae2-4955-969f-b7dc82ed93a0', 'af2ab050-d1a9-42bb-b280-8ad7d2fcc7be', 'en', 'Another person has this mobile number.'),
    ('f95d0096-7e6a-4ca7-956a-59a0a3eb97e5', '540a87b7-a941-42af-9f89-64c74add7a8e', 'ar', 'أدخل بريد الشخص.'),
    ('57e2c6d0-a43e-4a40-b405-fc540539aded', '540a87b7-a941-42af-9f89-64c74add7a8e', 'en', 'Enter the person''s email.'),
    ('abe66f31-10b5-4734-8ed7-e7ca1b49a65b', '22d7b43a-ec3b-438b-bc4a-84ec877db5d1', 'ar', 'هذا الشخص في المشروع.'),
    ('a1a97561-63e5-49d7-a2a4-9bd3d70185a6', '22d7b43a-ec3b-438b-bc4a-84ec877db5d1', 'en', 'This person is already in the project.'),
    ('24e4786d-af25-4046-a498-7a42d870ffd8', '31809606-62e6-489e-94fe-5362720e28ba', 'ar', 'لا يُضاف مسؤول النظام إلى مشروع.'),
    ('1a5710b5-a287-4956-979f-4723a2c7bfae', '31809606-62e6-489e-94fe-5362720e28ba', 'en', 'The admin is not added to a project.'),
    ('fade8557-6033-4b22-9728-904071f30591', '3c59359b-ecf3-4c91-a945-cf28ff81c3b3', 'ar', 'اسمي وجوالي'),
    ('7de7be42-19f0-463c-aa41-b9d22b6c3282', '3c59359b-ecf3-4c91-a945-cf28ff81c3b3', 'en', 'My name and mobile'),
    ('6c001475-4c39-4e93-a1b6-34f067d34ea4', 'f7d3db98-66ab-46aa-a257-4d6b75e25496', 'ar', 'دخول بالبصمة'),
    ('25bf747a-6bb1-4120-b251-43e509872df2', 'f7d3db98-66ab-46aa-a257-4d6b75e25496', 'en', 'Signed in with the fingerprint'),
    ('34777f12-a57a-4851-bd38-444efcf75623', '52b192f5-dc48-49fa-8ecd-210d240053a6', 'ar', 'دخول بحساب Google'),
    ('9c1202f1-99f2-401a-9efd-b6f57de743f0', '52b192f5-dc48-49fa-8ecd-210d240053a6', 'en', 'Signed in with Google'),
    ('bcc563d9-d16f-4abe-aa73-e09940b7cfa3', '4be2e13f-4fe5-48a7-919f-b71cacaf6524', 'ar', 'رمز الدخول إلى REDIX'),
    ('82a1c278-d880-4b43-bd05-88c3b390447a', '4be2e13f-4fe5-48a7-919f-b71cacaf6524', 'en', 'Your REDIX sign-in code'),
    ('3f9fda8e-0844-4041-b11c-0d2aff8264c1', 'c9969fd6-8c23-4a14-9731-9bb46af5b0e0', 'ar', 'رمز دخولك: {0}. صالح 15 دقيقة، لمرة واحدة. إن لم تطلبه فتجاهل هذه الرسالة.'),
    ('f39fe39d-b226-4aad-a5d7-d40c1564d3b2', 'c9969fd6-8c23-4a14-9731-9bb46af5b0e0', 'en', 'Your sign-in code: {0}. Valid for 15 minutes, once. If you did not ask for it, ignore this email.');

UPDATE translation_keys SET key = 'biometrics.useCode' WHERE key = 'biometrics.usePassword';
UPDATE translations SET value = 'تعذّر التحقق منك. حاول مرة أخرى، أو ادخل برمز.' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'biometrics.failed');
UPDATE translations SET value = 'Could not confirm it is you. Try again, or sign in with a code.' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'biometrics.failed');
UPDATE translations SET value = 'الدخول برمز' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'biometrics.promptCancel');
UPDATE translations SET value = 'Use a code' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'biometrics.promptCancel');
UPDATE translations SET value = 'سجّل الدخول برمز.' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'biometrics.useCode');
UPDATE translations SET value = 'Sign in with a code.' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'biometrics.useCode');
UPDATE translations SET value = 'دخول برمز' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'history.login.signIn');
UPDATE translations SET value = 'Signed in with a code' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'history.login.signIn');
UPDATE translations SET value = 'ستحتاج إلى رمز جديد للدخول مرة أخرى.' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'myAccount.signOutExplain');
UPDATE translations SET value = 'You will need a new code to sign in again.' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'myAccount.signOutExplain');
UPDATE translations SET value = 'اكتب اسماً من 100 حرف على الأكثر.' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'users.invalidName');
UPDATE translations SET value = 'Enter a name of at most 100 characters.' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'users.invalidName');

-- +goose Down
SELECT 1;
