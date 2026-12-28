# CLAUDE.md – Projekt „gymdeck“

Selbst gehostete Trainings-Web-App: Training am iPhone eintragen, Ziele automatisch vorschlagen, Fortschritt,
Ausdauer und Körpergewicht im Blick behalten. **Ein einziger Docker-Container** auf docker02 (openSUSE MicroOS),
öffentlich unter `https://gymdeck.netvrkit.de` über den NetBird Reverse Proxy.

Weitere Dokumente (bei Bedarf lesen):
- [docs/betrieb.md](docs/betrieb.md): Hosting, Updates, Backup, Mirror, Pocket ID
- [docs/post-quanten.md](docs/post-quanten.md): was heute wirklich post-quanten-geschützt ist
- [docs/datenquellen.md](docs/datenquellen.md): Apple Health, Garmin, Import und Export
- [docs/karte.md](docs/karte.md): Strecken und 3D-Karte, Kartendaten, Entscheidungen dazu
- [docs/design/](docs/design/): erste Design-Vorlage, veraltet, es gilt „Design“ unten

## Stand (28.12.2026)
**v0.11.0** (Crosstrainer, Ergometer, Rudern, Treppe/Stepper, Gehen und Wandern als eigene Ausdauer-Arten; neuer Look „Farbkacheln“; mit Migration) ist die neueste Version.
Auf docker02 läuft v0.10.1 samt Kartendaten, das Update auf v0.11.0 steht aus. Von 0.10.0 gibt es kein Image, dort lief ein Browser-Test ins Zeitlimit.

| Phase | Stand | Offen |
|---|---|---|
| 0 Grundgerüst | läuft auf docker02 | Test der nächtlichen Patches samt Rollback, auf später verschoben |
| 1 Login | gebaut, Sicherheits-Review gemacht | Pocket ID einrichten und den Login damit am iPhone testen |
| 2 Training | fertig | – |
| 3 Import/Export | fertig, alte Daten übernommen | – |
| 4 Gesundheitsdaten | Ausdauer (`/ausdauer`) und Körpergewicht (`/koerper`) von Hand (0.4.0); Ausdauer aus Apple Health per Export-Datei und per Kurzbefehl über eine Schnittstelle (0.7.0); Strecken und 3D-Karte (`/karte`, 0.10.0) | Kurzbefehl am echten iPhone testen |
| 5 Auswertung | Übersicht, Kalender, Gewichtsverlauf (0.5.0); 1RM, Volumen, Heatmap, Trendlinie (0.6.0) | – |
| 6 Garmin | – | wartet auf eine Garmin-Uhr |

**Geplante Reihenfolge:**
1. **Öffentliche Freigabe:** vorher den Test der nächtlichen Patches nachholen, denn dann müssen Sicherheitsupdates von selbst kommen.
   Das Sicherheits-Review für alles seit Phase 2 ist gemacht (28.12.2026, Korrekturen in 0.11.0). Bis zur Freigabe ist gymdeck nur im Heimnetz erreichbar.
2. **Am echten iPhone testen:** 0.8.0 bis 0.11.0, dazu Apple Health (Rest von Phase 4). Nur Ausdauer, keine kostenpflichtigen und keine fremden Apps, siehe docs/datenquellen.md.

**Ideen, nicht beschlossen:** Meilensteine, weibliche Muskel-Figur.

## Ziele
1. Eintragen im Gym mit **einer Hand am iPhone**, auch ohne Empfang.
2. gymdeck schlägt Gewicht und Wiederholungen fürs nächste Mal vor.
3. Fortschritt ab dem ersten Training (08.12.2026) lückenlos sichtbar, auch nach dem Import alter Daten.
4. Pläne sind im Web-UI frei anpassbar.
5. Gesundheitsdaten kommen möglichst von selbst herein.
6. Sicherheitsupdates sind mit wenig Aufwand eingespielt.

**Bewusst nicht:** Kalorien- oder Ernährungstracking, offene Registrierung, Mailversand, Mehrsprachigkeit (nur Deutsch).

