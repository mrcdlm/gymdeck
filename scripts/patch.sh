#!/bin/bash
# Sicherheits- und Patch-Update in einem Schritt:
# aktualisieren → testen → Änderungen zeigen → nach Rückfrage committen, taggen und pushen.
#   ./scripts/patch.sh           nur wenn es etwas Neues gibt
#   ./scripts/patch.sh --neu     auch ohne neue Pakete (frisches Basis-Image, eigene Korrekturen)
set -euo pipefail
cd "$(dirname "$0")/.."
export PATH="$HOME/.local/go/bin:$HOME/.local/node/bin:$PATH"

die() { echo "Abbruch: $*" >&2; exit 1; }
step() { printf '\n== %s\n' "$*"; }

[ "$(git branch --show-current)" = main ] || die "Bitte auf main wechseln."
[ -z "$(git status --porcelain)" ] || die "Es gibt nicht committete Änderungen."
git fetch -q --tags origin
[ "$(git rev-parse HEAD)" = "$(git rev-parse origin/main)" ] || die "main und origin/main sind nicht gleich. Erst pullen oder pushen."

last=$(git tag -l 'v*' | grep -xE 'v[0-9]+\.[0-9]+\.[0-9]+' | sort -V | tail -1 || true)
[ -n "$last" ] || die "Es gibt noch keine Version. Die erste von Hand taggen."
next="${last%.*}.$((${last##*.} + 1))"
bash scripts/check-release.sh "$next" HEAD

step "Pakete aktualisieren (bisher $last, neu wäre $next)"
undo() { git checkout -q -- go.mod go.sum web e2e; echo "Änderungen zurückgenommen."; }
trap undo EXIT
minor=$(go mod edit -json | sed -n 's/.*"Go": "\([0-9]*\.[0-9]*\).*/\1/p')
latest=$(curl -fsS --max-time 20 'https://go.dev/dl/?mode=json' | grep -oE "\"version\": \"go${minor//./\\.}\.[0-9]+\"" | grep -oE 'go[0-9.]+' | sort -V | tail -1 || true)
[ -n "$latest" ] || die "Go $minor bekommt keine Updates mehr. Zuerst auf eine neue Go-Version umsteigen."
go mod edit -toolchain="$latest"
go get -u=patch ./...
# modernc.org/sqlite läuft nur mit genau der libc-Version aus seiner eigenen go.mod zuverlässig.
sqlite=$(go list -m -f '{{.Path}}@{{.Version}}' modernc.org/sqlite)
go get "$(go mod graph | sed -n "s|^$sqlite \(modernc.org/libc@.*\)|\1|p")"
go mod tidy
npm --prefix web update --no-audit
npm --prefix e2e update --no-audit

if git diff --quiet && [ "${1:-}" != --neu ]; then
  trap - EXIT
  echo "Alles aktuell."
  bash scripts/audit.sh || die "Trotzdem bekannte Lücken, siehe oben. Dafür braucht es ein größeres Update."
  exit 0
fi

step "Prüfen"
npm --prefix web ci --no-audit --silent
npm --prefix web run lint
npm --prefix web test
npm --prefix web run build
go vet ./...
go test ./...
bash deploy/update_test.sh
bash deploy/karte_test.sh
bash scripts/audit.sh || die "Es bleiben bekannte Lücken, siehe oben. Dafür braucht es ein größeres Update."

step "Seit $last enthalten"
git log --oneline "$last..HEAD"
git diff --stat
git diff -- go.mod web/package.json e2e/package.json
echo
echo "Browser-Tests laufen auf GitHub, bevor das Image entsteht."
read -rp "$next veröffentlichen? docker02 installiert es in der nächsten Nacht. [j/N] " answer
[[ $answer =~ ^[jJ]$ ]] || exit 1

trap - EXIT
git diff --quiet || git commit -qam "Patch-Update $next: Abhängigkeiten aktualisiert"
git tag "$next"
git push --atomic origin main "$next"
echo "$next ist unterwegs: Forgejo → GitHub → ghcr.io → docker02"
