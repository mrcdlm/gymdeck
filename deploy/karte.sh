#!/bin/bash
# Lädt die Kartendaten für die Strecken: Karte (OpenStreetMap über Protomaps) und Gelände (Mapterhorn).
# Als root auf docker02:  bash /opt/stacks/gymdeck/karte.sh [West,Süd,Ost,Nord]
# Ohne Angabe ganz Deutschland, etwa 4,8 GB. Ein zweiter Aufruf bringt die Karte auf den neuesten Stand.
# gymdeck muss dafür nicht neu starten. Die alten Dateien bleiben, bis die neuen vollständig sind.
set -euo pipefail

AREA=${1:-5.86,47.27,15.05,55.06}
DIR=${GYMDECK_MAPS:-/srv/gymdeck-karte}
NEED_MB=${GYMDECK_MAPS_NEED_MB:-6000}
# v1.31.2, https://github.com/protomaps/go-pmtiles
IMAGE=protomaps/go-pmtiles@sha256:06574f01f55a78f78f887bc7ebf729a5c093c0d6e17d9876300cfcb0758b59d3

num='-?[0-9]+(\.[0-9]+)?'
[[ $AREA =~ ^$num,$num,$num,$num$ ]] || { echo "Das Gebiet muss wie 5.86,47.27,15.05,55.06 aussehen (West,Süd,Ost,Nord)" >&2; exit 2; }

mkdir -p "$DIR"
chmod 755 "$DIR"
exec 9>"$DIR/.lock"
flock -n 9 || { echo "Es läuft schon ein Download" >&2; exit 1; }
trap 'rm -f "$DIR"/*.neu' EXIT
rm -f "$DIR"/*.neu

free=$(df -Pm "$DIR" | awk 'NR == 2 { print $4 }')
[ "$free" -ge "$NEED_MB" ] || { echo "Zu wenig Platz unter $DIR: $free MB frei, nötig sind $NEED_MB MB" >&2; exit 1; }

# Protomaps baut die Karte täglich neu und hebt sie etwa eine Woche auf.
build=
for days in 0 1 2 3 4 5 6; do
  url=https://build.protomaps.com/$(date -u -d "-$days days" +%Y%m%d).pmtiles
  if curl -sfI -o /dev/null --max-time 20 "$url"; then build=$url; break; fi
done
[ -n "$build" ] || { echo "Keine aktuelle Karte gefunden, ist build.protomaps.com erreichbar?" >&2; exit 1; }

# extract <Quelle> <Datei> <höchste Zoomstufe>
extract() {
  echo "Lade $2 aus $1"
  docker run --rm -v "$DIR:/karte:z" "$IMAGE" extract "$1" "/karte/$2.neu" --bbox="$AREA" --maxzoom="$3"
  docker run --rm -v "$DIR:/karte:z" "$IMAGE" verify "/karte/$2.neu"
  chmod 644 "$DIR/$2.neu"
}
extract "$build" karte.pmtiles 14
extract https://download.mapterhorn.com/planet.pmtiles gelaende.pmtiles 12
for name in karte gelaende; do mv "$DIR/$name.pmtiles.neu" "$DIR/$name.pmtiles"; done
echo "Fertig:"
ls -lh "$DIR"/*.pmtiles
