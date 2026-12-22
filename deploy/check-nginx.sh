#!/bin/sh
# Test the checked-in virtual host with a temporary TLS certificate. No reload.
set -eu
umask 077
here=$(CDPATH= cd -P "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' HUP INT TERM

mkdir -p "$tmp/tesla-site/tls" "$tmp/logs"
openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj /CN=localhost \
    -keyout "$tmp/tesla-site/tls/privkey.pem" \
    -out "$tmp/tesla-site/tls/fullchain.pem" 2>"$tmp/cert.log"
cp "$here/nginx/tesla-site.conf" "$tmp/site.conf"
cat >"$tmp/nginx.conf" <<'EOF'
error_log stderr;
pid nginx.pid;
events {}
http {
    access_log off;
    client_body_temp_path body;
    proxy_temp_path proxy;
    include site.conf;
}
EOF
nginx -t -p "$tmp/" -c "$tmp/nginx.conf"
