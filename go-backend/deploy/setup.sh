#!/usr/bin/env bash
# Copyright 2026 Tech Details. All rights reserved.
# Use of this file is governed by the LICENSE file at the root of this repository.

# Prepares an Ubuntu 24.04 server for REDIX, or brings one up to date (redix-api #145). It is the record of every step: on a new server, at any
# company, copy this folder over and run it again. Running it twice changes nothing the second time (R4). The server runs three instances of
# the API, prod, qa and dev, each with its own name, port, database and files (R25), and its settings kept in its own database (#186). There is
# no backup yet (the owner, 20 Nov 2026; redix-api #157 plans it for release 2): each instance's data stays in /var/lib/redix/<instance>,
# copied by hand (README.md). Moving to a new server is that folder copied over, then this script (#186 R2).
#
# From the PC, in go-backend (README.md, "Deploying"); a filled <instance>.env is copied only for a new server or a value to change:
#   GOEXPERIMENT=jsonv2 CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags='-s -w' -o bin/redix-server ./cmd/server
#   scp -i ~/.ssh/redix -r deploy bin/redix-server [<prod.env> <qa.env> <dev.env>] root@<ip>:/opt/redix-setup/
#   ssh -i ~/.ssh/redix root@<ip> bash /opt/redix-setup/deploy/setup.sh [<instance>...]
# Each instance runs its own copy of the server program, so naming one, dev, brings its program alone to this version; naming none brings all.
#
# It installs only what REDIX needs (R15): the API, Typst for the PDFs, Postfix and OpenDKIM for the email.
# The API holds its own HTTPS certificate (D1), so there is no web server in front of it.
set -euo pipefail

here=$(cd "$(dirname "$0")/.." && pwd)
readonly here
readonly typst_version=0.15.1
readonly typst_sha256=a6d077d0a95eed5a2eba715b2dae06be954f624ccbf85758a03f389ded33118c
readonly instances=(prod qa dev)
readonly updated=("${@:-${instances[@]}}")
declare -A restarts=()

say() { printf '\n== %s\n' "$*"; }
stop() { printf '\nSTOPPED: %s\n' "$*" >&2; exit 1; }

# setting answers the value of $2 among instance $1's settings (prod, qa or dev), as step 1 read them from its database: the text after the
# first =, whatever it holds. Read as shell, the ; between two Urls ended the line, so production's port 80 was left out of the firewall and
# no name could prove itself to Let's Encrypt (found on WSL, R11); a $ in a password would have been expanded.
setting() { sed -n "s/^$2=//p" "$work/$1.env" | tail -n 1; }

# installs copies $1 to $2 with mode $3 when it differs, and answers whether it did.
installs() {
  if cmp -s "$1" "$2"; then return 1; fi
  install -D -m "$3" "$1" "$2"
}

# program answers where instance $1's own copy of the server program lies.
program() { printf '/usr/local/lib/redix/%s/redix-server' "$1"; }

say "1. This is a fresh or known Ubuntu 24.04, run as root, with the server program; each instance's settings, from its own database"
[[ $EUID -eq 0 ]] || stop "run it as root"
. /etc/os-release
[[ $ID == ubuntu && $VERSION_ID == 24.04 ]] || stop "it is made for Ubuntu 24.04, this is $PRETTY_NAME"
[[ -s $here/redix-server ]] || stop "copy bin/redix-server next to deploy/ (built on the PC, README.md \"Deploying\")"
grep -qE '^(ssh-ed25519|ssh-rsa|ecdsa-)' /root/.ssh/authorized_keys 2>/dev/null \
  || stop "no key in /root/.ssh/authorized_keys: turning passwords off would lock everyone out"
id redix >/dev/null 2>&1 || useradd --system --home-dir /var/lib/redix --no-create-home --shell /usr/sbin/nologin redix
install -d -m 700 /etc/redix
install -d -m 750 -o redix -g redix /var/lib/redix /var/lib/redix/certificates
for instance in "${updated[@]}"; do
  [[ " ${instances[*]} " == *" $instance "* ]] || stop "there is no instance $instance, only ${instances[*]}"
  installs "$here/redix-server" "$(program "$instance")" 755 && restarts[$instance]=true
