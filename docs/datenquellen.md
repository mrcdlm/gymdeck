# Datenquellen, Import und Export

## Überblick

| Quelle | Weg | Phase |
|---|---|---|
| Von Hand | Web-App | 2 und 4 |
| Alte Daten seit 08.12.2026 | Import (JSON oder CSV) | 3 |
| Apple Health | App „Health Auto Export“ schickt an gymdeck | 4 |
| Garmin über Apple Health | Garmin Connect schreibt in Apple Health, weiter wie oben | 4, ohne eigenen Code |
| Garmin direkt | gymdeck ruft die Garmin Personal API ab | 6 |

## Gemeinsames Modell
Alle Quellen schreiben in dieselben Tabellen. Eine neue Quelle ist nur ein weiterer Übersetzer in `/internal/ingest`.

- **Ausdauer:** Art (Laufen, Laufband, Rad, Schwimmen, sonstige), Beginn, Dauer, Strecke, Ø Puls, max. Puls. Tempo wird berechnet.
- **Körpergewicht:** ein Wert pro Tag und Quelle. Von Hand eingetragene Werte haben Vorrang.
- **Tageswerte:** Ruhepuls, HRV, Schlaf (gesamt und Phasen).
- **Rohdaten:** Jede Lieferung bleibt komprimiert gespeichert. Ist ein Übersetzer fehlerhaft, lässt sich alles neu einlesen.

**Regel gegen Dubletten**
1. Gleiche Quelle und gleiche `source_id`: vorhandenen Eintrag aktualisieren.
2. Verschiedene Quellen, gleiche Art und mindestens 50 % zeitliche Überschneidung: ein Workout. Angezeigt wird nach Vorrang
   von Hand → Garmin → Apple Health, der andere Eintrag bleibt verknüpft erhalten.
3. Krafttraining der Uhr, das sich mit einem gymdeck-Training überschneidet, ergänzt dort Puls und Dauer und erscheint nicht
   zusätzlich als Ausdauer.

## Apple Health über „Health Auto Export“
iOS gibt Gesundheitsdaten nur an Apps auf dem iPhone, nicht an Webseiten. Deshalb braucht es eine App, die sie weiterschickt.

**Endpunkt:** `POST /api/ingest/health-auto-export` mit `Authorization: Bearer <Token>`. Das Token erzeugst du in gymdeck unter
Einstellungen, es wird einmal angezeigt.

**In der App einrichten:** zwei Automationen vom Typ *REST API*, eine für Workouts und eine für Gesundheitswerte.

| Einstellung | Wert |
|---|---|
| URL | `https://gymdeck.netvrkit.de/api/ingest/health-auto-export` |
| HTTP Header | `Authorization` = `Bearer <Token>` |
| Format | JSON, Export Version 2 |
| Zeitraum | Since Last Sync |
| Batch Requests | an |
| Gesundheitswerte | Ruhepuls, HRV, Schlaf, Gewicht |

**Format laut Doku** (vor der Umsetzung mit einem echten Export abgleichen):
- Workouts: Pflichtfelder `id`, `name`, `start`, `end`, `duration` (Sekunden). Optional z. B. `distance` und `avgHeartRate`
  als `{qty, units}`, dazu `heartRate.avg`. Alles Optionale darf fehlen.
- Werte: `metrics[]` mit `name`, `units`, `data[]`. Schlaf heißt `sleep_analysis` und kommt in Stunden.
- Datum: `yyyy-MM-dd HH:mm:ss Z`.
- **Einheiten immer aus `units` lesen**, Strecken kommen je nach Einstellung in Kilometern, Meilen oder Yards.
- Die Schreibweise der Namen für Ruhepuls, HRV und Gewicht steht nicht auf der geprüften Doku-Seite. Unbekannte Namen
  speichern und anzeigen, nicht verwerfen.

