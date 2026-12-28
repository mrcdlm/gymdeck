# Strecken und 3D-Karte (ab 0.10.0)

Die Karte zeigt, wo man draußen gelaufen oder Rad gefahren ist, mit Gelände in 3D. Mehr nicht: keine Suche, keine Planung, keine Navigation.

Es gibt **keine Anfragen an fremde Server.** Standortdaten verraten den Wohnort und sind so geschützt wie Gesundheitsdaten.

## In der App
- `/karte` zeigt alle Strecken, `/karte/<ID>` eine einzelne. Beides ist über Ausdauer erreichbar.
- Ohne Kartendaten oder ohne WebGL erscheint nur der Umriss der Strecke. gymdeck läuft also auch ohne den Download unten.
- Die Karte braucht eine Verbindung zu gymdeck, offline gibt es sie nicht.

## Woher die Strecken kommen
Nur aus dem **Export von Apple Health** (`workout-routes/*.gpx` in der ZIP-Datei), siehe [datenquellen.md](datenquellen.md).
Der Kurzbefehl liefert keine Strecken. Strava (nur mit Abo) und Komoot (nur für Partner) scheiden aus.

Die GPX-Dateien liest der Browser. Er lässt Punkte weg, die weniger als 3 m von der Linie abweichen, und schickt nur die Linie: ohne Uhrzeiten,
Höhen und Geschwindigkeit. Lücken bleiben Lücken, eine Strecke kann aus mehreren Linien bestehen.

Gebaut nach veröffentlichten Beispielen, seit 28.12.2026 mit einem echten Export im Einsatz.

## Speicherung
- Tabelle `cardio_route`: höchstens eine Strecke je Einheit, mit `user_id`. Löscht man die Einheit, ist auch die Strecke weg.
- Format: Liste von Texten im *Encoded Polyline Format* mit 5 Nachkommastellen (etwa 1 m), Breite zuerst.
  Höchstens 1.000 Linien und 20.000 Punkte.
- `GET /api/routes` und `GET /api/routes/{id}` liefern nur eigene Strecken, sonst 404.
- Export und Import nehmen Strecken mit (Feld `route`).
- Koordinaten kommen nie ins Log.

## Kartendaten
Sie liegen auf docker02 unter `/srv/gymdeck-karte`, nicht im Image. [karte.sh](../deploy/karte.sh) lädt sie, Einrichtung siehe [betrieb.md](betrieb.md).

| Datei | Inhalt | Quelle | Deutschland |
|---|---|---|---|
| `karte.pmtiles` | Straßen, Wege, Wald, Wasser, Orte bis Zoom 14 | [Protomaps](https://docs.protomaps.com/) aus OpenStreetMap (ODbL) | 3,5 GB |
| `gelaende.pmtiles` | Höhen bis Zoom 12 | [Mapterhorn](https://mapterhorn.com/), amtliche Quellen | 1,3 GB |

- gymdeck liefert die Dateien selbst aus, nur nach Anmeldung und nur stückweise (`Range`, ein Bereich mit Anfang und Ende, höchstens 16 MB). Wer mitliest, sieht Bytebereiche statt Koordinaten.
  Mit Kenntnis der Datei ließe sich daraus aber die Gegend ableiten. Erfolgreiche Zugriffe stehen deshalb nicht im normalen Log.
- Wird eine Datei während der Anzeige ersetzt, merkt die App das am `ETag`.
- Die Herkunft steht auf der Karte, alle Quellen und Lizenzen in `web/public/lizenzen.txt`.

## Entscheidungen
- **MapLibre GL 6** (BSD-3) zeichnet die Karte. Es lädt erst, wenn man eine Karte öffnet (zusammen etwa 0,4 MB komprimiert), und liegt nicht im Offline-Speicher.
- **Die CSP blieb unverändert.** Die geplante Lockerung für `data:` und `blob:` war nicht nötig: Der Worker ist eine eigene Datei, das Stylesheet
  von MapLibre wird nicht eingebunden, die wenigen nötigen Regeln stehen in `RouteMap.svelte`.
- **PMTiles liest eigener Code** (`pmtiles.ts`) statt einer weiteren Abhängigkeit.
- **Beschriftung** zeichnet MapLibre mit der Schrift Bricolage Grotesque, die schon im Image liegt. Eigene Schriftkacheln sind nicht nötig.

## Testen
Die Tests erzeugen erfundene Kartendaten (`e2e/karte.ts`) und erfundene Strecken. **Nie echte Strecken verwenden**, auch nicht lokal.
Für einen Blick auf das Aussehen einen kleinen Ausschnitt ohne Bezug zum Wohnort laden und in `/e2e`:
`KARTE=<Ordner mit beiden Dateien> BILDER=1 npx playwright test route`
