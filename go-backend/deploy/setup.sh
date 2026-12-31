#!/usr/bin/env bash
# Copyright 2026 Tech Details. All rights reserved.
# Use of this file is governed by the LICENSE file at the root of this repository.

# Prepares an Ubuntu 24.04 server for REDIX, or brings one up to date (redix-api #145). It is the record of every step: on a new server, at any
# company, copy this folder over and run it again. Running it twice changes nothing the second time (R4). The server runs three instances of
# the API, prod, qa and dev, each with its own name, port, database and files (R25), and its settings kept in its own database (#186). There is
# no backup (the owner, 15 Dec 2026, closing redix-api #157): a lost server is a new one, each project imported from its Excel report or JSON
# file; each instance's data stays in /var/lib/redix/<instance>, copied by hand (README.md). Moving to a new server is that folder copied
# over, then this script (#186 R2).
#
# From the PC, in go-backend (README.md, "Deploying"); a filled <instance>.env is copied only for a new server or a value to change:
#   CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags='-s -w' -o bin/redix-server ./cmd/server
#   scp -i ~/.ssh/redix -r deploy bin/redix-server [<prod.env> <qa.env> <dev.env>] root@<ip>:/opt/redix-setup/
#   ssh -i ~/.ssh/redix root@<ip> bash /opt/redix-setup/deploy/setup.sh [<instance>...]
# Each instance runs its own copy of the server program, so naming one, dev, brings its program alone to this version; naming none brings all.
#
# It installs only what REDIX needs (R15): the API, Typst for the PDFs and sqlite3 to read a database by hand; the mail leaves through
# Resend's API (redix-api #191); and the monitoring, separate from the API, which Grafana shows on production's name, port 3000 (redix-api
# #151), reading each instance's metrics page on a port of the server itself. The API holds its own HTTPS certificate (D1), so there is no web
# server in front of it.
set -euo pipefail

here=$(cd "$(dirname "$0")/.." && pwd)
readonly here
readonly typst_version=0.15.1
readonly typst_sha256=a6d077d0a95eed5a2eba715b2dae06be954f624ccbf85758a03f389ded33118c
readonly victoria_metrics_version=1.158.0
readonly victoria_metrics_sha256=e79ed8a7f4c83d5ec11f14e701120ed79d6724a8d613b82c3bcc1505edb0c311
readonly victoria_logs_version=1.57.0
readonly victoria_logs_sha256=f4f6b09eb65ce29570ab80db615c324192069be4eeed80f5db5077bd9ac4273c
readonly grafana_version=13.4.1
readonly grafana_url=https://dl.grafana.com/grafana/release/13.4.1/grafana_13.4.1_50820429376_linux_amd64.deb
readonly grafana_sha256=df7525dc6bb7b971cc2fda58c25b9ad1823daf71954e8c2f2a57f1b2c1529850
readonly logs_plugin_version=0.36.1
readonly logs_plugin_sha256=df4348621321aa69f146c7d9583b740338eaef24a55f4fac9f9d1de03ee81cc8
readonly instances=(prod qa dev)
# Where each instance's metrics page answers, on the server itself (redix-api #151, the owner, 28 Dec 2026).
declare -rA metrics_port=([prod]=9470 [qa]=9471 [dev]=9472)
readonly updated=("${@:-${instances[@]}}")
declare -A restarts=()

say() { printf '\n== %s\n' "$*"; }
stop() { printf '\nSTOPPED: %s\n' "$*" >&2; exit 1; }

# setting answers the value of $2 among instance $1's settings (prod, qa or dev), as step 1 read them from its database: the text after the
# first =, whatever it holds. Read as shell, the ; between two Urls ended the line, so production's port 80 was left out of the firewall and
# no name could prove itself to Let's Encrypt (found on WSL, R11); a $ in a password would have been expanded.
setting() { sed -n "s/^$2=//p" "$work/$1.env" | tail -n 1; }

# port answers the port of the first address instance $1's setting $2 names, such as REDIX_Urls.
port() { local url; url=$(setting "$1" "$2"); url=${url%%;*}; printf '%s' "${url##*:}"; }

# installs copies $1 to $2 with mode $3 when it differs, and answers whether it did.
installs() {
  if cmp -s "$1" "$2"; then return 1; fi
  install -D -m "$3" "$1" "$2"
}

