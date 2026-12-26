#!/bin/bash
# Installiert neue Patch-Versionen von gymdeck (0.1.0 → 0.1.1), nie neue Minor-Versionen.
# Sichert vorher die Datenbank und kehrt zur alten Version zurück, wenn die neue nicht gesund wird.
# Aufruf durch gymdeck-update.timer oder von Hand: bash /opt/stacks/gymdeck/update.sh
set -euo pipefail

STACK=${GYMDECK_STACK:-/opt/stacks/gymdeck}
WAIT=${GYMDECK_WAIT:-120}
REPO=mrcdlm/gymdeck
FAILED=$STACK/.fehlgeschlagene-versionen

cd "$STACK"
exec 9>.update.lock
flock -n 9 || { echo "Ein anderes Update läuft schon"; exit 0; }

# notify <Priorität> <Text>. Zugangsdaten gehen über stdin, damit sie nicht in der Prozessliste stehen.
notify() {
  echo "$2"
  [ -r update.env ] || return 0
  local token user
  token=$(sed -n 's/^PUSHOVER_TOKEN=//p' update.env)
  user=$(sed -n 's/^PUSHOVER_USER=//p' update.env)
  [ -n "$token" ] && [ -n "$user" ] || return 0
  curl -sS -o /dev/null --max-time 15 --config - https://api.pushover.net/1/messages.json <<CONF || echo "Pushover nicht erreichbar"
form-string = "token=$token"
form-string = "user=$user"
form-string = "title=gymdeck"
form-string = "message=$2"
form-string = "priority=$1"
CONF
}

set_version() { sed -i "s/^GYMDECK_VERSION=.*/GYMDECK_VERSION=$1/" .env; }

# Wartet, bis der Container mit dieser Version läuft und gesund ist.
healthy() {
  local end=$((SECONDS + WAIT)) state
  while :; do
    state=$(docker inspect -f '{{.Config.Image}} {{.State.Health.Status}}' gymdeck 2>/dev/null || true)
    [ "$state" = "ghcr.io/$REPO:$1 healthy" ] && return 0
    [ "$SECONDS" -lt "$end" ] || return 1
    sleep 2
  done
}

current=$(sed -n 's/^GYMDECK_VERSION=//p' .env)
if ! [[ $current =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  notify 1 "Update übersprungen: GYMDECK_VERSION in der .env ist keine genaue Version (X.Y.Z)."
  exit 1
fi

if ! tags=$(
  token=$(curl -fsS --max-time 30 --retry 3 "https://ghcr.io/token?scope=repository:$REPO:pull" | sed -n 's/.*"token":"\([^"]*\)".*/\1/p') || exit 1
  curl -fsS --max-time 30 --retry 3 --config - "https://ghcr.io/v2/$REPO/tags/list?n=1000" <<<"header = \"Authorization: Bearer $token\""
); then
  notify 0 "Update-Prüfung fehlgeschlagen: ghcr.io antwortet nicht."
  exit 1
fi

touch "$FAILED"
minor=${current%.*}
new=$(
  { echo "$current"; grep -oE '"[0-9]+\.[0-9]+\.[0-9]+"' <<<"$tags" | tr -d '"' | grep -E "^${minor//./\\.}\.[0-9]+$" | grep -vxFf "$FAILED" || true; } |
    sort -V | tail -1
)
if [ "$new" = "$current" ]; then
  echo "gymdeck $current ist aktuell"
  exit 0
fi

echo "Update $current → $new"
if ! GYMDECK_VERSION=$new docker compose pull -q; then
  notify 0 "Update auf $new verschoben: Image lässt sich nicht laden. $current läuft weiter."
  exit 1
fi
if ! docker compose exec -T gymdeck /app/gymdeck backup; then
  notify 1 "Update auf $new abgebrochen: Backup fehlgeschlagen. $current wurde nicht verändert."
  exit 1
fi

rollback() {
  trap - ERR INT TERM
  grep -qxF "$new" "$FAILED" || echo "$new" >>"$FAILED"
  set_version "$current"
  if docker compose up -d && healthy "$current"; then
    notify 1 "Update auf $new fehlgeschlagen. $current läuft wieder, $new wird nicht erneut versucht."
  else
    notify 1 "ACHTUNG: Update auf $new fehlgeschlagen und $current startet nicht. Bitte nachsehen."
  fi
  exit 1
}
trap rollback ERR INT TERM

set_version "$new"
docker compose up -d
healthy "$new" || rollback
trap - ERR INT TERM
notify -1 "Aktualisiert: $current → $new"
