# 3D-Karte für Ausdauer draußen (geplant für 0.10.0)

Stand 28.12.2026: recherchiert, **noch nichts gebaut und noch nicht freigegeben**. Vor dem Bau die offenen Fragen klären.

## Ziel
Läufe und Radfahrten draußen erscheinen als Strecke auf einer Karte mit Gelände in 3D. Kostenlos, ohne fremde Apps und ohne Anfragen
an fremde Server: Standortdaten verraten den Wohnort und sind so zu schützen wie Gesundheitsdaten.

## Offene Fragen
1. **Kartengebiet:** nur die Region oder ganz Deutschland? Größen siehe unten.
2. **Freigabe** für drei Änderungen an verbindlichen Regeln:
   - neue Tabelle für Strecken (Migration, deshalb Minor-Version)
   - neue Abhängigkeit MapLibre GL im Frontend
   - CSP lockern: `img-src` zusätzlich `data:` und `blob:`. Skripte bleiben bei `'self'`, der Worker kommt als eigene Datei

## Woher die Strecken kommen
| Quelle | Ergebnis |
|---|---|
| Export aus Apple Health | **Der Weg der Wahl.** Die ZIP-Datei enthält Strecken als `workout-routes/*.gpx` |
| Kurzbefehl | Unklar, ob er Strecken liefern kann. Am iPhone prüfen |
| Strava API | Raus: seit Juni 2026 nur mit bezahltem Abo |
| Komoot API | Raus: nur für Partner |

Wie bisher soll die ZIP-Datei auf dem Gerät bleiben. Der Browser liest die GPX-Dateien und schickt nur die Strecken der ausgewählten
Einheiten. Format und Zuordnung zur Einheit vorher an einem echten Export prüfen, der aber nie ins Repo kommt.

## Technik
- **Anzeige:** MapLibre GL 6 (BSD-3), etwa 0,4 MB komprimiert. Erst laden, wenn eine Karte geöffnet wird.
- **Karte:** Protomaps (Daten von OpenStreetMap).
- **Gelände:** Mapterhorn (deutsche Quellen unter CC BY 4.0 und dl-de).
- Die Kartendaten liegen auf docker02 und **nicht im Image**. gymdeck liefert sie selbst aus.
- Herkunft der Daten muss auf der Karte stehen, Lizenztexte kommen in `web/public/lizenzen.txt`.

| Gebiet | Karte | Gelände | Zusammen etwa |
|---|---|---|---|
| 100 × 100 km | 117 MB (Zoom 15) | 34 MB | 150 MB |
| Deutschland, gröber | 1,8 GB (Zoom 13) | 317 MB (Zoom 11) | 2,1 GB |
| Deutschland, feiner | 3,5 GB (Zoom 14) | 1,3 GB (Zoom 12) | 4,8 GB |

## Beim Bau beachten
- Strecken haben `user_id`, fremde IDs ergeben 404. Koordinaten nie ins Log.
- Export und Import müssen Strecken mitnehmen, sonst ist der Export kein vollständiges Backup.
- Größenlimits prüfen (1 MB je Anfrage, 16 MB beim Import) und lange Strecken ausdünnen.
- Ohne Kartendaten oder ohne WebGL bleibt die Ausdauer-Ansicht nutzbar, es gibt keine leere Karte.
- Zum Testen nur erfundene Strecken, keine echten.
- Versionen, Größen und Lizenzen vor dem Bau noch einmal prüfen.

## Quellen
[MapLibre GL JS](https://maplibre.org/maplibre-gl-js/docs/), [Protomaps](https://docs.protomaps.com/), [Mapterhorn](https://mapterhorn.com/)