## Tech-Stack (verbindlich)
| Teil | Wahl |
|---|---|
| Backend | Go 1.27 (`toolchain`-Zeile auf neuestem Patch), `net/http` mit eingebautem Router |
| Datenbank | SQLite im WAL-Modus, `modernc.org/sqlite` (ohne CGO), `/data/gymdeck.db`, Migrationen beim Start |
| Login | Argon2id (`golang.org/x/crypto`), optional OIDC mit `coreos/go-oidc/v3` und `golang.org/x/oauth2` |
| Frontend | Svelte 5, TypeScript, Vite; statischer Build per `go:embed` im Go-Programm |
| Offline | Service Worker und IndexedDB |
| Diagramme | eigene SVG-Komponenten, keine Diagramm-Bibliothek |
| Karte | MapLibre GL 6, erst beim Öffnen geladen; Kartendaten als PMTiles auf docker02, nicht im Image |
| Tests | `go test`, Vitest, Playwright (WebKit, iPhone-Format) |
| Image | Multi-Stage, `distroless/static`, UID/GID 10001, nur amd64 |

Neue Abhängigkeiten nur mit gutem Grund: Jede ist Angriffsfläche und Update-Arbeit. Vorher kurz begründen.

## Verzeichnisstruktur
```
/cmd/gymdeck          main.go; Unterbefehle: serve, healthcheck, backup, reset-password
/internal/config      Umgebungsvariablen
/internal/store       SQLite, Migrationen, Abfragen
/internal/auth        Passwort, TOTP, Sitzungen, OIDC, API-Tokens
/internal/training    Fachregeln: Progression, 1RM, Volumen, Heatmap (reine Funktionen ohne DB)
/internal/ingest      Schnittstelle für Quellen, die von selbst senden (reine Funktionen ohne DB)
/internal/transfer    Import und Export
/internal/api         HTTP-Handler, Middleware
/internal/fakeidp     nachgebauter OIDC-Anbieter, nur für Tests
/web                  Svelte-Frontend
/e2e                  Playwright
/deploy               docker-compose.yml, .env.example, Update-Skript mit systemd-Timer, karte.sh (Kartendaten laden)
/scripts              patch.sh, audit.sh (bekannte Lücken), check-release.sh (darf der Tag raus?)
```

## Begriffe (UI → Code)
| UI | Code | Bedeutung |
|---|---|---|
| Programm | `program` | Trainingsplan, z. B. „Ganzkörper“ |
| Einheit | `program_day` | Vorlage für einen Trainingstag, z. B. „Plan A“ |
| Training | `workout` | tatsächlich absolviert, mit Datum |
| Übung | `exercise` | z. B. „Beinpresse“ |
| Satz | `set` | kg × Wdh |

## Trainingspläne
- Beliebig viele Programme mit beliebig vielen Einheiten und freien Namen; eines ist aktiv.
- Reihenfolge je Programm: im Wechsel (nächste Einheit nach der zuletzt trainierten), feste Wochentage oder frei.
  Man darf immer eine andere Einheit wählen.
- Je Übung in einer Einheit: Zahl der Sätze, Wiederholungsbereich, Pause (Standard 2 min), Supersatz-Gruppe, Notiz.
- Je Übung allgemein: Satzart (Gewicht × Wdh, Körpergewicht mit optionalem Zusatzgewicht, Zeit), Gewichtsstufe, Muskelgruppen
  und **Einstellungen**: bis zu 12 Paare aus frei gewähltem Namen und Wert („Sitzhöhe 4“). Es gibt bewusst keine festen Felder, damit sie
  für jedes Gerät und jedes Studio passen. Sie gehören zur Übung und gelten in jedem Plan. Beim Training stehen sie groß über den Sätzen.
- Bearbeiten am iPhone: hinzufügen, sortieren, kopieren, tauschen, entfernen. Im laufenden Training zusätzlich „nur heute“.
- **Im Code gibt es kein „A“ oder „B“.** Der Plan unten ist nur die Startvorlage für neue Benutzer.
- Änderungen gelten ab dann. Absolvierte Trainings speichern die damaligen Vorgaben selbst und ändern sich nie.
- Übungen mit Historie werden archiviert, nicht gelöscht.

### Startvorlage „Ganzkörper“ (im Wechsel, Gym80-Geräte)
| Plan A | Vorgabe | Muskelgruppen |
|---|---|---|
| Beinpresse | 3 × 8–12 | Oberschenkel vorne, Gesäß |
| Brustpresse | 3 × 8–12 | Brust |
| Latzug | 3 × 8–12 | Rücken |
| Beinbeuger | 3 × 10–15 | Oberschenkel hinten |
| Schulterpresse | 2 × 8–12 | Schultern |
| Bauchmaschine/Crunch | 2 × 10–15 | Bauch |

