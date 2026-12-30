#!/bin/bash
# Starts this checkout's Go server as every CI tests it (redix-api-automation, redix-web-automation, redix-app's Patrol): Dev, a fresh database, the admin in
# REDIX_ADMIN_EMAIL, the emails it would send kept in REDIX_EMAIL_FOLDER, where the tests read the codes, its files in REDIX_ATTACHMENTS_FOLDER, where
# a case sees what stays on disk; its API on 5010 and its web on 5020. Never qa.
# $1 switches on Telegram beside the email for a mobile's code - telegram or none (redix-api #215 D11) - with made-up settings pointed at the
# stand-in the Telegram cases start on 5031, never a real bot, as the PC's dev-api.ps1 -Channels does; or resend, which sends each mail through
# Resend's API to the stand-in the Resend cases start on 5034, never Resend itself, in place of the folder (redix-api #141); or clock, whose
# server lets the clock cases run its clock ahead through PUT /test/clock (redix-api #232 R6).
# The rest of the arguments, a command, then run with those settings too, since the Telegram cases read them as the server does; run again, it stops
# the server it started and starts it fresh, since the server keeps what a setting gave.
# With GOCOVERDIR set, as redix-api's CI sets it, the server is built for coverage and writes there what it ran when stopped (redix-api #141).
set -euo pipefail
channels="$1"
shift
backend="$(cd "$(dirname "$0")/../go-backend" && pwd)"
server="$RUNNER_TEMP/redix-server"
bash "$(dirname "$0")/stop-server.sh"
rm -f "$RUNNER_TEMP"/RedixDev.db*
typst="$RUNNER_TEMP/typst-x86_64-unknown-linux-musl/typst"
[ -x "$typst" ] || curl -sSfL https://github.com/typst/typst/releases/download/v0.15.1/typst-x86_64-unknown-linux-musl.tar.xz | tar -xJ -C "$RUNNER_TEMP"
[ -x "$server" ] || (cd "$backend" && go build ${GOCOVERDIR:+-cover} -o "$server" ./cmd/server)
# The built server, which the API suite's start cases run on a database of their own with a wrong setting (findings row 571).
export REDIX_SERVER_PROGRAM="$server"
export REDIX_ATTACHMENTS_FOLDER="$RUNNER_TEMP/attachments"
mkdir -p "$REDIX_EMAIL_FOLDER" "$REDIX_ATTACHMENTS_FOLDER" ${GOCOVERDIR:+"$GOCOVERDIR"}
export REDIX_Environment=Dev REDIX_Admin__Email="$REDIX_ADMIN_EMAIL" REDIX_Email__Folder="$REDIX_EMAIL_FOLDER" REDIX_Typst__Path="$typst"
export REDIX_Attachments__Folder="$REDIX_ATTACHMENTS_FOLDER"
# Go's profiler on dev's own loopback port, which SetUpTheEnvironmentAndBaseCodeTest reads (the owner, 27 Dec 2026).
export REDIX_Dev_Profiling__Address=127.0.0.1:6061
# The metrics page on dev's port of the server, which SetUpTheEnvironmentAndBaseCodeTest reads (redix-api #151, the owner, 28 Dec 2026).
export REDIX_Dev_Metrics__Address=127.0.0.1:9472
# Each named query's runs and their time on that page, which SetUpTheEnvironmentAndBaseCodeTest reads (redix-api #232, step 6).
export REDIX_Dev_Metrics__Queries=true
export REDIX_Jwt__SigningKey="$(openssl rand -base64 64 | tr -d '\n')" REDIX_Database__Path="$RUNNER_TEMP/RedixDev.db"
# A made-up Google client, so this instance offers Google sign-in as qa and prod do and the cases of redix-api #188 run; its Google is the stand-in
# the Google cases start on 5035, never Google's own page, which would refuse it (redix-api #141 D10).
export REDIX_Google__ClientId=ci-made-up.apps.googleusercontent.com REDIX_Google__ClientSecret=ci-made-up-secret REDIX_Google__Url=http://127.0.0.1:5035
# A made-up Google Play listing, the other two stores left empty, so one run proves a set store is a link and an empty one stands gray (redix-api #162).
export REDIX_Stores__GooglePlay=https://play.google.com/store/apps/details?id=redix.made.up
# Pushes go to the stand-in the push cases start on 5033, never to Google or Huawei (redix-api #53 R18): a made-up Firebase project, its service
# account's key made anew at each start, and a made-up Huawei app, as the PC's dev-api.ps1 sets them.
firebase_key="$(openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 2> /dev/null | awk '{printf "%s\\n", $0}')"
export REDIX_Push__FirebaseKey="{\"project_id\":\"redix-dev\",\"client_email\":\"push@redix-dev.test\",\"private_key\":\"$firebase_key\"}"
export REDIX_Push__HuaweiApp=100000001 REDIX_Push__HuaweiSecret=dev-stand-in REDIX_Push__Url=http://127.0.0.1:5033
if [ "$channels" = telegram ]; then
  export REDIX_Telegram__Token=100000001:dev-stand-in REDIX_Telegram__Bot=redix_dev_bot REDIX_Telegram__Url=http://127.0.0.1:5031
fi
if [ "$channels" = resend ]; then
  export REDIX_Email__ResendKey=re_dev_stand_in REDIX_Email__From=redix@redix.test REDIX_Email__ResendUrl=http://127.0.0.1:5034
fi
if [ "$channels" = clock ]; then
  export REDIX_Clock__Movable=true
fi
(cd "$backend" && { nohup "$server" >> "$RUNNER_TEMP/api.log" 2>&1 & echo $! > "$server.pid"; })
for _ in $(seq 60); do
  if curl -sf -o /dev/null http://127.0.0.1:5020/; then
    exec "$@"
  fi
  sleep 1
done
echo "The server did not start; its log:"
cat "$RUNNER_TEMP/api.log"
exit 1