# packages runs apt-get, waiting up to ten minutes for Ubuntu's own daily upgrade to let go of the package lock instead of stopping at it
# (found on WSL, redix-api #151).
packages() { apt-get -o DPkg::Lock::Timeout=600 "$@"; }

# program answers where instance $1's own copy of the server program lies.
program() { printf '/usr/local/lib/redix/%s/redix-server' "$1"; }

# above answers whether version $2 is higher than version $1, as sort -V orders them.
above() { [[ $1 != "$2" && $(printf '%s\n%s\n' "$1" "$2" | sort -V | tail -n 1) == "$2" ]]; }

say "1. This is a fresh or known Ubuntu 24.04, run as root, with the server program; each instance's settings, from its own database"
[[ $EUID -eq 0 ]] || stop "run it as root"
. /etc/os-release
[[ $ID == ubuntu && $VERSION_ID == 24.04 ]] || stop "it is made for Ubuntu 24.04, this is $PRETTY_NAME"
[[ -s $here/redix-server ]] || stop "copy bin/redix-server next to deploy/ (built on the PC, README.md \"Deploying\")"
# scp keeps no mode from the PC: the program is made runnable here, so it can say its version before it is installed.
chmod 755 "$here/redix-server"
version=$("$here/redix-server" version) || stop "the program beside deploy/ answers no version: build it again from go-backend (README.md \"Deploying\")"
grep -qE '^(ssh-ed25519|ssh-rsa|ecdsa-)' /root/.ssh/authorized_keys 2>/dev/null \
  || stop "no key in /root/.ssh/authorized_keys: turning passwords off would lock everyone out"
id redix >/dev/null 2>&1 || useradd --system --home-dir /var/lib/redix --no-create-home --shell /usr/sbin/nologin redix
install -d -m 700 /etc/redix
install -d -m 750 -o redix -g redix /var/lib/redix /var/lib/redix/certificates
# A changed program goes to an instance only with a version above the one that instance runs, kept beside its program, so the same version
# can still go on from dev to qa (the owner, 28 Dec 2026: never deploy the web without raising its version first).
for instance in "${updated[@]}"; do
  [[ " ${instances[*]} " == *" $instance "* ]] || stop "there is no instance $instance, only ${instances[*]}"
  runs=$(cat "$(program "$instance").version" 2>/dev/null || true)
  cmp -s "$here/redix-server" "$(program "$instance")" || [[ -z $runs ]] || above "$runs" "$version" \
    || stop "$instance runs version $runs and this program is $version: raise Version in go-backend/web/shell/site.go first, its right number for a fix (1.1.0 to 1.1.1), its middle one for a feature (1.1.1 to 1.2.0)"
  installs "$here/redix-server" "$(program "$instance")" 755 && restarts[$instance]=true
  printf '%s\n' "$version" > "$(program "$instance").version"
done
# Every setting is a row of the instance's own database (redix-api #186 R1), read here through the server program, as its redix user, into
# a folder root alone reads (R9). systemd hands an instance only which it is and where its database lies (R5).
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
declare -A environment_of=([prod]=Prod [qa]=QA [dev]=Dev)
for instance in "${instances[@]}"; do
  install -d -m 750 -o redix -g redix "/var/lib/redix/$instance" "/var/lib/redix/$instance/attachments"
  # The failed requests' own file, which nothing read, went for the journal line Grafana reads (findings row 569).
  rm -f "/var/lib/redix/$instance"/incidents.db*
  printf 'REDIX_Environment=%s\nREDIX_Database__Path=/var/lib/redix/%s/redix.db\n' "${environment_of[$instance]}" "$instance" > "$work/$instance.start"
  mapfile -t start < "$work/$instance.start"
  # A filled settings file beside deploy/ (a new server, or a value to change) is kept in the database (D4), then deleted.
  if [[ -s $here/$instance.env ]]; then
    tr -d '\r' < "$here/$instance.env" | runuser -u redix -- env "${start[@]}" "$(program "$instance")" settings import
    restarts[$instance]=true
  fi
  rm -f "$here/$instance.env"
  installs "$work/$instance.start" "/etc/redix/$instance.env" 600 && restarts[$instance]=true
  runuser -u redix -- env "${start[@]}" "$(program "$instance")" settings export > "$work/$instance.env"