| Plan B | Vorgabe | Muskelgruppen |
|---|---|---|
| Beinpresse Füße tief (alternativ Hackenschmidt) | 3 × 8–12 | Oberschenkel vorne, Gesäß |
| Rudern sitzend | 3 × 8–12 | Rücken |
| Schrägbankdrücken Maschine | 3 × 8–12 | Brust |
| Beinstrecker | 2 × 12–15 | Oberschenkel vorne |
| Rückenstrecker | 2 × 10–15 | unterer Rücken |
| Bizepsmaschine (Supersatz) | 2 × 10–15 | Bizeps |
| Trizepsmaschine (Supersatz) | 2 × 10–15 | Trizeps |

Weitere Muskelgruppen: Waden, Unterarme. „Beinpresse“, „Beinpresse Füße tief“ und „Hackenschmidt“ sind drei
getrennte Übungen mit eigenem Verlauf.

## Fachregeln
Alle Regeln liegen in `/internal/training` und haben Tests. Aufwärmsätze sind markiert und zählen nirgends mit.

**Nur Sätze werden gespeichert, Auswertungen immer berechnet.** 1RM, Volumen, Heatmap und Trends stehen nie in der
Datenbank. Dadurch erscheinen importierte Trainings automatisch in allen Verläufen.

- **Geschätztes 1RM (Epley):** `kg × (1 + Wdh/30)`, bei 1 Wdh das Gewicht selbst. Je Training zählt der beste Satz der Übung.
  Bei Körpergewicht zählt stattdessen das größte Zusatzgewicht, ohne Zusatzgewicht die meisten Wiederholungen, bei Zeit der längste Satz.
- **Volumen:** Summe `kg × Wdh`, pro Training und pro Woche (Mo–So). Bei Körpergewicht zählt nur das Zusatzgewicht,
  Übungen auf Zeit zählen nicht.
- **Heatmap:** letzte 28 Tage. Jeder Satz zählt für **jede** zugeordnete Muskelgruppe voll.
  Stufen: 0 = untrainiert, 1–7, 8–15, ab 16.
- **Doppelte Progression:** Grundlage ist das letzte Training mit dieser Übung, egal in welcher Einheit.
  1. Alle geplanten Sätze an der Obergrenze: Gewicht um eine Stufe erhöhen, Ziel ist wieder der ganze Bereich.
  2. Sonst gleiches Gewicht, Ziel pro Satz „letztes Mal + 1“, höchstens die Obergrenze.
  3. Weniger Sätze als geplant gelten als nicht geschafft. Bei gemischten Gewichten zählt das niedrigste.
  4. Ohne Historie: nur der Bereich, markiert als „neu“.
  5. **Stillstand:** Waren die letzten drei Trainings mit demselben Gewicht nicht besser als das beste davor (Summe der geplanten Sätze),
     sinkt das Gewicht um etwa 10 %, in ganzen Stufen und mindestens um eine, Ziel ist wieder der ganze Bereich. Regel 1 geht vor.
     Nicht gesenkt wird, wenn das letzte Training besser war als das vorletzte, ohne Gewicht oder Gewichtsstufe und wenn eine Stufe mehr
     als ein Viertel wäre. Beim Körpergewicht darf das Zusatzgewicht ganz wegfallen.
  Ein laufendes Training zählt erst nach dem Abschließen, spätestens 12 Stunden nach Beginn. So bleiben die Ziele stehen.
  Ziele sind Vorschläge und überschreibbar. Übungen auf Zeit steigern um 5 s statt um 1 Wdh.
- **Abschluss:** `GET /api/workouts/{id}/summary` liefert Sätze, Volumen, den Vergleich mit dem letzten Training derselben Einheit und neue
  Bestwerte (Messwert wie beim 1RM). Verglichen wird nur mit früheren Trainings. Die erste Ausführung einer Übung ist kein Bestwert.
- **Gewichtstrend:** Hauptwert ist der Durchschnitt der Woche (Mo–So). Trendlinie: lineare Regression über die
  Wochenmittel der letzten 12 Wochen, ab 3 Wochen. Tageswerte nur klein im Hintergrund.
- **Schnittstelle:** `GET /api/progress` (Heatmap samt Übungen je Muskelgruppe, Volumen, Stand je Übung mit den letzten 12 Werten), `GET /api/progress/exercises/{id}` (ganzer Verlauf),
  der Trend kommt mit `GET /api/body-weight`.
