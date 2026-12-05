-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- One line under Send code, on the app's and the web's sign-in, for everyone: signing in agrees to the terms of use ({0}) and the privacy
-- policy ({1}), each name a link to its page (findings row 441, the owner, 5 Dec 2026).
INSERT INTO translation_keys (id, key, description) VALUES
    ('67eff085-c98c-4f34-9e42-b72806e49bc4', 'signIn.agreement', '');

INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('17ef1ece-f4be-4dbe-a25b-65b564ac6fc2', (SELECT id FROM translation_keys WHERE key = 'signIn.agreement'), 'ar', 'بتسجيل الدخول فإنك توافق على {0} و{1}.'),
    ('f705b10e-05f2-4e3a-a7a0-63a1b7e931cb', (SELECT id FROM translation_keys WHERE key = 'signIn.agreement'), 'en', 'By signing in, you agree to the {0} and the {1}.');

-- +goose Down
SELECT 1;
