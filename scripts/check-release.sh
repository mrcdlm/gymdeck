#!/bin/bash
# Prüft, ob ein Tag veröffentlicht werden darf:  check-release.sh v0.1.2 [Commit]
# Patches dürfen keine Migrationen ändern, sonst kann docker02 nicht sicher zurückrollen.
# Verglichen wird mit X.Y.0, damit auch ein abgelehnter Patch-Tag dazwischen nichts durchrutschen lässt.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
tag=${1:?Aufruf: check-release.sh vX.Y.Z [Commit]}
commit=${2:-$tag}

num='(0|[1-9][0-9]*)'
if ! [[ $tag =~ ^v$num\.$num\.$num$ ]]; then
  echo "Ungültiger Tag $tag, erwartet vX.Y.Z" >&2
  exit 1
fi
base=v${BASH_REMATCH[1]}.${BASH_REMATCH[2]}.0
[ "$tag" != "$base" ] || exit 0

if ! git rev-parse -q --verify "refs/tags/$base" >/dev/null; then
  echo "$tag geht erst, wenn es $base gibt" >&2
  exit 1
fi
if ! git diff --quiet "$base" "$commit" -- internal/store/migrations; then
  echo "$tag ändert die Datenbank gegenüber $base. Das geht nur in einer neuen Minor-Version." >&2
  exit 1
fi
echo "$tag ist in Ordnung (gleiche Datenbank wie $base)"
