# Datenquellen, Import und Export

## Überblick

| Quelle | Weg | Phase |
|---|---|---|
| Von Hand | Web-App | 2 und 4 |
| Alte Daten seit 08.12.2026 | Import (JSON oder CSV) | 3 |
| Apple Health | Export aus der App Health, später dazu ein Kurzbefehl | 4 |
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

## Apple Health
iOS gibt Gesundheitsdaten nur an Apps auf dem iPhone, nicht an Webseiten. **Es sollen keine Kosten entstehen und keine fremden Apps
nötig sein.** Deshalb gibt es zwei Wege nur mit dem, was iOS mitbringt. „Health Auto Export“ ist raus, automatisches Senden kostet dort Geld.

### Weg 1: Export aus der App Health (gebaut)
Health → Profilbild → „Alle Gesundheitsdaten exportieren“ → in Dateien sichern → in gymdeck unter Einstellungen → Export und Import wählen.

- **Die ZIP-Datei bleibt auf dem Gerät.** Der Browser liest sie stückweise (`zip.ts`, `health.ts`) und schickt nur Ausdauer-Workouts im
  Austauschformat an die übliche Vorschau. Gewicht, Puls-Einzelwerte, Schlaf usw. verlassen das Gerät nie. So ist es gewünscht.
- Vorausgewählt sind die letzten drei Monate, das Datum lässt sich ändern.
- **Kennung:** Der Export enthält keine IDs. `source_id` ist deshalb Beginn in UTC plus Art, z. B. `2026-01-05T17:30:00Z/Running`.
  Art und Notiz gehören nach dem ersten Import dem Benutzer, ein weiterer Import ändert sie nicht.
- **Nicht übernommen, aber gezählt und angezeigt:** Krafttraining (steht in gymdeck), Yoga und Ähnliches, unter einer Minute, Unlesbares
  und dieselbe Einheit aus einer zweiten App (es bleibt die mit Puls).
- Laufen in Räumen (`HKIndoorWorkout`) ist Laufband. Was keine eigene Art hat, ist „Sonstige“ mit dem Namen als Notiz.

**Format:** Apple dokumentiert es nicht. Geprüft an fremden Parsern und Beispielen, noch nicht an einem echten Export.
- Der Name hängt von der Sprache ab (`export.xml`, `Export.xml`, `导出.xml`). Genommen wird die größte XML-Datei außer `*_cda.xml`.
- Der Kopf (DTD) ist seit iOS 16 fehlerhaft, strenge XML-Parser brechen ab. Entpackt sind 200 MB bis über 1 GB üblich.
- Puls und Strecke stehen in `WorkoutStatistics` (`average`, `maximum`, `sum`, `unit`), in alten Exporten die Strecke in `totalDistance`.

### Weg 2: Kurzbefehl (geplant)
Apples App Kurzbefehle kann beim Start und Ende eines Workouts der Apple Watch von selbst laufen. Workouts selbst liest sie laut mehreren
Berichten nicht, wohl aber einzelne Messwerte (Puls, Strecke). Auch hier geht es nur um Ausdauer. gymdeck setzt daraus die Einheit zusammen.

- Eigener Endpunkt mit Token je Benutzer, das nur Daten anliefern darf. Braucht eine Migration.
- Bei gesperrtem iPhone sind Gesundheitsdaten nicht lesbar. Der Kurzbefehl schickt daher immer die letzten Tage, gymdeck übernimmt nur Neues.
- Beginn und Ende sind nur ungefähr. Einträge aus Weg 1 und 2 finden über die Überschneidung zusammen.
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
laufender Nummer am Tag, bei Ausdauer aus Datum, Art und laufender Nummer. Einheiten von einem Gerät haben stattdessen `source` und `source_id`. Beim Körpergewicht zählt das Datum.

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

**Was die Vorschau vorauswählt:** nur eindeutig Neues. Gibt es an dem Tag schon ein anderes Training oder eine Einheit derselben Art (mit Uhrzeiten: mindestens zur Hälfte überschnitten), weicht der Stand ab oder wurde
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
- Export aus Apple Health: [Beispiel mit Puls und Strecke](https://stanislas.blog/2025/02/training-vitals-correlation-apple-health-python/),
  [Dateinamen je Sprache](https://github.com/EnriqueNeyra/syntropy-health/issues/96),
  [fehlerhafter Kopf seit iOS 16](https://www.healthexport.dev/blog/fix-apple-health-export-xml-parse-errors-complete-guide)
- Kurzbefehle: [keine Workouts lesbar, Automation bei Start und Ende](https://github.com/victortrinh/hybrid-workout/pull/36)
- [Garmin Personal API FAQ](https://developer.garmin.com/gc-developer-program/personal/personal-faq/)