done
for instance in "${updated[@]}"; do
  for key in REDIX_Urls REDIX_Domain REDIX_Jwt__SigningKey REDIX_Admin__Email REDIX_Email__From REDIX_Email__ResendKey; do
    [[ -n $(setting "$instance" "$key") ]] || stop "$key is not set for $instance: name it in a filled $instance.env beside deploy/ (deploy/$instance.env.example)"
  done
done
# Telegram hands a bot's messages to one reader, so one instance at a time holds the bot's token (redix-api #215 R20, G7).
for instance in "${instances[@]}"; do setting "$instance" REDIX_Telegram__Token; done | grep . | sort | uniq -d | grep -q . &&
  stop "two instances hold one Telegram bot's token, and Telegram answers one of them only: keep it in one instance's settings (redix-api #215 G7)"
[[ -n $(setting prod REDIX_Certificates__Proves) ]] || stop "REDIX_Certificates__Proves is not set for prod: production's port 80 proves qa's and dev's names"
for key in REDIX_Grafana__User REDIX_Grafana__Password; do
  [[ -n $(setting prod "$key") ]] || stop "$key is not set for prod: Grafana's username and password, in a filled prod.env beside deploy/ (redix-api #151 D4)"
done
# Production's name, which Grafana answers on (step 9).
domain=$(setting prod REDIX_Domain)
readonly domain
# Every instance's web links to the one Grafana, on production's name (redix-api #151 D11).
for instance in "${instances[@]}"; do
  [[ $(setting "$instance" REDIX_Monitoring__Url) == "https://$domain:3000" ]] && continue
  mapfile -t start < "/etc/redix/$instance.env"
  echo "REDIX_Monitoring__Url=https://$domain:3000" | runuser -u redix -- env "${start[@]}" "$(program "$instance")" settings import
  restarts[$instance]=true
done
# Each instance named gets its metrics page as its program reaches a version that holds one, so an instance not named keeps its settings and
# runs on; VictoriaMetrics reads the page of each instance whose settings name it (step 9).
for instance in "${updated[@]}"; do
  address=127.0.0.1:${metrics_port[$instance]}
  [[ $(setting "$instance" REDIX_Metrics__Address) == "$address" ]] && continue
  mapfile -t start < "/etc/redix/$instance.env"
  echo "REDIX_Metrics__Address=$address" | runuser -u redix -- env "${start[@]}" "$(program "$instance")" settings import
  echo "REDIX_Metrics__Address=$address" >> "$work/$instance.env"
  restarts[$instance]=true
done

say "2. The clock reads UTC (R14), and a connection keeps its sending speed after a pause (redix-api #232)"
timedatectl set-timezone UTC
# Linux sends again from about 14 KB once a connection has paused, so an answer bigger than that took a round trip more for each doubling to
# reach a phone that had paused between two requests. One machine: dev, qa and prod alike (the owner, 30 Dec 2026).
cat > /etc/sysctl.d/60-redix.conf <<'EOF'
net.ipv4.tcp_slow_start_after_idle = 0
EOF
sysctl -q -p /etc/sysctl.d/60-redix.conf

say "3. Ubuntu's packages, its security updates every day, and a week of logs and temporary files, kept by Ubuntu's own jobs (R7, R9, redix-api #220)"
export DEBIAN_FRONTEND=noninteractive
packages update -q
# sqlite3 reads an instance's database by hand; the server program carries its own SQLite (modernc.org/sqlite) and needs no library.
packages install -y -q --no-install-recommends openssh-server ufw unattended-upgrades sqlite3
# apt-daily also deletes the packages it downloaded, every 7 days. An update that needs a reboot, a kernel or libc, takes effect at the next
# 00:00 UTC, 03:00 in Riyadh: unattended-upgrades restarts the server then, about a minute down (the owner, 15 Dec 2026).
cat > /etc/apt/apt.conf.d/20auto-upgrades <<'EOF'
APT::Periodic::Update-Package-Lists "1";
APT::Periodic::Unattended-Upgrade "1";
APT::Periodic::CleanInterval "7";
Unattended-Upgrade::Automatic-Reboot "true";
Unattended-Upgrade::Automatic-Reboot-Time "00:00";
EOF
# rsyslog wrote every journal line a second time into /var/log; the journal keeps them, a week (deploy/monitoring/journald.conf).
packages purge -y -q rsyslog
rm -f /var/log/{syslog,kern.log,auth.log,mail.log,mail.err,user.log,cron.log,ufw.log}*
# The daily systemd-tmpfiles-clean deletes what in /tmp and /var/tmp is older than a week; /tmp is also emptied at boot, as Ubuntu's own line says.
cat > /etc/tmpfiles.d/tmp.conf <<'EOF'
D /tmp 1777 root root 7d
d /var/tmp 1777 root root 7d
EOF

