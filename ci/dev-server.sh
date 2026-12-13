#!/bin/bash
# Starts this checkout's Go server as every CI tests it (redix-api-automation, redix-web-automation, redix-app's Patrol): Dev, a fresh database, the admin in
# REDIX_ADMIN_EMAIL, the emails it would send kept in REDIX_EMAIL_FOLDER, where the tests read the codes, its files in REDIX_ATTACHMENTS_FOLDER, where
# a case sees what stays on disk; its API on 5010 and its web on 5020. Never qa.
# $1 switches on the ways beside the email a mobile's code goes by - telegram, whatsApp, both or none (redix-api #215 D11) - with
# made-up settings pointed at the stand-ins the channel cases start on 5031 and 5032, never a real bot, as the PC's dev-api.ps1 -Channels does.
# The rest of the arguments, a command, then run with those settings too, since the channel cases read them as the server does; run again, it stops
# the server it started and starts it fresh, since the server keeps what a setting gave.
set -euo pipefail
channels="$1"
shift
backend="$(cd "$(dirname "$0")/../go-backend" && pwd)"
server="$RUNNER_TEMP/redix-server"
if [ -f "$server.pid" ]; then
  kill "$(cat "$server.pid")" 2> /dev/null || true
  sleep 1
fi
rm -f "$RUNNER_TEMP"/RedixDev.db*
typst="$RUNNER_TEMP/typst-x86_64-unknown-linux-musl/typst"
[ -x "$typst" ] || curl -sSfL https://github.com/typst/typst/releases/download/v0.15.1/typst-x86_64-unknown-linux-musl.tar.xz | tar -xJ -C "$RUNNER_TEMP"
[ -x "$server" ] || (cd "$backend" && GOEXPERIMENT=jsonv2 go build -o "$server" ./cmd/server)
export REDIX_ATTACHMENTS_FOLDER="$RUNNER_TEMP/attachments"
mkdir -p "$REDIX_EMAIL_FOLDER" "$REDIX_ATTACHMENTS_FOLDER"
export REDIX_Environment=Dev REDIX_Admin__Email="$REDIX_ADMIN_EMAIL" REDIX_Email__Folder="$REDIX_EMAIL_FOLDER" REDIX_Typst__Path="$typst"
export REDIX_Attachments__Folder="$REDIX_ATTACHMENTS_FOLDER"
export REDIX_Jwt__SigningKey="$(openssl rand -base64 64 | tr -d '\n')" REDIX_Database__Path="$RUNNER_TEMP/RedixDev.db"
# A made-up Google client, so this instance offers Google sign-in as qa and prod do and the cases of redix-api #188 R1 and R7 run; no case goes on to
# Google's own page, which would refuse it.
export REDIX_Google__ClientId=ci-made-up.apps.googleusercontent.com REDIX_Google__ClientSecret=ci-made-up-secret
case "$channels" in telegram | both)
  export REDIX_Telegram__Token=100000001:dev-stand-in REDIX_Telegram__Bot=redix_dev_bot REDIX_Telegram__Url=http://127.0.0.1:5031 ;;
esac
case "$channels" in whatsApp | both)
  export REDIX_WhatsApp__Token=dev-stand-in REDIX_WhatsApp__PhoneNumberId=100000000000001 REDIX_WhatsApp__Number=+15550000001 \
    REDIX_WhatsApp__AppSecret=dev-stand-in-app-secret REDIX_WhatsApp__VerifyToken=dev-stand-in-verify-token REDIX_WhatsApp__Url=http://127.0.0.1:5032 ;;
esac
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
