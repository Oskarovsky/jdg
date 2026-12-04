#!/usr/bin/env bash
# Build Linux binary and publish JDG to slyk VPS as jdg.slyk.pl
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
HOST="${DEPLOY_HOST:-91.205.75.145}"
SSH_KEY="${SSH_KEY:-$HOME/.ssh/id_ed25519}"
SSH=(ssh -i "$SSH_KEY" -o BatchMode=yes "root@$HOST")
SCP=(scp -i "$SSH_KEY" -o BatchMode=yes)
REMOTE_DIR=/opt/jdg
NGINX_NAME=nginx-jdg.slyk.pl
DOMAIN=jdg.slyk.pl

cd "$ROOT"

echo "==> Build linux/amd64"
mkdir -p "$ROOT/bin"
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o "$ROOT/bin/jdg-linux" ./cmd/jdg

echo "==> Prepare remote $HOST:$REMOTE_DIR"
"${SSH[@]}" "id jdg >/dev/null 2>&1 || useradd --system --home '$REMOTE_DIR' --shell /usr/sbin/nologin jdg
mkdir -p '$REMOTE_DIR/data' '$REMOTE_DIR/templates' '$REMOTE_DIR/static'
systemctl stop jdg 2>/dev/null || true
chown -R jdg:jdg '$REMOTE_DIR'"

echo "==> Upload binary + assets"
"${SCP[@]}" "$ROOT/bin/jdg-linux" "root@$HOST:$REMOTE_DIR/jdg.new"
rsync -az --delete -e "ssh -i $SSH_KEY -o BatchMode=yes" \
  "$ROOT/templates/" "root@$HOST:$REMOTE_DIR/templates/"
rsync -az --delete -e "ssh -i $SSH_KEY -o BatchMode=yes" \
  "$ROOT/static/" "root@$HOST:$REMOTE_DIR/static/"
"${SSH[@]}" "mv -f '$REMOTE_DIR/jdg.new' '$REMOTE_DIR/jdg'
chmod 755 '$REMOTE_DIR/jdg'
chown -R jdg:jdg '$REMOTE_DIR'"

echo "==> Env + systemd"
"${SSH[@]}" "if [ ! -f '$REMOTE_DIR/jdg.env' ]; then
  umask 077
  secret=\$(openssl rand -hex 32)
  cat > '$REMOTE_DIR/jdg.env' <<EOF
SESSION_SECRET=\$secret
SECURE_COOKIES=1
ADDR=127.0.0.1:8089
DB_PATH=/opt/jdg/data/jdg.db
# Opcjonalnie AI do oceny KUP/US:
# OPENAI_API_KEY=
# LLM_MODEL=gpt-4o-mini
EOF
  chown jdg:jdg '$REMOTE_DIR/jdg.env'
  chmod 600 '$REMOTE_DIR/jdg.env'
fi"
"${SCP[@]}" "$ROOT/deploy/jdg.service" "root@$HOST:/etc/systemd/system/jdg.service"
"${SSH[@]}" "systemctl daemon-reload && systemctl enable --now jdg && systemctl restart jdg && systemctl --no-pager --full status jdg | head -20"

echo "==> nginx vhost"
"${SCP[@]}" "$ROOT/deploy/nginx-jdg.slyk.pl.conf" \
  "root@$HOST:/etc/nginx/sites-available/$NGINX_NAME"
"${SSH[@]}" "ln -sfn /etc/nginx/sites-available/$NGINX_NAME /etc/nginx/sites-enabled/$NGINX_NAME && nginx -t && systemctl reload nginx"

if ! "${SSH[@]}" "test -f /etc/letsencrypt/live/$DOMAIN/fullchain.pem"; then
  echo "==> certbot TLS for $DOMAIN"
  if ! "${SSH[@]}" "certbot --nginx -d '$DOMAIN' --non-interactive --agree-tos -m admin@slyk.pl --redirect"; then
    echo "WARN: certbot failed (często NXDOMAIN zanim DNS się rozpropaguje)."
    echo "Po A → 91.205.75.145:"
    echo "  ssh root@$HOST \"certbot --nginx -d $DOMAIN --non-interactive --agree-tos -m admin@slyk.pl --redirect\""
  fi
else
  echo "==> TLS already present for $DOMAIN"
  "${SSH[@]}" "nginx -t && systemctl reload nginx"
fi

echo "Gotowe: https://$DOMAIN/"
echo "Demo: demo@jdg.pl / demo"
