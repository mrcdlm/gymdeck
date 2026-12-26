#!/bin/sh
# Baut Frontend und Server und startet gymdeck mit leerer Datenbank.
set -eu
cd "$(dirname "$0")"
npm --prefix ../web run build >/dev/null
mkdir -p .tmp
go build -o .tmp/gymdeck ../cmd/gymdeck
DATA_DIR="$(mktemp -d)"
export DATA_DIR PORT=18095
exec .tmp/gymdeck serve