- **Kalender:** Gym, Ausdauer, beides, Pause, heute. Ein Training ohne Arbeitssatz zählt nicht. `GET /api/calendar?from=&to=`
  liefert höchstens 62 Tage. Trainings, die nur auf dem Gerät liegen, ergänzt das Frontend.

**Testfälle (erfundene Werte):**
- 90 kg × 10 → 1RM 120 kg.
- Startvorlage, 2× Plan A und 2× Plan B → 66 Sätze; Oberschenkel vorne 16, Brust, Rücken und Gesäß je 12,
  Waden und Unterarme 0.
- Beinpresse 80 kg, zuletzt 12/11/9, Stufe 5 kg → Ziel 80 kg 12/12/10. Nach 12/12/12 → 85 kg, 8–12.
- Beinpresse 80 kg, viermal 10/9/8, Stufe 5 kg → Ziel 70 kg, 8–12.

## Datenmodell (Grundregeln)
- Jede Zeile mit Nutzerdaten hat `user_id`, jede Abfrage filtert danach. Fremde IDs ergeben 404, nicht 403.
- Benutzer sind intern. Anmeldewege hängen daran: Passwort und OIDC-Identitäten (`issuer` + `sub`, **nie** E-Mail).
- `workout`: `local_date` Pflicht, `started_at`/`ended_at` **optional**, weil alte Einheiten oft keine Uhrzeit haben.
  Sortiert wird nach Datum, dann Uhrzeit, dann Anlage.
- Ganzzahlen: Gewichte in Gramm, Strecken in Metern, Dauer in Sekunden. Zeitpunkte in UTC, `local_date` in Europe/Berlin.
  Zeitpunkte von außen vor dem Speichern mit `training.Storable` prüfen: Ein Jahr außerhalb von 1–9999 ließe sich nicht mehr lesen und legt alle Listen lahm.
- IDs sind UUIDs und entstehen auf dem Gerät. Schreiben ist wiederholbar: zweimal senden ergibt einen Eintrag.
- Jeder Eintrag kennt seine Herkunft: `source` (`manual`, `import`, `apple_health`, `garmin`) und `source_id`.
- Ausdauer, Körpergewicht und Gesundheitswerte haben **quellenneutrale** Tabellen (siehe docs/datenquellen.md).
- **Strecken** (`cardio_route`) gehören zu einer Ausdauer-Einheit und verschwinden mit ihr. Sie sind Standortdaten: Koordinaten nie ins Log, nie in eine URL.
- Migrationen nur vorwärts, vor jeder automatisch ein Backup.
- **Neue Migrationen nur in Minor-Versionen** (0.2.0), nie in Patches (0.1.1). Sonst ist der automatische Rückweg nicht sicher.

## Offline
- Offline geht: Training starten, Sätze eintragen, korrigieren, abschließen, Einstellungen einer Übung ändern. Ziele und „Letztes Mal“ für alle Einheiten
  des aktiven Programms liegen auf dem Gerät.
- Abschluss mit Bestwerten, Verläufe, Kalender, Plan-Bearbeitung, Ausdauer, Körpergewicht und Karte brauchen eine Verbindung.
- Jeder Satz wird sofort lokal gespeichert, dann übertragen. Offenes ist sichtbar markiert.
- iOS kennt keinen Background Sync: übertragen wird beim Öffnen, beim Zurückkehren und bei „online“.
- Bei Konflikten gewinnt pro Satz die letzte Änderung, bei Einstellungen die zuletzt übertragene.
- Abgelaufene Sitzung: Nichts Lokales löschen, nach dem Login weiter übertragen.
- Bewusstes Abmelden löscht die Trainingsdaten vom Gerät, außer etwas ist noch nicht übertragen.
- Berechnungen bleiben im Backend. Das Gerät zeigt mitgelieferte Ziele an und rechnet nicht selbst.
- **Pausen-Timer** über die Endzeit, nicht über einen Zähler, damit er nach dem Sperren stimmt. Wake Lock, wenn verfügbar.
  Kein Signal bei gesperrtem Bildschirm (ginge nur mit Web Push, nicht geplant). iOS-Web-Apps können nicht vibrieren.

## Login und Sicherheit
Die App steht im Internet und enthält Gesundheitsdaten. Sicherheit geht vor Bequemlichkeit.

- **Passwort-Login** ist Standard: ab 12 Zeichen, Argon2id, gleiche Antwort und Dauer bei falschem Benutzer oder Passwort.
  Wartezeit steigt je Konto und je IP; ein Konto wird nie dauerhaft gesperrt. Geräte, die schon angemeldet waren, haben
  eine eigene Bremse (Cookie `__Host-gymdeck-geraet`, bleibt nach dem Abmelden, gibt keinen Zugang, braucht `GYMDECK_SECRET_KEY`).