done
# Every setting is a row of the instance's own database (redix-api #186 R1), read here through the server program, as its redix user, into
# a folder root alone reads (R9). systemd hands an instance only which it is and where its database lies (R5).
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
declare -A environment_of=([prod]=Prod [qa]=QA [dev]=Dev)
for instance in "${instances[@]}"; do
  install -d -m 750 -o redix -g redix "/var/lib/redix/$instance" "/var/lib/redix/$instance/attachments"
  printf 'REDIX_Environment=%s\nREDIX_Database__Path=/var/lib/redix/%s/redix.db\n' "${environment_of[$instance]}" "$instance" > "$work/$instance.start"
  mapfile -t start < "$work/$instance.start"
  # What the instance's settings file held before #186, then a filled one beside deploy/ (a new server, or a value to change), each kept in
  # the database (D4); the filled one is deleted once kept.
  for file in "/etc/redix/$instance.env" "$here/$instance.env"; do
    if [[ -s $file ]]; then
      tr -d '\r' < "$file" | runuser -u redix -- env "${start[@]}" "$(program "$instance")" settings import
      restarts[$instance]=true
    fi
  done
  rm -f "$here/$instance.env"
  installs "$work/$instance.start" "/etc/redix/$instance.env" 600 && restarts[$instance]=true
  runuser -u redix -- env "${start[@]}" "$(program "$instance")" settings export > "$work/$instance.env"
done
for instance in "${updated[@]}"; do
  for key in REDIX_Urls REDIX_Domain REDIX_Jwt__SigningKey REDIX_Admin__Email REDIX_Email__From; do
    [[ -n $(setting "$instance" "$key") ]] || stop "$key is not set for $instance: name it in a filled $instance.env beside deploy/ (deploy/$instance.env.example)"
  done
done
[[ -n $(setting prod REDIX_Certificates__Proves) ]] || stop "REDIX_Certificates__Proves is not set for prod: production's port 80 proves qa's and dev's names"
for key in REDIX_Email__RelayLogin REDIX_Email__RelayKey; do
  [[ -n $(setting prod "$key") ]] || stop "$key is not set for prod: the mail leaves through Resend's relay (step 7)"
done
# The mail leaves under production's name, whichever instance sends it.
domain=$(setting prod REDIX_Domain)
readonly domain

say "2. The clock reads UTC (R14)"
timedatectl set-timezone UTC

say "3. Ubuntu's packages, and its security updates every day (R7, R9)"
debconf-set-selections <<EOF
postfix postfix/main_mailer_type select Internet Site
postfix postfix/mailname string $domain
EOF
export DEBIAN_FRONTEND=noninteractive
apt-get update -q
apt-get install -y -q --no-install-recommends openssh-server ufw unattended-upgrades postfix libsasl2-modules opendkim opendkim-tools
cat > /etc/apt/apt.conf.d/20auto-upgrades <<'EOF'
APT::Periodic::Update-Package-Lists "1";
APT::Periodic::Unattended-Upgrade "1";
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

say "5. The firewall lets in SSH and the ports each instance's REDIX_Urls and REDIX_Web__Urls name, and closes any other it had opened"
# (R7, R21, R25; the web's, redix-api #161: 443, 9444 and 9445 once each instance's settings open its web)
open="22/tcp"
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