say "4. SSH takes keys only (R7)"
cat > /etc/ssh/sshd_config.d/10-redix.conf <<'EOF'
# redix-api #145: keys only, never a password.
PasswordAuthentication no
KbdInteractiveAuthentication no
PermitRootLogin prohibit-password
EOF
# The check needs sshd's privilege separation directory, which ssh.service makes when it first runs: a machine where SSH never ran yet
# (WSL, R11) lacks it.
install -d -m 755 /run/sshd
sshd -t
systemctl try-reload-or-restart ssh

say "5. The firewall lets in SSH, Grafana and the ports each instance's REDIX_Urls and REDIX_Web__Urls name, and closes any other it had opened"
# (R7, R21, R25; the web's, redix-api #161: 443, 9444 and 9445 once each instance's settings open its web; Grafana's, redix-api #151 D5)
open="22/tcp 3000/tcp"
for instance in "${instances[@]}"; do
  urls="$(setting "$instance" REDIX_Urls);$(setting "$instance" REDIX_Web__Urls)"
  for url in ${urls//;/ }; do open+=" ${url##*:}/tcp"; done
done
for rule in $(ufw show added | awk '$1 == "ufw" && $2 == "allow" {print $3}'); do
  [[ " $open " == *" $rule "* ]] || ufw delete allow "$rule"
done
for rule in $open; do ufw allow "$rule"; done
ufw --force enable

say "6. Typst $typst_version, checked against its pinned SHA-256 (R9)"
download=$work
if [[ $(typst --version 2>/dev/null) != "typst $typst_version "* ]]; then
  curl -fsSL -o "$download/typst.tar.xz" "https://github.com/typst/typst/releases/download/v$typst_version/typst-x86_64-unknown-linux-musl.tar.xz"
  echo "$typst_sha256  $download/typst.tar.xz" | sha256sum -c -
  tar -xJf "$download/typst.tar.xz" -C "$download" --strip-components=1 typst-x86_64-unknown-linux-musl/typst
  install -m 755 "$download/typst" /usr/local/bin/typst
fi

say "7. Email: each instance hands its mail to Resend's API, which fills its template and signs it; nothing here handles mail"
# Until redix-api #191 (11 Dec 2026) Postfix and OpenDKIM sent it through Resend's relay; a server they were installed on loses them, their
# settings and OpenDKIM's key with them. Nothing else depends on them.
packages purge -y -q postfix libsasl2-modules opendkim opendkim-tools
rm -rf /etc/postfix /etc/opendkim /etc/opendkim.conf

say "8. The services: the three instances of the API"
installs "$here/deploy/redix@.service" /etc/systemd/system/redix@.service 644 && for instance in "${instances[@]}"; do restarts[$instance]=true; done
systemctl daemon-reload
services=("${instances[@]/#/redix@}")
systemctl enable --now "${services[@]}"
for instance in "${!restarts[@]}"; do systemctl restart "redix@$instance"; done

say "9. Monitoring (redix-api #151): Grafana on https://$domain:3000 reads the server's figures, each instance's metrics page and the journal"
packages install -y -q --no-install-recommends prometheus-node-exporter prometheus-blackbox-exporter systemd-journal-remote
monitoring=(prometheus-node-exporter prometheus-blackbox-exporter victoria-metrics victoria-logs systemd-journal-upload grafana-server)
declare -A changed=()
# fetch downloads $2 as $1 and checks it against its pinned SHA-256 $3 (D16).
fetch() {
  curl -fsSL -o "$download/$1" "$2"
  echo "$3  $download/$1" | sha256sum -c -
}
# victoria installs VictoriaMetrics' program $1 (victoria-metrics or victoria-logs) at version $2, from its GitHub project $3, checked against
# $4, when it differs.
victoria() {
  [[ $("/usr/local/bin/$1-prod" -version 2>/dev/null) == *"-v$2-"* ]] && return
  fetch "$1.tar.gz" "https://github.com/VictoriaMetrics/$3/releases/download/v$2/$1-linux-amd64-v$2.tar.gz" "$4"
  tar -xzf "$download/$1.tar.gz" -C "$download" "$1-prod"
  install -m 755 "$download/$1-prod" "/usr/local/bin/$1-prod"
  changed[$1]=true
}
victoria victoria-metrics "$victoria_metrics_version" VictoriaMetrics "$victoria_metrics_sha256"
victoria victoria-logs "$victoria_logs_version" VictoriaLogs "$victoria_logs_sha256"
if [[ $(dpkg-query -W -f='${Version}' grafana 2>/dev/null) != "$grafana_version" ]]; then
  fetch grafana.deb "$grafana_url" "$grafana_sha256"
  packages install -y -q --no-install-recommends "$download/grafana.deb"
  changed[grafana-server]=true
fi
plugins=/var/lib/grafana/plugins
if ! grep -qs "\"version\": *\"$logs_plugin_version\"" "$plugins/victoriametrics-logs-datasource/plugin.json"; then
  fetch logs-plugin.tar.gz "https://github.com/VictoriaMetrics/victorialogs-datasource/releases/download/v$logs_plugin_version/victoriametrics-logs-datasource-v$logs_plugin_version.tar.gz" "$logs_plugin_sha256"
  rm -rf "$plugins/victoriametrics-logs-datasource"
  install -d -o grafana -g grafana "$plugins"
  tar -xzf "$download/logs-plugin.tar.gz" -C "$plugins"
  chown -R grafana:grafana "$plugins"
  changed[grafana-server]=true
fi
# The doors blackbox_exporter asks, from each instance's settings: its API's /health, and its web where it opens one (G4).
for instance in "${instances[@]}"; do
  name=$(setting "$instance" REDIX_Domain)
  printf -- '- targets: [https://%s:%s/health]\n  labels: {environment: %s, door: api, module: health}\n' "$name" "$(port "$instance" REDIX_Urls)" "$instance"
  [[ -z $(setting "$instance" REDIX_Web__Urls) ]] ||
    printf -- '- targets: [https://%s:%s/]\n  labels: {environment: %s, door: web, module: web}\n' "$name" "$(port "$instance" REDIX_Web__Urls)" "$instance"
done > "$work/doors.yml"
# The metrics pages VictoriaMetrics reads, each instance's whose settings name one (step 1).
for instance in "${instances[@]}"; do
  address=$(setting "$instance" REDIX_Metrics__Address)
  [[ -z $address ]] || printf -- '- targets: [%s]\n  labels: {environment: %s}\n' "$address" "$instance"
done > "$work/pages.yml"
# What Grafana takes from production's settings, in a file root alone reads: its admin's username and password, which it reads at its first
# start, so admin/admin never answers (D4); and its mail, leaving through Resend's SMTP with production's key, from its address, to its admin
# (D8).
printf 'GF_SECURITY_ADMIN_USER=%s\nGF_SECURITY_ADMIN_PASSWORD=%s\nGF_SMTP_PASSWORD=%s\nGF_SMTP_FROM_ADDRESS=%s\nREDIX_ALERT_TO=%s\n' \
  "$(setting prod REDIX_Grafana__User)" "$(setting prod REDIX_Grafana__Password)" "$(setting prod REDIX_Email__ResendKey)" \
  "$(setting prod REDIX_Email__From)" "$(setting prod REDIX_Admin__Email)" > "$work/grafana.env"
sed "s/{domain}/$domain/g" "$here/deploy/monitoring/grafana.conf" > "$work/grafana.conf"
source=$here/deploy/monitoring
while read -r file target mode unit; do
  installs "$file" "$target" "$mode" && changed[$unit]=true
done <<FILES
$source/node-exporter.conf       /etc/systemd/system/prometheus-node-exporter.service.d/redix.conf      644 prometheus-node-exporter
$source/blackbox-exporter.conf   /etc/systemd/system/prometheus-blackbox-exporter.service.d/redix.conf  644 prometheus-blackbox-exporter
$source/blackbox.yml             /etc/redix-monitoring/blackbox.yml                                     644 prometheus-blackbox-exporter
$source/victoria-metrics.service /etc/systemd/system/victoria-metrics.service                           644 victoria-metrics
$source/scrape.yml               /etc/redix-monitoring/scrape.yml                                       644 victoria-metrics
$work/doors.yml                  /etc/redix-monitoring/doors.yml                                        644 victoria-metrics
$work/pages.yml                  /etc/redix-monitoring/pages.yml                                        644 victoria-metrics
$source/victoria-logs.service    /etc/systemd/system/victoria-logs.service                              644 victoria-logs
$source/journald.conf            /etc/systemd/journald.conf.d/redix.conf                                644 systemd-journald
$source/journal-upload.conf      /etc/systemd/system/systemd-journal-upload.service.d/redix.conf        644 systemd-journal-upload
$work/grafana.conf               /etc/systemd/system/grafana-server.service.d/redix.conf                644 grafana-server
$source/datasources.yaml         /etc/grafana/provisioning/datasources/redix.yaml                       644 grafana-server
$source/dashboards.yaml          /etc/grafana/provisioning/dashboards/redix.yaml                        644 grafana-server
$source/alerts.yaml              /etc/grafana/provisioning/alerting/redix.yaml                          644 grafana-server
$source/redix.json               /etc/grafana/dashboards/redix.json                                     644 grafana-server
FILES
# Past its first start Grafana keeps its admin's password in its own database, so a password changed in production's settings is set there.
if installs "$work/grafana.env" /etc/grafana/redix.env 600; then
  changed[grafana-server]=true
  [[ ! -s /var/lib/grafana/grafana.db ]] || setting prod REDIX_Grafana__Password | runuser -u grafana -- grafana cli --homepath /usr/share/grafana \
    --config /etc/grafana/grafana.ini admin reset-admin-password --password-from-stdin > /dev/null
fi
# journal-upload starts at the journal's end the first time, not at its first line: a server's weeks of journal sent at once took VictoriaLogs
# past its memory cap again and again (the first deploy, 15 Dec 2026). Later it resumes from the cursor it saves there itself.
upload=/var/lib/private/systemd/journal-upload
if [[ ! -s $upload/state ]]; then
  mkdir -p "$upload" && chmod 700 /var/lib/private
  printf 'LAST_CURSOR=%s\n' "$(journalctl -n 1 --show-cursor -o cat | sed -n 's/^-- cursor: //p')" > "$upload/state"
  chown --reference="$upload" "$upload/state"
  changed[systemd-journal-upload]=true
fi
systemctl daemon-reload
systemctl enable --now "${monitoring[@]}"
for unit in "${!changed[@]}"; do systemctl restart "$unit"; done

say "10. What runs now (R10: no request is sent to the API)"
for service in "${services[@]}" "${monitoring[@]}"; do
  printf '%-30s %s\n' "$service" "$(systemctl is-active "$service")"
done
for instance in "${instances[@]}"; do
  name=$(setting "$instance" REDIX_Domain)
  printf '%s, %s:%s\n' "$instance" "$name" "$(port "$instance" REDIX_Urls)"
  echo | timeout 20 openssl s_client -connect "$name:$(port "$instance" REDIX_Urls)" -servername "$name" 2>/dev/null \
    | openssl x509 -noout -issuer -enddate 2>/dev/null || echo "HTTPS: no certificate yet - is the A record $name -> this server?"
  if [[ -n $(setting "$instance" REDIX_Web__Urls) ]]; then printf '%s web, https://%s:%s\n' "$instance" "$name" "$(port "$instance" REDIX_Web__Urls)"; fi
done
echo "Monitoring: https://$domain:3000"
if timeout 5 bash -c "exec 3<>/dev/tcp/api.resend.com/443" 2>/dev/null; then
  echo "The mail: api.resend.com:443 reached"
else
  echo "The mail: api.resend.com:443 NOT reached - no code is mailed"
fi

say "11. The DNS records each instance's name (R25) and the mail (R13) need, set in the company's panel"
for instance in "${instances[@]}"; do
  printf '%s.  A  %s\n' "$(setting "$instance" REDIX_Domain)" "$(hostname -I | awk '{print $1}')"
  printf '_dmarc.%s.  TXT  "v=DMARC1; p=quarantine"\n' "$(setting "$instance" REDIX_Domain)"
done
# The server sends no mail since redix-api #191, so the domain's SPF names only Cloudflare, which forwards what arrives; Resend signs its own.
printf '%s.  TXT  "v=spf1 include:_spf.mx.cloudflare.net -all"\n' "$domain"
