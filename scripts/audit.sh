#!/bin/bash
# Sucht nach bekannten Lücken in Go, Go-Paketen und npm-Paketen.
set -uo pipefail
cd "$(dirname "$0")/.." || exit 1
status=0
# Das Go-Programm bettet web/dist ein; ein leeres Verzeichnis genügt für die Prüfung.
go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./... || status=1
for dir in web e2e; do
  echo "npm audit: $dir"
  npm --prefix "$dir" audit --audit-level=moderate || status=1
done
exit $status
