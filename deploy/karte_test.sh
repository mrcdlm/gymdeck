#!/bin/bash
# Testet karte.sh mit nachgestelltem docker und curl. Braucht weder Docker noch Netz.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir "$work/bin"

cat >"$work/bin/docker" <<'FAKE'
#!/bin/bash
# run --rm -v <Ordner>:/karte:z <Image> extract|verify …
echo "$*" >>"$WORK/calls"
dir=${4%%:*}
case "$6" in
  extract) echo neu >"$dir/${8#/karte/}"; [[ "$8" != *"${EXTRACT_FAILS:-nie}"* ]] ;;
  verify) [ "${VERIFY_FAILS:-}" != 1 ] ;;
  *) echo "unerwartet: $*" >&2; exit 99 ;;
esac
FAKE
cat >"$work/bin/curl" <<'FAKE'
#!/bin/bash
# Nur die Karte von vorgestern gibt es noch
[[ "${NET_FAILS:-}" != 1 && "$*" == *"/$(date -u -d '-2 days' +%Y%m%d).pmtiles" ]]
FAKE
chmod +x "$work"/bin/*

failures=0
# run <Name> <erwarteter Status> <erwarteter Inhalt der Karten> <Gebiet oder -> [VAR=Wert …]
run() {
  local name=$1 code=$2 want=$3 area=$4 got=0 content
  shift 4
  rm -rf "$work/karte" "$work/calls"
  mkdir "$work/karte"
  touch "$work/calls"
  echo alt | tee "$work/karte/karte.pmtiles" >"$work/karte/gelaende.pmtiles"
  local args=()
  [ "$area" = - ] || args=("$area")
  env PATH="$work/bin:$PATH" WORK="$work" GYMDECK_MAPS="$work/karte" GYMDECK_MAPS_NEED_MB=1 "$@" \
    bash "$here/karte.sh" "${args[@]}" >"$work/out" 2>&1 || got=$?
  content=$(cat "$work/karte/karte.pmtiles" "$work/karte/gelaende.pmtiles" | tr '\n' ' ')
  if [ "$got" = "$code" ] && [ "$content" = "$want $want " ] && ! compgen -G "$work/karte/*.neu" >/dev/null; then
    echo "ok   $name"
  else
    echo "FEHLER $name: Status $got, Inhalt $content"; cat "$work/out"; failures=$((failures + 1))
  fi
}
# calls <Name> <Text, der in den Aufrufen stehen muss>
calls() {
  if grep -qF -- "$2" "$work/calls"; then echo "ok   $1"; else
    echo "FEHLER $1"; cat "$work/calls"; failures=$((failures + 1)); fi
}

run "Lädt beide Dateien" 0 neu -
calls "nimmt die neueste vorhandene Karte" "$(date -u -d '-2 days' +%Y%m%d).pmtiles /karte/karte.pmtiles.neu --bbox=5.86,47.27,15.05,55.06 --maxzoom=14"
calls "Gelände bis Zoom 12" "/karte/gelaende.pmtiles.neu --bbox=5.86,47.27,15.05,55.06 --maxzoom=12"
run "Eigenes Gebiet" 0 neu 10.5,51.7,-10,51.9
calls "übergibt das Gebiet" "--bbox=10.5,51.7,-10,51.9"
run "Falsches Gebiet" 2 alt "10,20"
run "Kein Netz" 1 alt - NET_FAILS=1
run "Zu wenig Platz" 1 alt - GYMDECK_MAPS_NEED_MB=999999999
run "Gelände bricht ab: beide alten bleiben" 1 alt - EXTRACT_FAILS=gelaende
run "Datei beschädigt" 1 alt - VERIFY_FAILS=1

[ "$failures" = 0 ] || { echo "$failures Fehler"; exit 1; }
