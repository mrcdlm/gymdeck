#!/bin/sh
# Baut Frontend und Server und startet gymdeck mit leerer Datenbank:
# HTTP auf 18096, davor HTTPS auf 18095, nachgebauter OIDC-Anbieter auf 18094. Den Einrichtungscode lesen die Tests aus .tmp/server.log.
set -eu
cd "$(dirname "$0")"
npm --prefix ../web run build >/dev/null
mkdir -p .tmp
go build -o .tmp/gymdeck ../cmd/gymdeck
go build -o .tmp/proxy ./proxy
DATA_DIR="$(mktemp -d)"
# Erfundene Kartendaten. Mit KARTE=<Ordner> lassen sich echte ansehen.
MAP_DIR="${KARTE:-$PWD/.tmp/karte}"
[ -n "${KARTE:-}" ] || node karte.ts "$MAP_DIR"
# Fester Schlüssel nur für diese Wegwerf-Datenbank.
GYMDECK_SECRET_KEY="$(printf '%032d' 0 | base64)"
export DATA_DIR MAP_DIR GYMDECK_SECRET_KEY PORT=18096 TRUSTED_PROXIES=127.0.0.1,::1
export GYMDECK_BASE_URL=https://localhost:18095 OIDC_ISSUER=https://127.0.0.1:18094 OIDC_CLIENT_ID=gymdeck OIDC_CLIENT_SECRET=erfunden
export SSL_CERT_FILE="$PWD/.tmp/cert.pem"
.tmp/gymdeck serve >.tmp/server.log 2>&1 &
exec .tmp/proxy localhost:18095 http://127.0.0.1:18096 127.0.0.1:18094 .tmp/cert.pem