- **TOTP** optional, wird bei der Einrichtung empfohlen, mit Einmal-Wiederherstellungscodes.
- **Erstes Konto:** nur mit Einrichtungscode aus dem Container-Log. Weitere Benutzer legt der Admin per Einmal-Link an.
- **Verwaltung** (`/verwaltung`, nur Admins): Benutzer, Systemstatus, Backup. Eingriffe in fremde Konten verlangen das Passwort des Admins.
  Für alle anderen antworten die Endpunkte mit 404.
- **Passwort vergessen:** `gymdeck reset-password <benutzer>` im Container. Beendet alle Sitzungen, entfernt TOTP
  und die Verknüpfung mit Pocket ID. Bei `PASSWORD_LOGIN=false` bleibt sie, sonst käme man nicht mehr hinein.
- **Sitzungen** serverseitig, Token nur gehasht in der DB, 90 Tage gleitend, im UI einzeln beendbar.
  Cookie `__Host-gymdeck`: HttpOnly, Secure, SameSite=Lax.
- **CSRF:** `http.CrossOriginProtection` für alle schreibenden Anfragen mit Cookie.
- **CSP** nur `'self'`, kein Inline-Skript, keine fremden Domains. Die Schrift liegt im Image. Dazu HSTS, `nosniff`, `frame-ancestors 'none'`.
- **OIDC optional**, aktiv sobald `OIDC_ISSUER`, `OIDC_CLIENT_ID` und `OIDC_CLIENT_SECRET` gesetzt sind:
  - Authorization Code mit PKCE S256, `state`, `nonce`, Prüfung von `iss` und ID-Token
  - Verknüpfen nur aus einer angemeldeten Sitzung, **nie automatisch über die E-Mail**. Unbekannte OIDC-Benutzer werden abgewiesen
  - Logout beendet die eigene Sitzung und leitet zum `end_session_endpoint` mit `id_token_hint`
  - Nach der Anmeldung über OIDC fragt gymdeck kein TOTP ab, den zweiten Faktor übernimmt der Anbieter (Passkey)
  - `PASSWORD_LOGIN=false` schaltet das Passwort-Login ab, nur wirksam bei verknüpftem Admin
- **iOS-Risiko bei OIDC:** Installierte Web-Apps verlieren beim Wechsel zur Login-Domain teils das Cookie. Am echten iPhone testen.
  Falls nötig: Die Login-Seite zeigt einen kurzlebigen Einmalcode, den man **in der App eintippt**. Niemals die App nur
  abfragen lassen, ob der Login fertig ist, denn damit ließe sich über einen untergeschobenen Link eine Sitzung stehlen.
- **API-Tokens** für Datenquellen („Schlüssel“, `/apple-health`): je Benutzer, nur als Hash gespeichert, dürfen ausschließlich Daten anliefern.
  Sie gelten nur unter `/api/ingest/`, eine Sitzung gilt dort nicht.
- **Client-IP** aus `X-Forwarded-For` nur, wenn die Anfrage aus `TRUSTED_PROXIES` kommt.
- TOTP-Geheimnisse und Garmin-Schlüssel liegen AES-256-GCM-verschlüsselt in der DB (`GYMDECK_SECRET_KEY`).
- Größenlimit für jeden Request: 1 MB, nur der Import darf 16 MB. Er begrenzt zusätzlich die Zahl der Einträge
  **schon beim Lesen**, denn der Container hat nur 256 MB RAM. Neue Listen im Format brauchen auch eine Grenze. Passwörter, Tokens und Gesundheitswerte nie ins Log.
- **TLS:** `CurvePreferences` nie setzen, das würde den hybriden Post-Quanten-Schlüsselaustausch abschalten. Die ausgehandelte
  Gruppe zum OIDC-Server protokollieren. Nichts „post-quanten-sicher“ nennen, was docs/post-quanten.md nicht belegt.

## Design
Look „Farbkacheln“, immer dunkel, am iPhone und am Desktop: Pflaumen-Hintergrund, ruhige dunkle Kacheln und je Seite wenige kräftig gefüllte
mit dunkler Schrift. **Flieder = Gym und Kraft, Grün = Ausdauer, Apricot = Körper.** Die Vorlagen in `docs/design/` sind veraltet.

