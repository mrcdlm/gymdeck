#!/bin/sh
# Baut Frontend und Server und startet gymdeck mit leerer Datenbank:
# HTTP auf 18096, davor HTTPS auf 18095. Den Einrichtungscode lesen die Tests aus .tmp/server.log.
set -eu
cd "$(dirname "$0")"
npm --prefix ../web run build >/dev/null
mkdir -p .tmp
go build -o .tmp/gymdeck ../cmd/gymdeck
go build -o .tmp/proxy ./proxy
DATA_DIR="$(mktemp -d)"
# Fester Schlüssel nur für diese Wegwerf-Datenbank.
GYMDECK_SECRET_KEY="$(printf '%032d' 0 | base64)"
export DATA_DIR GYMDECK_SECRET_KEY PORT=18096 TRUSTED_PROXIES=127.0.0.1,::1
.tmp/gymdeck serve >.tmp/server.log 2>&1 &
exec .tmp/proxy localhost:18095 http://127.0.0.1:18096