**Grenzen**
- iOS bestimmt, wann die App im Hintergrund läuft. Das Intervall ist ein Wunsch, keine Zusage.
- Bei gesperrtem iPhone sind Gesundheitsdaten nicht lesbar. Hintergrundaktualisierung muss an, Stromsparmodus aus sein.
- Hintergrund-Automationen brauchen laut Drittquelle die kostenpflichtige Version. Preis vor dem Kauf im App Store prüfen.
- Ein Größenlimit im NetBird Proxy ist nicht dokumentiert. Mit einem großen Export testen, sonst kleinere Zeiträume senden.
- gymdeck zeigt je Quelle „zuletzt empfangen“, damit ein Ausfall auffällt.

## Garmin

**Weg 1, sofort und ohne Code:** In Garmin Connect auf dem iPhone die Weitergabe an Apple Health einschalten. Laut mehreren
Drittquellen kommen Workouts, Puls und Schlaf an, **HRV nicht**. Beim Ruhepuls widersprechen sich die Quellen.

**Weg 2, später direkt:** Seit Oktober 2026 gibt es die offizielle **Garmin Personal API** für die eigenen Daten.
- Schlüssel selbst erstellen in Garmin Connect (Web), gültig 30, 90, 180 Tage oder ein Jahr. Garmin erinnert etwa eine Woche vorher.
- gymdeck tauscht ihn gegen ein Zugriffstoken (höchstens 24 h gültig) und fragt regelmäßig ab. Nur lesend.
- Abfragelimits sind nicht veröffentlicht: selten abfragen und Ablehnungen mit wachsender Pause behandeln.
- Nur für private Nutzung. Ob mehrere gymdeck-Benutzer mit je eigenem Schlüssel erlaubt sind, regelt die FAQ nicht eindeutig.
  Vor Phase 6 klären.
- **Keine inoffiziellen Bibliotheken**, die sich mit dem Garmin-Passwort anmelden. Sie sind 2026 wiederholt ausgefallen.

**Was dafür schon vorbereitet wird:** gemeinsame Tabellen, `source = garmin`, Dubletten-Regel, verschlüsselte Ablage von
Schlüsseln. Der Abruf selbst entsteht erst, wenn eine Uhr zum Testen da ist.

## Import und Export
Export und Import nutzen dasselbe Format. Damit ist der Export zugleich ein lesbares Backup.

**Ablauf:** Datei wählen → Vorschau (neu, geändert, schon vorhanden, Fehler mit Zeile) → bestätigen. Alles oder nichts in einer
Transaktion. Unbekannte Übungen ordnet man in der Vorschau zu oder legt sie an.

**Mehrfach importieren ist sicher:** Einträge werden über `id` erkannt. Fehlt sie, dient ein Fingerabdruck aus Datum, Einheit und
laufender Nummer am Tag, bei Ausdauer aus Datum, Art und laufender Nummer. Beim Körpergewicht zählt das Datum.

### JSON
Im Austauschformat stehen lesbare Einheiten (kg, km, Minuten), gespeichert wird in Gramm, Metern und Sekunden.
`date` ist Pflicht, `start` und `duration_min` sind optional.

```json
{
  "format": "gymdeck",
  "version": 1,
  "workouts": [
    {
      "date": "2026-01-05",
      "program_day": "Plan A",
      "note": "Beispielwerte",
      "exercises": [
        {
          "name": "Beinpresse",
          "sets": [
            { "kg": 50, "reps": 12 },
            { "kg": 50, "reps": 10 },
            { "kg": 20, "reps": 15, "warmup": true }
          ]
        }
      ]
    }
  ],
  "cardio": [
    { "date": "2026-01-06", "type": "run", "duration_min": 30, "distance_km": 5.0, "avg_hr": 140 }
  ],
  "body_weight": [
    { "date": "2026-01-05", "kg": 80.5 }
  ]
}
```

Der Export enthält zusätzlich Übungen (`exercises`) und Programme (`programs`), dazu je Eintrag die `id` und je Übung die Vorgabe von
damals (`target`). Am einfachsten sieht man das vollständige Format an einem eigenen Export.