- **Farben** stehen nur als Variablen in `:root` (`app.css`), Texte und Diagramme lesen nur diese:

  | Variable | Wert | Zweck |
  |---|---|---|
  | `--bg` | `#1b1722` | Seite, Felder, Nebenknöpfe |
  | `--tile` | `#2a2434` | ruhige Kachel, Dock |
  | `--raised` | `#372f44` | Hover, aktiver Menüpunkt, Kalendertag mit Eintrag, Spur von Balken |
  | `--pressed`, `--line` | `#453b55` | gedrückt und ausgewählt; Trennlinien und Raster |
  | `--line-strong` | `#8f849e` | Rand von Feldern und Nebenknöpfen |
  | `--text`, `--text-soft` | `#f6f2fa`, `#b9afc6` | Text, Nebentext |
  | `--gym`, `--cardio`, `--body` | `#bda9ff`, `#8fe0b4`, `#ffc27a` | Flieder, Grün, Apricot |
  | `--hint`, `--danger` | `#f3e27a`, `#ffa3ad` | Hinweis und Bestwert, Fehler |

- **Kacheln:** `.tile` ist ruhig. `.tile-gym`, `.tile-cardio` und `.tile-body` sind gefüllt und setzen `--text`, `--text-soft`, `--line`, `--chart` und weitere für ihren Inhalt neu.
  Höchstens drei gefüllte je Seite, nur für Hauptwerte und kurze Kennzahlen. Formulare, lange Listen, Kalender und Muskel-Figur stehen immer auf `.tile`.
- **Knöpfe:** Hauptknopf hell mit dunkler Schrift, auf gefüllten Kacheln dunkel mit Schrift in der Kachelfarbe. Nebenknöpfe und Felder: Rand `--line-strong`, Fläche `--bg`.
- Keine Verläufe, kein Blur, keine Schatten, keine Ränder um Kacheln. Radien: Kacheln 18 px, Knöpfe, Felder und Menüpunkte 12 px. Abstand 12 px (`--gap`).
- **Schrift** Bricolage Grotesque aus dem Image. Hauptwert `.big` 44 px, ab 1024 px 56 px, Gewicht 500. Kennzahl 24 px, Kacheltitel 16 px (`.card h2` überschreibt h2 in den Komponenten).
  Kleinste Schrift 13 px, in Diagrammen und im Dock 12 px. Ziffern sind überall `tabular-nums`, gesetzt am `body`. Dort nicht die Kurzform `font` verwenden, der Minifier setzt die Ziffern sonst zurück.
- Deutsche Schreibweise: `10.733`, `108,2 kg`, `23.12.` Körpergewicht immer mit einer Nachkommastelle (`bodyKg`): `80,0 kg`. In der Trainingsliste steht das Jahr nur, wenn es nicht das aktuelle ist.
- **Diagramme:** Linien 2,5 px mit runden Enden, 3 bis 4 dünne Rasterlinien, letzter Wert direkt beschriftet, mit Textalternative.
  Gewicht: Wochenschnitt kräftig, Tageswerte klein und blass, Trend dünn gestrichelt dahinter. Volumen: aktuelle Woche `--gym`, frühere `#7d6fa8`.
- **Heatmap:** ein Farbton, heller = mehr trainiert: untrainiert `#665b7a`, 1–7 Sätze `#7a63c4`, 8–15 `#a890f2`, ab 16 `#e0d6ff`. Kopf, Hände, Knie und Füße `#40374f`.
  Kein Gelb, Orange oder Rot in der Figur.
- **Markierungen** (`Badge.svelte`), immer mit Zeichen und Text, nie nur Farbe:

  | Art | Farbe | Bedeutung |
  |---|---|---|
  | `best` | gelbe Fläche, Stern | Bestwert |
  | `good` | Grün `--cardio`, Pfeil nach oben | Fortschritt, z. B. „Mehr Gewicht“ |
  | `note` | Gelb `--hint`, Ausrufezeichen oder Pfeil nach unten | Hinweis: „Neu aufbauen“, offline, noch nicht übertragen, nicht abgeschlossen |
  | `bad` | Rot `--danger`, Kreuz | nur echte Fehler und „Wirklich löschen“ |

  `neutral` ist ohne Wertung („Neu“). Höchstens eine je Zeile, Vorrang: bad, note, best, good. Auf gefüllten Kacheln `onColor`.
  In schmalen Karten reicht mit `short` das Zeichen. Mindestens 8 px Abstand zum Namen. „Bestwert“ steht in der Kraft-Tabelle unter Fortschritt und in der Auswertung
  nach dem Training, nicht in der Übersicht. Weniger Kraft ist kein Fehler und nie rot. **Körpergewicht nie grün oder rot**, denn die App kennt das Ziel nicht.
