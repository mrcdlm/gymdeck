#!/bin/bash
# Testet update.sh mit nachgestelltem docker und curl. Braucht weder Docker noch Netz.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir "$work/bin"

cat >"$work/bin/docker" <<'FAKE'
#!/bin/bash
echo "docker $* [${GYMDECK_VERSION:-}]" >>calls
env_version=$(sed -n 's/^GYMDECK_VERSION=//p' .env)
case "$*" in
  "compose pull -q") [ "${PULL_FAILS:-}" != 1 ] ;;
  "compose exec -T gymdeck /app/gymdeck backup") [ "${BACKUP_FAILS:-}" != 1 ] ;;
  "compose up -d") [ "$env_version" != "${UP_FAILS:-}" ] && echo "$env_version" >running ;;
  inspect*)
    v=$(cat running)
    s=healthy; case " ${UNHEALTHY:-} " in *" $v "*) s=unhealthy ;; esac
    echo "ghcr.io/mrcdlm/gymdeck:$v $s" ;;
  *) echo "unerwartet: $*" >&2; exit 99 ;;
esac
FAKE
cat >"$work/bin/curl" <<'FAKE'
#!/bin/bash
case "$*" in
  *pushover*) cat >>messages; echo --- >>messages; [[ "$*" != *geheim* ]] || echo LECK >>messages ;;
  *ghcr.io/token*) [ "${NET_FAILS:-}" != 1 ] && echo '{"token":"abc"}' ;;
  *tags/list*) echo "{\"name\":\"x\",\"tags\":[$TAGS]}" ;;
esac
FAKE
chmod +x "$work"/bin/*

failures=0
# run <Name> <erwartete Version> <erwarteter Status> <Text in der Meldung oder -> [VAR=Wert …]
run() {
  local name=$1 want=$2 code=$3 text=$4 got=0
  shift 4
  local s="$work/stack"
  if [ "${KEEP:-}" != 1 ]; then
    rm -rf "$s"; mkdir "$s"
    printf '# Kommentar\nGYMDECK_VERSION=%s\nANDERES=bleibt\n' "${START:-0.1.1}" >"$s/.env"
    chmod 600 "$s/.env"
    printf 'PUSHOVER_TOKEN=geheim\nPUSHOVER_USER=geheim2\n' >"$s/update.env"
    echo "${START:-0.1.1}" >"$s/running"
  fi
  rm -f "$s/messages" "$s/calls"
  env PATH="$work/bin:$PATH" GYMDECK_STACK="$s" GYMDECK_WAIT=0 \
    TAGS='"0.1","0.1.0","0.1.1","0.1.9","0.1.10","0.2","0.2.0","10.1.99","main"' "$@" \
    bash "$here/update.sh" >"$s/out" 2>&1 || got=$?
  local version err=""
  version=$(sed -n 's/^GYMDECK_VERSION=//p' "$s/.env")
  [ "$version" = "$want" ] || err+=" Version=$version"
  [ "$got" = "$code" ] || err+=" Status=$got"
  [ "$(cat "$s/running")" = "$want" ] || [ -n "${ANY_RUNNING:-}" ] || err+=" läuft=$(cat "$s/running")"
  [ "$(stat -c %a "$s/.env")" = 600 ] && grep -qx ANDERES=bleibt "$s/.env" || err+=" .env-beschädigt"
  if [ "$text" = - ]; then [ ! -e "$s/messages" ] || err+=" unerwartete-Meldung"
  else grep -q "$text" "$s/messages" 2>/dev/null || err+=" Meldung-fehlt"; fi
  ! grep -q LECK "$s/messages" 2>/dev/null || err+=" Zugangsdaten-in-Argumenten"
  if [ -z "$err" ]; then echo "ok      $name"; else
    echo "FEHLER  $name:$err"; sed 's/^/        /' "$s/out"; failures=$((failures + 1)); fi
}

run "höchster Patch derselben Reihe" 0.1.10 0 "0.1.1 → 0.1.10"
grep -q 'compose pull -q \[0.1.10\]' "$work/stack/calls" || { echo "FEHLER  falsche Version geladen"; failures=$((failures + 1)); }
START=0.1.10 run "schon aktuell" 0.1.10 0 -
START=0.2.0 run "nie abwärts" 0.2.0 0 -
START=0.1.11 run "neuer als im Register" 0.1.11 0 -
run "ungesunder Patch wird zurückgerollt" 0.1.1 1 "0.1.1 läuft wieder" UNHEALTHY=0.1.10
KEEP=1 run "fehlerhafter Patch wird übersprungen, der nächstbeste genommen" 0.1.9 0 "0.1.1 → 0.1.9"
KEEP=1 run "danach Ruhe" 0.1.9 0 -
run "Start schlägt fehl" 0.1.1 1 "0.1.1 läuft wieder" UP_FAILS=0.1.10
run "auch die alte Version startet nicht" 0.1.1 1 "ACHTUNG" UNHEALTHY="0.1.10 0.1.1"
run "Backup schlägt fehl" 0.1.1 1 "Backup fehlgeschlagen" BACKUP_FAILS=1
! grep -q 'up -d' "$work/stack/calls" || { echo "FEHLER  trotz fehlendem Backup gestartet"; failures=$((failures + 1)); }
run "Image fehlt" 0.1.1 1 "verschoben" PULL_FAILS=1
run "Register nicht erreichbar" 0.1.1 1 "ghcr.io" NET_FAILS=1
START=0.1 run "ungenaue Version" 0.1 1 "keine genaue Version"

[ "$failures" = 0 ] || { echo "$failures Fehler"; exit 1; }
