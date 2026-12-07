-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- A project keeps the location of its real estate as one https map link, empty while it has none: every project made before has none
-- (redix-api #194).
ALTER TABLE projects ADD COLUMN location TEXT NOT NULL DEFAULT '' CHECK (length(location) <= 2000);

INSERT INTO translation_keys (id, key, description) VALUES
    ('60c578d2-0443-443b-a865-bfae8f34c8a8', 'projectInfo.location', ''),
    ('0b8f6c5b-02b2-4f35-a0be-42e75b7e8a9c', 'projectInfo.openLocation', ''),
    ('48da71bf-3511-478b-bf02-d375559e3815', 'projectInfo.noLocation', ''),
    ('1917b801-9c91-4011-a4ba-8116145489f0', 'projectInfo.locationLink', ''),
    ('d42f56d7-19ee-4883-b945-ade0f49bed95', 'projectInfo.locationHint', ''),
    ('fb150458-8f28-43c7-8989-6e5dd87fb7fc', 'projects.invalidLocation', '');
INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('f788d93f-01cf-4a22-a280-16a64a598ef2', '60c578d2-0443-443b-a865-bfae8f34c8a8', 'ar', 'الموقع'),
    ('fca8a11d-9c98-454c-a764-fe7726f09d53', '60c578d2-0443-443b-a865-bfae8f34c8a8', 'en', 'Location'),
    ('ecfb0a02-c3d9-41cc-884c-33e362e4f6a4', '0b8f6c5b-02b2-4f35-a0be-42e75b7e8a9c', 'ar', 'فتح في الخرائط'),
    ('3a35d8f8-8659-425a-8c45-acdbb6ff6994', '0b8f6c5b-02b2-4f35-a0be-42e75b7e8a9c', 'en', 'Open in maps'),
    ('bcd17778-a8ce-4264-a6fc-249d56e7a62b', '48da71bf-3511-478b-bf02-d375559e3815', 'ar', 'لم يُضف الموقع بعد'),
    ('6f3a5b27-9677-44d9-b47f-8e83b0019781', '48da71bf-3511-478b-bf02-d375559e3815', 'en', 'No location yet'),
    ('40a979d6-689e-4000-b8da-cf717b4063f7', '1917b801-9c91-4011-a4ba-8116145489f0', 'ar', 'رابط الموقع على الخريطة'),
    ('12313492-afe9-43d3-8439-2fdb2392cb0a', '1917b801-9c91-4011-a4ba-8116145489f0', 'en', 'Map link'),
    ('ad9d09bf-6c91-42f2-8046-2c2e6ae1d8d8', 'd42f56d7-19ee-4883-b945-ade0f49bed95', 'ar', 'الصق رابط الموقع من تطبيق الخرائط، واتركه فارغًا لحذفه.'),
    ('40928b0f-abea-4f6d-ad2b-5e36cf367ce8', 'd42f56d7-19ee-4883-b945-ade0f49bed95', 'en', 'Paste the link from your maps app. Leave it empty to remove the location.'),
    ('265cfc75-fad6-4e57-a7f8-106a6df32e08', 'fb150458-8f28-43c7-8989-6e5dd87fb7fc', 'ar', 'رابط الموقع يبدأ بـ https:// ولا يتجاوز 2000 حرف.'),
    ('a8076628-b2d7-4f03-bfeb-61d22faf853b', 'fb150458-8f28-43c7-8989-6e5dd87fb7fc', 'en', 'A map link starts with https:// and has at most 2,000 characters.');

-- +goose Down
SELECT 1;