- **Mobil zuerst (393 px).** Bedienflächen ab 44 px, Wichtiges in Daumenreichweite unten, Safe Areas beachten.
- Eingabefelder mit mindestens 16 px Schrift (sonst zoomt iOS) und `inputmode="decimal"`. Komma und Punkt annehmen.
- Ein Satz ist im Normalfall **ein Tipp**: Ziel ist vorausgefüllt, „erledigt“ speichert und startet die Pause.
  Dazu große −/+ Tasten in Gewichtsstufen.
- Kontrast: Text mindestens 4,5:1, Feldränder und Diagrammlinien 3:1. Farbe nie als einziges Merkmal.
- Hover nur bei `(hover: hover)`, 150 ms. `prefers-reduced-motion` beachten.

### Aufbau der Oberfläche
- Dock mit **fünf beschrifteten Punkten**: Übersicht, Training, Ausdauer, Körper, Fortschritt. Mehr passen nicht aufs iPhone.
  Einstellungen über das Zahnrad oben rechts. Unterseiten haben oben links einen Pfeil zurück (`parent` in `views.ts`).
- **Keine leeren Seiten** und kein „erscheint bald“. Eine Ansicht kommt erst ins Dock, wenn sie etwas zeigt.
- Die Übersicht zeigt, wie es läuft und was ansteht. Alle Ziele samt Wiederholungen und Markierungen stehen unter Training. Am Desktop zeigt die Übersicht
  zusätzlich bis zu sechs Übungen mit Zielgewicht, am iPhone keine. Kraft: am iPhone drei Übungen, am Desktop bis zu fünf.
- „Fortschritt“ hat oben zwei Reiter: Auswertung (`/fortschritt`) und Kalender (`/kalender`). Der Verlauf einer Übung liegt unter `/kraft/<ID>`.
- Listen: Die ganze Zeile ist antippbar (`.tap`), keine Knöpfe wie „Öffnen“ je Zeile. Löschen geht erst nach dem Öffnen.
- **Ab 1024 px** wird das Dock zur Menüzeile oben, mit denselben Links und dem Zahnrad rechts. Inhalt bis 1440 px im Raster mit 12 Spalten (`.columns.twelve`), meist 7 und 5.
  Was sich dafür im Markup ändert, fragt `wide` ab. Unterseiten und das laufende Training bleiben schmal.
- Die Ansicht zum Eintragen der Sätze (`Workout.svelte`, `Sets.svelte`) hat sich bewährt und bleibt, wie sie ist.
- Klassen in `app.css` gelten überall. Vor einem neuen Namen prüfen, ob ihn schon eine Komponente nutzt (z. B. `.row` in `Sets.svelte`).
- Nach Änderungen am Aussehen Bilder in 393 px und am Desktop ansehen (`BILDER=1 npx playwright test progress` in `/e2e`). Die Tests prüfen Breite und Größen, nicht das Aussehen.
- Die Muskel-Figur (`BodyMap.svelte`, Formen in `bodypaths.ts`) stammt aus react-native-body-highlighter (MIT). Fremdes im Frontend steht mit Lizenztext
  in `web/public/lizenzen.txt`. Antippen geht auch über die Liste, denn manche Muskeln sind in der Figur schmal.
  Unsichtbare Pfade liegen darüber: breite Ränder zum Treffen, die sichtbaren Ränder sind Fuge, Hover und Auswahl. Ab 1024 px steht die Liste neben der Figur.
- Die Karte zeigt nur aufgezeichnete Strecken, keine Suche, Planung oder Navigation. Ohne Kartendaten oder WebGL bleibt der Umriss (`RouteMap.svelte`).
- Gym ist ein Quadrat, Ausdauer ein Kreis (`Marks.svelte`), damit es auch ohne Farben geht.

## Befehle
```sh
go vet ./... && go test ./...
npm --prefix web run dev | build | lint | test
npm --prefix e2e test     # baut Frontend und Programm selbst; braucht Browser-Bibliotheken, die im Code Server fehlen; dort mit --workers=2
bash deploy/update_test.sh && bash deploy/karte_test.sh
./scripts/patch.sh        # Sicherheits- und Patch-Update: aktualisieren, testen, nach Rückfrage taggen und pushen
```
Go und Node liegen unter `~/.local`. Docker gibt es im Code Server nicht: Das Image baut GitHub, getestet wird auf docker02.

