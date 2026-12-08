-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- redix-api #202: a signed-in person asks to join an existing project by its UUID; whoever manages its users lets them in, ticking what
-- they hold as New user does, or rejects the request with a reason. One waits per person per project, as a permission request does, whose
-- statuses it shares.
CREATE TABLE join_requests (
    id TEXT NOT NULL,
    project_id TEXT NOT NULL,
    user_id TEXT NOT NULL,
    asked_at TEXT NOT NULL,
    status INTEGER NOT NULL,
    rejection_reason TEXT CHECK (length(rejection_reason) <= 500) NOT NULL,
    PRIMARY KEY (id),
    FOREIGN KEY (project_id) REFERENCES projects (id),
    FOREIGN KEY (user_id) REFERENCES users (id),
    FOREIGN KEY (status) REFERENCES lk_permission_request_status (id)
) STRICT;
CREATE UNIQUE INDEX ix_join_requests_project_id_user_id_waiting ON join_requests (project_id, user_id) WHERE status = 0;
CREATE INDEX ix_join_requests_project_id_status ON join_requests (project_id, status);
CREATE INDEX ix_join_requests_user_id ON join_requests (user_id);

-- Who is told what: the project's user managers of a request waiting, the person of the answer.
INSERT INTO lk_notification_kind (id, name) VALUES (8, 'JoinRequested'), (9, 'JoinRequestApproved'), (10, 'JoinRequestRejected');

INSERT INTO translation_keys (id, key, description) VALUES
    ('6585e55d-1aa0-4f5a-a78c-bccd9fb5c9fb', 'projects.join', ''),
    ('0f8256e5-622f-404b-a073-9aebb3dfc817', 'projects.joinWaiting', ''),
    ('98086ee1-3f35-4da3-a6e2-ea7c33dd8486', 'projects.joinRejected', ''),
    ('aa6386ed-9307-4fff-be39-c9ffe2465d4f', 'projects.joinWithdraw', ''),
    ('b6bfcc30-8cae-4997-9b7b-42dc05769fec', 'projects.joinDismiss', ''),
    ('becb349d-340c-41f7-a206-d447dc74aa74', 'joinProject.projectId', ''),
    ('afd2928f-537b-4da9-9f19-1125f94bb7b1', 'joinProject.hint', ''),
    ('bebd6e05-e528-4010-a78f-4159c255a275', 'joinProject.send', ''),
    ('03beafc8-fa21-4cad-962a-a39d231fa218', 'joinProject.sent', ''),
    ('1bc5e462-1942-493d-be6e-898002a2c9b9', 'joinProject.invalidProjectId', ''),
    ('b065e0cd-4edf-4c0b-9676-e911d509afe7', 'joinProject.noSuchProject', ''),
    ('225a4d3f-c23b-4eb7-a5fe-baa49cd0e62a', 'joinProject.alreadyInProject', ''),
    ('665d70e5-9b7e-4853-adf7-ebb33c06ce06', 'joinProject.adminNotAdded', ''),
    ('2a056a73-a178-48d1-816c-e18aadfae2d1', 'joinProject.refused', ''),
    ('a5314f05-a931-4842-80eb-de2f47f125a4', 'joinProject.noConnection', ''),
    ('09b34c09-55a6-4f61-b077-66b4bfae5a26', 'joinRequests.title', ''),
    ('376ac4da-a774-4316-a214-be8b1a704200', 'joinRequests.empty', ''),
    ('417ef493-8e36-4713-a2df-58d336078339', 'joinRequest.title', ''),
    ('31db9bc0-a250-4bae-8982-1a7c1c4016c9', 'joinRequest.approved', ''),
    ('4f45533c-d504-46a7-9cf8-05b8fe9798f5', 'joinRequest.rejected', ''),
    ('05bd1e65-f0b7-4b63-9d0b-5e362b8632a4', 'projectInfo.copyId', ''),
    ('96dcc267-772f-47bc-976c-f83a130ff52c', 'projectInfo.idCopied', ''),
    ('32fc9a21-4354-4c84-8ad3-6f39dc98f79b', 'notifications.joinRequested', ''),
    ('b3b23165-b5fc-492a-b67c-6723d3a52a84', 'notifications.joinRequestApproved', ''),
    ('e8fb6737-a9be-43c6-9060-280ce07d0344', 'notifications.joinRequestRejected', ''),
    ('8f1cc371-f37c-4e1f-bf92-f695885156dd', 'history.thing.joinRequest', '');

INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('5d622ea0-12f2-48e2-b6cf-44b9f1679f6f', '6585e55d-1aa0-4f5a-a78c-bccd9fb5c9fb', 'ar', 'الوصول لمشروع قائم'),
    ('08600502-a32c-47bd-89b8-6e103900b79d', '6585e55d-1aa0-4f5a-a78c-bccd9fb5c9fb', 'en', 'Access existing project'),
    ('5f1951cc-a61e-4d17-8008-480af7393a42', '0f8256e5-622f-404b-a073-9aebb3dfc817', 'ar', 'طلب انضمام بانتظار الموافقة'),
    ('c3d7a86b-4b64-4157-8640-82bde9aa6d94', '0f8256e5-622f-404b-a073-9aebb3dfc817', 'en', 'Join request waiting for approval'),
    ('e5c395f3-0f4e-4f33-bdd5-1b9244806015', '98086ee1-3f35-4da3-a6e2-ea7c33dd8486', 'ar', 'رُفض طلب الانضمام: {0}'),
    ('384ee1b3-79cc-4e1f-aed5-6d9f48031faf', '98086ee1-3f35-4da3-a6e2-ea7c33dd8486', 'en', 'Join request rejected: {0}'),
    ('6bf80020-e31a-44ab-880c-663637d1aa2c', 'aa6386ed-9307-4fff-be39-c9ffe2465d4f', 'ar', 'سحب الطلب'),
    ('0cd2bd75-4a7b-406a-9780-71f988368546', 'aa6386ed-9307-4fff-be39-c9ffe2465d4f', 'en', 'Withdraw'),
    ('14de6cd0-8fca-4024-940a-2dc658bd9cb2', 'b6bfcc30-8cae-4997-9b7b-42dc05769fec', 'ar', 'إخفاء'),
    ('741e88a5-a347-44b5-93f4-9f07cc54401f', 'b6bfcc30-8cae-4997-9b7b-42dc05769fec', 'en', 'Dismiss'),
    ('9ceab3e4-556e-4dfc-a3e1-e0ff63e4bd29', 'becb349d-340c-41f7-a206-d447dc74aa74', 'ar', 'رقم المشروع (UUID)'),
    ('c7e7899b-788e-4469-8505-73d2c432f230', 'becb349d-340c-41f7-a206-d447dc74aa74', 'en', 'Project UUID'),
    ('d9e6a736-cfa9-483f-8ae7-29809686d91c', 'afd2928f-537b-4da9-9f19-1125f94bb7b1', 'ar', 'اطلب الرقم ممن في المشروع؛ يجده في معلومات المشروع. يصل طلبك إلى من يدير مستخدمي المشروع.'),
    ('2c086f99-cb4d-431b-94ff-fea9820d6c9f', 'afd2928f-537b-4da9-9f19-1125f94bb7b1', 'en', 'Ask someone in the project for it; they find it in More info. Your request goes to whoever manages the project''s users.'),
    ('bd6699f4-c574-4a31-9177-232a63bb17c1', 'bebd6e05-e528-4010-a78f-4159c255a275', 'ar', 'إرسال الطلب'),
    ('e9ad2aa8-caff-4dcd-a6aa-b054087292d3', 'bebd6e05-e528-4010-a78f-4159c255a275', 'en', 'Send request'),
    ('13742564-4501-4cae-add5-d0c6b20356b3', '03beafc8-fa21-4cad-962a-a39d231fa218', 'ar', 'أُرسل طلبك، وينتظر الموافقة.'),
    ('a924dae0-9485-4fec-827b-2fde4bd34be7', '03beafc8-fa21-4cad-962a-a39d231fa218', 'en', 'Your request was sent and waits for approval.'),
    ('cbca6104-be73-4f29-9950-052672017592', '1bc5e462-1942-493d-be6e-898002a2c9b9', 'ar', 'اكتب رقم المشروع كما نُسخ، مثل 01a2530c-41f9-7074-833e-85c8440c3e9e.'),
    ('6b97f6ef-9400-4ff1-9a0b-4d90c5ce3f6a', '1bc5e462-1942-493d-be6e-898002a2c9b9', 'en', 'Type the project UUID as it was copied, like 01a2530c-41f9-7074-833e-85c8440c3e9e.'),
    ('5fbc9493-a167-4d4e-ad7d-2656fb8f1348', 'b065e0cd-4edf-4c0b-9676-e911d509afe7', 'ar', 'لا يوجد مشروع بهذا الرقم.'),
    ('2c362f38-61db-4336-823b-fb3363441311', 'b065e0cd-4edf-4c0b-9676-e911d509afe7', 'en', 'No project has this UUID.'),
    ('cf9f4e76-7efb-462e-b491-40fcc08a63f1', '225a4d3f-c23b-4eb7-a5fe-baa49cd0e62a', 'ar', 'أنت في هذا المشروع.'),
    ('9cd6a344-4884-40bc-a6c2-d177acc96746', '225a4d3f-c23b-4eb7-a5fe-baa49cd0e62a', 'en', 'You are in this project.'),
    ('3414fd11-ec09-4352-8e9d-674c6588cad7', '665d70e5-9b7e-4853-adf7-ebb33c06ce06', 'ar', 'لا ينضم مسؤول النظام إلى مشروع.'),
    ('88c395bd-7d12-4da4-bbbe-251b0515e3d4', '665d70e5-9b7e-4853-adf7-ebb33c06ce06', 'en', 'The admin does not join a project.'),
    ('b25825f0-9cde-4958-a824-eb5d4ac340c5', '2a056a73-a178-48d1-816c-e18aadfae2d1', 'ar', 'رُفض الطلب.'),
    ('6a89082a-f814-49ef-930f-355de5a489ba', '2a056a73-a178-48d1-816c-e18aadfae2d1', 'en', 'The request was refused.'),
    ('246f1728-6697-4388-95b5-335226552a74', 'a5314f05-a931-4842-80eb-de2f47f125a4', 'ar', 'لا اتصال بالخادم'),
    ('fb47c9d1-b0fa-4381-9128-9dcf872a9103', 'a5314f05-a931-4842-80eb-de2f47f125a4', 'en', 'No connection to the server'),
    ('5b482a35-78e2-494a-894e-db23e50db93d', '09b34c09-55a6-4f61-b077-66b4bfae5a26', 'ar', 'طلبات الانضمام'),
    ('19bd1d65-7ac0-40ca-b559-1d9d21ba9d3f', '09b34c09-55a6-4f61-b077-66b4bfae5a26', 'en', 'Join requests'),
    ('85e7fbec-ada7-45af-b26e-d8d57fdeefc8', '376ac4da-a774-4316-a214-be8b1a704200', 'ar', 'لا توجد طلبات انضمام.'),
    ('66ff0a64-4e5d-48f6-bf9c-3b1fa6f651e0', '376ac4da-a774-4316-a214-be8b1a704200', 'en', 'No join requests.'),
    ('a13bc820-06b9-4ac8-a14f-c944b36dec8e', '417ef493-8e36-4713-a2df-58d336078339', 'ar', 'طلب انضمام'),
    ('96fa7eb0-d2f6-4c48-9882-3e05d7e2c29e', '417ef493-8e36-4713-a2df-58d336078339', 'en', 'Join request'),
    ('0db4ecb5-24a7-40fa-946a-703573a4a562', '31db9bc0-a250-4bae-8982-1a7c1c4016c9', 'ar', 'انضم {0} إلى المشروع.'),
    ('2c47ed86-bbcc-430b-9bf1-1b96fc4604ba', '31db9bc0-a250-4bae-8982-1a7c1c4016c9', 'en', '{0} joined the project.'),
    ('c97af380-72a6-4b0e-bd11-220fff2c3fb3', '4f45533c-d504-46a7-9cf8-05b8fe9798f5', 'ar', 'رُفض طلب {0}.'),
    ('445128cb-98aa-4c87-863b-27aa913629fc', '4f45533c-d504-46a7-9cf8-05b8fe9798f5', 'en', '{0}''s request was rejected.'),
    ('a18594fe-69b2-4085-a8d6-6b674cf7238a', '05bd1e65-f0b7-4b63-9d0b-5e362b8632a4', 'ar', 'نسخ رقم المشروع'),
    ('3ec1dbca-2687-4db3-b594-e6dd81889e46', '05bd1e65-f0b7-4b63-9d0b-5e362b8632a4', 'en', 'Copy project UUID'),
    ('ce03baec-9c7b-4261-ba6c-e42d52e83e2d', '96dcc267-772f-47bc-976c-f83a130ff52c', 'ar', 'نُسخ رقم المشروع.'),
    ('2991d1a1-4430-4cb7-8f76-e3879a4637ff', '96dcc267-772f-47bc-976c-f83a130ff52c', 'en', 'Project UUID copied.'),
    ('e471834a-de84-46ac-a3cb-d64cf8c727e1', '32fc9a21-4354-4c84-8ad3-6f39dc98f79b', 'ar', 'طلب انضمام بانتظار موافقتك'),
    ('cc43f8ba-cbeb-43e1-b83a-8d9c41a34055', '32fc9a21-4354-4c84-8ad3-6f39dc98f79b', 'en', 'A join request waits for your approval'),
    ('7fa8ac60-d500-48fa-a58c-1e41b216b5d7', 'b3b23165-b5fc-492a-b67c-6723d3a52a84', 'ar', 'قُبل طلب انضمامك'),
    ('877f1930-65b4-4dd0-9208-8198a648b239', 'b3b23165-b5fc-492a-b67c-6723d3a52a84', 'en', 'Your join request was approved'),
    ('7fa98700-be35-4383-874b-75340d7185f2', 'e8fb6737-a9be-43c6-9060-280ce07d0344', 'ar', 'رُفض طلب انضمامك إلى مشروع'),
    ('579c7ad0-08d8-4be4-9037-8934c8024766', 'e8fb6737-a9be-43c6-9060-280ce07d0344', 'en', 'Your request to join a project was rejected'),
    ('987926f7-1352-4fa4-b625-fb6fb94684ec', '8f1cc371-f37c-4e1f-bf92-f695885156dd', 'ar', 'طلب الانضمام'),
    ('f334761c-0ab3-4691-a318-c7143b265ad4', '8f1cc371-f37c-4e1f-bf92-f695885156dd', 'en', 'join request');

-- +goose Down
SELECT 1;