- Zeiten: `start` als Zeitpunkt oder nur `"18:30"`, das Ende als `end` oder `duration_min`. Übungen auf Zeit haben `seconds` statt `reps`.
- Fehlt `target`, kommt die Vorgabe aus der gleichnamigen Einheit des aktiven Programms, sonst aus den Sätzen selbst.
- Tippfehler in Feldnamen, IDs doppelt, Datum in der Zukunft usw. sind Fehler. Mit einem Fehler wird nichts übernommen.
- `cardio`: `type` ist `run`, `treadmill`, `bike`, `swim` oder `other`. Dauer oder Strecke ist Pflicht, `start`, `avg_hr`, `max_hr` und `note` nicht.
- `body_weight`: höchstens ein Wert je Tag. Er ersetzt den von Hand eingetragenen nur, wenn man ihn in der Vorschau auswählt.

**Was die Vorschau vorauswählt:** nur eindeutig Neues. Gibt es an dem Tag schon ein anderes Training oder eine Einheit derselben Art, weicht der Stand ab oder wurde
der Eintrag in gymdeck gelöscht, entscheidet man selbst. Vorhandene Übungen und Programme ändert ein Import nie.
Eine Datei darf 16 MB groß sein, das reicht für mehr als 20 Jahre Training.

### CSV
Je Datenart eine Datei, UTF-8. Trennzeichen Komma oder Semikolon, Dezimalkomma und -punkt werden erkannt.

| Datei | Spalten |
|---|---|
| `workouts.csv` | `date,program_day,exercise,set,kg,reps,seconds,warmup,note` (Pflicht: `date`, `exercise` und `reps` oder `seconds`) |
| `cardio.csv` | `date,type,duration_min,distance_km,avg_hr,max_hr,note` (Pflicht: `date`, `type` und Dauer oder Strecke) |
| `body_weight.csv` | `date,kg` |

Welche Art es ist, erkennt gymdeck an der Kopfzeile. In `workouts.csv` sind Zeilen mit gleichem Datum und gleicher Einheit ein Training.
In `cardio.csv` geht `type` auch auf Deutsch (Laufen, Laufband, Rad, Schwimmen, Sonstige) und die Dauer auch als `32:30` oder `1:05:00`.
CSV kennt keine IDs und keine Vorgaben, zum Sichern und Wiederherstellen ist JSON da. Der Export passt für ein deutsches Excel
(Semikolon, Dezimalkomma). Text, der mit `=`, `+`, `-` oder `@` beginnt, bekommt ein `'` davor, damit Excel ihn nicht als Formel ausführt.

### Umzug der alten Daten (erledigt am 27.12.2026)
Die Daten seit dem 08.12.2026 kamen aus einer ausfüllbaren PDF und einem Screenshot der Waage-App. Sie wurden einmalig in das JSON-Format
übertragen und über die Vorschau importiert. gymdeck selbst liest keine PDFs. Falls so etwas noch einmal nötig ist:
- Zuerst im eigenen Konto die Startvorlage übernehmen. Sonst gelten alle Übungen als unbekannt und würden ohne Muskelgruppen angelegt.
- Nicht mit dem Konto für die Verwaltung importieren, jedes Konto hat eigene Daten.
- Den Aufbau der Datei vorher mit erfundenen Werten testen.

**PDF und JSON mit echten Werten kommen nie ins Repo.**

## Quellen
- [Health Auto Export: REST API](https://help.healthyapps.dev/en/health-auto-export/automations/rest-api/),
  [Workouts](https://help.healthyapps.dev/en/health-auto-export/export-format/workouts/),
  [Gesundheitswerte](https://help.healthyapps.dev/en/health-auto-export/export-format/health-metrics/)
- [Garmin Personal API FAQ](https://developer.garmin.com/gc-developer-program/personal/personal-faq/)