## Release
- Entwickelt wird auf Forgejo (`origin`), ein Push-Mirror überträgt nach GitHub. **Nie auf GitHub ändern**, der Mirror überschreibt es.
- Kein Forgejo-Runner. `.forgejo/workflows/README.md` anlegen, damit Forgejo die GitHub-Workflows nicht selbst ausführt.
- `test.yml`: jeder Push, nur Tests. `security.yml`: täglich `govulncheck` und `npm audit`.
- `release.yml`: nur Tag `vX.Y.Z`. Alle Tests, dann Image `ghcr.io/mrcdlm/gymdeck` als `X.Y.Z` und `X.Y`. **Kein `latest`, kein `main`.**
  Bricht ab, wenn ein Patch-Tag Migrationen ändert.
- Actions auf Commit-SHA festnageln.
- **Tag und `main` immer zusammen pushen:** `git push --atomic origin main vX.Y.Z`. Vorher lokal alles testen, `release.yml` testet selbst noch einmal.
  Danach prüfen, ob der Tag auf GitHub liegt und das Image existiert (siehe docs/betrieb.md).
- Patches installiert docker02 nachts selbst, neue Minor-Versionen kommen von Hand über Arcane.

## Arbeitsweise
- Kleine, lauffähige Schritte. Tests und Lint grün, bevor etwas als fertig gilt.
- Schwesterprojekt labdeck (`~/projects/labdeck`, gleicher Betrieb) als Vorbild für Dockerfile, Workflows, Mirror und Compose nutzen.
  Abweichungen: Svelte statt React, UID 10001, kein `latest`/`main`-Image.
- **Echte Trainings- und Gesundheitsdaten nie committen**, auch nicht die PDF mit den alten Daten. **Zum Testen immer nur erfundene Daten**, auch lokal, in Screenshots, Beispielen und Testfällen.
  Auch die Design-Vorlagen in `docs/design/` enthalten nur erfundene Werte.
- Keine Secrets in Code, Tests, Beispielen oder im Image. **Das GitHub-Repo ist vorerst öffentlich, das Image immer:**
  Interne IPs gehören nirgends ins Repo (Platzhalter wie `<IP von docker02>`), interne Hostnamen nicht ins Programm oder Frontend.
- Fremde Formate und APIs vor der Umsetzung gegen die aktuelle Doku prüfen.
- Bei Unklarheiten fragen, bevor sich Architektur, Datenmodell oder Sicherheitsregeln ändern.

## Phasen
Jede Phase endet lauffähig und mit erfüllter Abnahme.

| Phase | Inhalt | Abnahme |
|---|---|---|
| **0 Grundgerüst** | Server, Migrationen, `/healthz`, leere PWA, Tests, Workflows, Dockerfile, `/deploy`, `patch.sh` | Ein Test-Tag erzeugt ein Image, läuft auf docker02 als `healthy`, ein Patch kommt nachts selbst an, ein kaputter Patch wird zurückgerollt |
| **1 Login → 0.1.0** | Einrichtungscode, Passwort, TOTP, Benutzer, Sitzungen, danach OIDC | Beide Wege am echten iPhone in der installierten App getestet. **Sicherheits-Review, erst danach öffentlich** |
| **2 Training → 0.2.0** | Übungen, Programme, Eintragen, Ziele, Timer, offline | Ganzes Training im Flugmodus eingetragen und danach vollständig übertragen |
| **3 Import/Export** | JSON und CSV mit Vorschau, Übernahme der Daten seit 08.12.2026 | Zweimal importieren ergibt keine Dubletten; Export und Import in eine leere DB ergibt denselben Stand |
| **4 Gesundheitsdaten** | Ausdauer-Log, Körpergewicht, Apple Health | Ein Workout der Uhr erscheint ohne Zutun, nichts doppelt |
| **5 Auswertung** | 1RM, Volumen, Heatmap, Kalender, Übersicht | Testfälle oben erfüllt, Übersicht zeigt Training, Woche, Gewicht, Kraft und Muskeln |
| **6 Garmin direkt** | Abruf über die Garmin Personal API | Erst wenn eine Garmin-Uhr da ist |

Spätere Phasen sollen das Datenmodell nur ergänzen, nicht umbauen.