say "7. Email: Postfix sends from this machine alone, OpenDKIM signs it (R12), Resend's relay carries it"
# The company blocks port 25 out (#147, Q7), the one way a mail server reaches another, so Postfix hands each signed message to Resend's
# relay on 587, which delivers it (the owner, 29 Nov 2026: Resend's free plan, Brevo asking an SMS code he could not receive). Its login is
# the word resend, its key an API key with sending access. Should port 25 open, the relay's four settings go and mail leaves directly.
relay='[smtp.resend.com]:587'
(umask 077 && printf '%s %s:%s\n' "$relay" "$(setting prod REDIX_Email__RelayLogin)" "$(setting prod REDIX_Email__RelayKey)" > /etc/postfix/sasl_passwd.new)
installs /etc/postfix/sasl_passwd.new /etc/postfix/sasl_passwd 600 && postmap /etc/postfix/sasl_passwd
rm /etc/postfix/sasl_passwd.new
postconf -e "inet_interfaces = loopback-only" "inet_protocols = ipv4" "myhostname = $domain" "mydomain = $domain" 'myorigin = $mydomain' \
  "mydestination = localhost" "smtpd_tls_security_level = none" "smtp_tls_security_level = encrypt" \
  "relayhost = $relay" "smtp_sasl_auth_enable = yes" "smtp_sasl_password_maps = hash:/etc/postfix/sasl_passwd" "smtp_sasl_security_options = noanonymous" \
  "smtpd_milters = inet:127.0.0.1:8891" 'non_smtpd_milters = $smtpd_milters' "milter_default_action = accept"
keys=/etc/opendkim/keys/$domain
if [[ ! -s $keys/redix.private ]]; then
  install -d -m 700 -o opendkim -g opendkim "$keys"
  opendkim-genkey -b 2048 -d "$domain" -D "$keys" -s redix
  chown opendkim:opendkim "$keys"/redix.*
fi
cat > /etc/opendkim.conf <<EOF
# redix-api #145: signs every message this machine sends for $domain with the selector redix.
Syslog yes
UserID opendkim
UMask 007
Mode s
Domain $domain
Selector redix
KeyFile $keys/redix.private
Socket inet:8891@127.0.0.1
PidFile /run/opendkim/opendkim.pid
EOF
systemctl enable opendkim postfix
systemctl restart opendkim postfix

say "8. The services: the three instances of the API"
installs "$here/deploy/redix@.service" /etc/systemd/system/redix@.service 644 && for instance in "${instances[@]}"; do restarts[$instance]=true; done
systemctl daemon-reload
services=("${instances[@]/#/redix@}")
systemctl enable --now "${services[@]}"
for instance in "${!restarts[@]}"; do systemctl restart "redix@$instance"; done

say "9. What runs now (R10: no request is sent to the API)"
for service in "${services[@]}" postfix opendkim; do
  printf '%-26s %s\n' "$service" "$(systemctl is-active "$service")"
done
for instance in "${instances[@]}"; do
  name=$(setting "$instance" REDIX_Domain)
  https_url=$(setting "$instance" REDIX_Urls)
  https_url=${https_url%%;*}
  printf '%s, %s:%s\n' "$instance" "$name" "${https_url##*:}"
  echo | timeout 20 openssl s_client -connect "$name:${https_url##*:}" -servername "$name" 2>/dev/null \
    | openssl x509 -noout -issuer -enddate 2>/dev/null || echo "HTTPS: no certificate yet - is the A record $name -> this server?"
  web_url=$(setting "$instance" REDIX_Web__Urls)
  if [[ -n $web_url ]]; then printf '%s web, https://%s:%s\n' "$instance" "$name" "${web_url##*:}"; fi
done
if timeout 5 bash -c "exec 3<>/dev/tcp/smtp.resend.com/587" 2>/dev/null; then
  echo "The mail relay: smtp.resend.com:587 reached"
else
  echo "The mail relay: smtp.resend.com:587 NOT reached - every message waits in Postfix's queue"
fi

say "10. The DNS records: each instance's name (R25), the mail's (R13), and this server's reverse DNS, set in the company's panel"
for instance in "${instances[@]}"; do
  printf '%s.  A  %s\n' "$(setting "$instance" REDIX_Domain)" "$(hostname -I | awk '{print $1}')"
done
cat <<EOF
$(hostname -I | awk '{print $1}')  PTR  $domain.
$domain.         TXT  "v=spf1 a:$domain include:_spf.mx.cloudflare.net -all"
_dmarc.$domain.  TXT  "v=DMARC1; p=quarantine"
EOF
cat "$keys/redix.txt"
