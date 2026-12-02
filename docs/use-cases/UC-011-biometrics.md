[Documentation](../README.md) › UC-011

# UC-011: Keep a phone with fingerprint or face signed in

**What it is for:** a phone that asks for a fingerprint or face on opening never needs another code, until the session is ended on purpose (FR-35).
**Who uses it:** anyone signed in, for this phone.
**Issue:** redix-api #29; the app side is redix-app #30.

The check runs on the phone alone. The server never sees biometric data; it only remembers that this phone has it on.

## Endpoints

| Endpoint | Needs | Answers |
| --- | --- | --- |
| `POST /auth/biometrics` with `{ on }` | A session | `200` the session with new tokens and `usesBiometrics` |

Sign-in and renewal answer `usesBiometrics` too. A new sign-in starts with it off.

## Tables

| Column | Holds |
| --- | --- |
| `devices.uses_biometrics` | Whether this phone asks for a fingerprint or face on opening |

## Rules and where they live

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| A phone with it on never times out, and a session it opens after the timeout is a sign-in by fingerprint in History, «دخول بالبصمة» (redix-api #190 R8) | `auth.canRefresh`, `auth.Sessions.Renew` | `TestUC011_R190_R8_APhoneThatUsesBiometricsStaysSignedInAndHistorySaysSo` |
| Turning it off brings back the 12 hours, from that moment | `auth.Sessions.setBiometrics` | `TestUC011_R190_R8_APhoneThatUsesBiometricsStaysSignedInAndHistorySaysSo` |
| Sign-out still ends the session | `auth.canRefresh`, `auth.Sessions.Renew` | `TestUC062_SigningOutEndsThisSessionOnly` |
| It belongs to one phone, and a new sign-in starts with it off | `auth.Sessions.setBiometrics`, `devices.uses_biometrics` | `TestAC01_1_R190_R1_TheEmailedCodeOpensASessionAndRecordsIt`, `TestUC011_R190_R8_APhoneThatUsesBiometricsStaysSignedInAndHistorySaysSo` |
| Every session answer says whether it is on | `auth.Sessions.answer` | `TestUC011_R190_R8_APhoneThatUsesBiometricsStaysSignedInAndHistorySaysSo` |
| Turning it on and off is in the History table | `auth.Sessions.setBiometrics` | `TestUC011_R190_R8_APhoneThatUsesBiometricsStaysSignedInAndHistorySaysSo`, `TestR6_MyHistoryIsMyOwnLoginsLinesAlone` |
