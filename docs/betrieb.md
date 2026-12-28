# Betrieb

Grundlage ist der [Homelab-Standard](https://claude.ai/artifact/7SZgPYV8ky1wbemzH9cLtF).
Die Dateien für docker02 liegen in [/deploy](../deploy).

```
iPhone ──HTTPS──▶ VPS: NetBird Proxy ──Tunnel──▶ mgmt01 ──HTTP──▶ docker02:8095 (gymdeck)
Code Server ──push──▶ Forgejo ──Mirror──▶ GitHub ──Tag──▶ ghcr.io ──nachts──▶ docker02
```

## Reihenfolge der Einrichtung

| Schritt | Wann |
|---|---|
| 1. GitHub-Repo und Mirror | vor Phase 0 |
| 2. Image öffentlich stellen | nach dem ersten Tag |
| 3. Stack auf docker02, Update-Timer | Ende Phase 0 |
| 4. NetBird-Service, zunächst nur mit Zugriffsbeschränkung | Phase 1, zum Testen am iPhone |
| 5. Pocket-ID-Client (optional) | Phase 1 |
| 6. Beschränkung aufheben | nach dem Sicherheits-Review |

## 1. Forgejo → GitHub
Wie bei labdeck (`docs/forgejo-mirror.md` dort).

1. Auf GitHub leeres Repo `mrcdlm/gymdeck` anlegen. Es ist vorerst **öffentlich**: Alles, was nach Forgejo gepusht wird, kann jeder lesen.
2. Fine-grained Token nur für dieses Repo: *Contents* und *Workflows* jeweils Read and write. Ablaufdatum notieren, danach
   scheitert der Mirror still.
3. Forgejo → gymdeck → Einstellungen → Push-Mirror: `https://github.com/mrcdlm/gymdeck.git`, Benutzer `mrcdlm`, Token als Passwort,
   „Beim Pushen von Commits synchronisieren“ an, Intervall `8h`.
4. GitHub: Dependabot-*Alerts* dürfen an sein, *Updates* nicht. Deren Branches löscht der Mirror wieder.

Ein Runner in Forgejo ist nicht nötig. Tags immer zusammen mit `main` pushen, das macht `patch.sh` automatisch:

```sh
git push origin main v0.1.0
```

**Kommt ein Tag nicht bei GitHub an:** Bei v0.5.0 wurde der Tag einzeln nach `main` gepusht und kam erst nach mehreren Minuten an, ein
Commit danach ebenso. Die Ursache ist nicht geklärt. Also:
1. Etwa 5 Minuten warten, dann `git ls-remote --tags https://github.com/mrcdlm/gymdeck.git` prüfen.
2. Fehlt der Tag, in Forgejo beim Push-Mirror *Jetzt synchronisieren* anklicken. Dort stehen auch Fehler, z. B. ein abgelaufener Token.
3. Erst wenn der Release-Lauf auf GitHub grün ist, gibt es das Image und die neue Version lässt sich einspielen.

## 2. Image auf ghcr.io
GitHub → Packages → gymdeck → Package settings → *Change visibility* → **Public**. Danach braucht docker02 keinen Token.
**Das lässt sich nicht rückgängig machen.** Im Image und im Repo dürfen deshalb keine Zugangsdaten, echten Daten
oder internen Adressen stecken.

## 3. Stack auf docker02
Als root. Aus [/deploy](../deploy) gehören `docker-compose.yml`, `.env.example`, `update.env.example`, `update.sh` und `karte.sh` nach
`/opt/stacks/gymdeck`, die beiden `gymdeck-update.*` nach `/etc/systemd/system`.

```sh
mkdir -p /opt/stacks/gymdeck /srv/gymdeck
chown 10001:10001 /srv/gymdeck && chmod 700 /srv/gymdeck

cd /opt/stacks/gymdeck
cp .env.example .env && cp update.env.example update.env
chmod 600 .env update.env        # danach Version und Pushover-Daten eintragen
docker compose up -d && docker compose ps

systemctl daemon-reload
systemctl enable --now gymdeck-update.timer
systemctl start gymdeck-update.service && journalctl -u gymdeck-update.service -n 20
```

`TRUSTED_PROXIES` ist die Adresse, von der die Anfragen des NetBird Proxy ankommen: `<IP von mgmt01>`. Nach dem
ersten Zugriff im Log prüfen. Fehlt sie, sehen alle Zugriffe gleich aus: Fehlversuche eines Fremden bremsen dann auch dich.

**Ab Phase 1** kommen in die `.env`:

```sh
GYMDECK_BASE_URL=https://gymdeck.netvrkit.de
# openssl rand -base64 32 · zusätzlich in Vaultwarden sichern
GYMDECK_SECRET_KEY=

# Optional: Login über Pocket ID. Leer = aus
OIDC_ISSUER=
OIDC_CLIENT_ID=
OIDC_CLIENT_SECRET=
# PASSWORD_LOGIN=false
# OIDC_REQUIRE_PQ=true
```

Ohne `GYMDECK_SECRET_KEY` lässt sich der zweite Faktor nicht einrichten. Geht der Schlüssel später verloren, sind TOTP-Geheimnisse und Garmin-Schlüssel nicht mehr lesbar, auch nicht aus einem Backup. Anmelden geht dann nur noch mit einem Wiederherstellungscode
oder nach `reset-password`.
Ohne den Schlüssel erkennt gymdeck auch bekannte Geräte nicht: Fremde können dann mit vielen Fehlversuchen dein Passwort-Login aufhalten.

**Erstes Konto (ab Phase 1):** Der Einrichtungscode steht in `docker compose logs gymdeck`. Er gilt bis zum nächsten Neustart, dann
erscheint ein neuer. Weitere Konten: Einstellungen → Verwaltung → *Einladen*.
Dort lassen sich auch Konten zurücksetzen und löschen, Backups anlegen und der Zustand prüfen, z. B. ob `TRUSTED_PROXIES` stimmt.

`/healthz` antwortet mit 200, wenn Server und Datenbank arbeiten, und verrät sonst nichts, auch keine Version.

### Kartendaten (ab 0.10.0, freiwillig)
Ohne sie zeigt gymdeck Strecken nur als Umriss. Für ganz Deutschland sind es etwa 4,8 GB, das Skript verlangt 6 GB freien Platz.

1. In der `docker-compose.yml` muss unter `volumes` diese Zeile stehen: `- /srv/gymdeck-karte:/karte:ro,z`
2. `karte.sh` nach `/opt/stacks/gymdeck` legen und als root starten, am besten in `tmux`:

```sh
bash /opt/stacks/gymdeck/karte.sh
cd /opt/stacks/gymdeck && docker compose up -d     # nur beim ersten Mal, wegen der neuen Zeile
```

- **Aktualisieren:** denselben Befehl noch einmal ausführen, einmal im Jahr reicht. Bis zum Schluss liegen alte und neue Dateien
  nebeneinander. Bricht der Download ab, bleiben die alten.
- **Kleineres Gebiet:** als Westen, Süden, Osten, Norden anhängen, z. B. `karte.sh 10.0,51.5,11.2,52.0`.
- Das Skript holt die Daten von `build.protomaps.com` und `download.mapterhorn.com`. Die Anbieter sehen dabei nur das gewählte Gebiet, nie Strecken.

## 4. NetBird-Service
DNS ist fertig: `*.netvrkit.de` zeigt schon auf den VPS. Weder Cloudflare noch Heim-DNS noch FritzBox müssen angepasst werden.

NetBird-Dashboard → *Reverse Proxy → Services*:

| Feld | Wert |
|---|---|
| Domain | `gymdeck.netvrkit.de` |
| Ziel | Host `<IP von docker02>`, Port `8095`, http |
| Authentifizierung | **keine** (NetBird warnt dabei, das ist hier gewollt) |
| CrowdSec | enforce |
| Länder | optional nur Deutschland. Im Ausland dann kein Zugriff |

**Warum kein NetBird-Login davor?** Er würde die installierte App, den Offline-Abgleich und den Empfang von Apple-Health-Daten
stören. Den Schutz übernimmt der Login von gymdeck. Es ist dieselbe Ausnahme wie bei Immich.

**Bis zum Sicherheits-Review** den Zugriff im Service auf die eigene öffentliche IP beschränken.

Vor der Freigabe prüfen:
- Im Log steht die echte Client-IP, nicht die von mgmt01. Einen selbst mitgeschickten `X-Forwarded-For`-Header ignoriert gymdeck.
- Ein großer Health-Export kommt durch. Der Proxy ist laut NetBird noch **Beta**, Größenlimits sind nicht dokumentiert.

Port 8095 bleibt im Heimnetz, keine Portfreigabe. Direkt über `http://<IP von docker02>:8095` funktioniert das Login absichtlich nicht,
weil das Cookie HTTPS verlangt. Fallen VPS oder Internet aus, lässt sich ein Training trotzdem offline eintragen.

## 5. Pocket ID (optional)
In `https://id.netvrkit.de` als Admin einen OIDC-Client anlegen:

| Feld | Wert |
|---|---|
| Name | `gymdeck` |
| Callback-URL | `https://gymdeck.netvrkit.de/auth/callback` |
| Logout-Callback-URL | `https://gymdeck.netvrkit.de/` |
| Public Client | aus (es gibt ein Secret) |
| PKCE | an |
| Erlaubte Gruppe | eine eigene, z. B. `gymdeck` |

Die URLs müssen exakt stimmen, auch der Schrägstrich am Ende. Das Secret wird nur einmal angezeigt.

1. In der `.env`: `OIDC_ISSUER=https://id.netvrkit.de`, Client-ID und Secret eintragen, `docker compose up -d`.
2. In gymdeck mit Passwort anmelden → Einstellungen → **„Pocket ID verknüpfen“**. Vorher weist gymdeck Pocket-ID-Konten ab.
3. Am iPhone in der installierten App testen. Erst dann, falls gewünscht, `PASSWORD_LOGIN=false`.

gymdeck fragt nur die Scopes `openid profile` an. Zugeordnet wird über Issuer und `sub`, nie über die E-Mail.

## 6. Updates

**Patches (0.1.0 → 0.1.1) laufen automatisch.** Das ist eine bewusste Ausnahme vom Homelab-Standard, wie bei Pocket ID, und
sollte dort eingetragen werden.

1. GitHub prüft täglich auf bekannte Lücken. Treffer lassen den Workflow scheitern, GitHub schickt eine Mail (in Phase 0 prüfen, dass sie ankommt).
2. Im Code Server: `./scripts/patch.sh`. Aktualisiert Go und Pakete auf die neuesten Patches, testet, zeigt die Änderungen.
   Nach deinem Ja: Commit, Tag, Push. Mit `--neu` auch ohne neue Pakete, z. B. für eigene Korrekturen oder ein frisches Basis-Image.
3. GitHub testet erneut und baut das Image.
4. docker02 prüft nachts um 03:15, also nach dem PBS-Backup (00:30) und vor dem Neustart-Fenster (04:15).

**Was der Timer auf docker02 tut:**
- Er sucht auf ghcr.io das höchste `X.Y.Z` mit gleichem `X.Y`. Nie eine neue Minor-Version, nie abwärts.
- Image laden, Datenbank sichern, exakte Version in die `.env` schreiben, `docker compose up -d`. Klappt Laden oder Sichern
  nicht, bleibt alles, wie es ist.
- Bis zu 2 Minuten auf `healthy` warten. Sonst alte Version zurück in die `.env`, neu starten, die fehlerhafte Version merken und
  nicht erneut versuchen (`/opt/stacks/gymdeck/.fehlgeschlagene-versionen`).
- Ergebnis per Pushover, bei Fehler mit hoher Priorität.

In der `.env` steht damit immer die Version, die wirklich läuft. In Arcane bleibt Auto-Update für den Stack aus.

**Neue Funktionen (0.1.x → 0.2.0) von Hand:** Release Notes lesen, prüfen, dass das PBS-Backup der Nacht da ist, Version in Arcane in
der `.env` ändern, **Deploy**.

**Zurück:**
- Nach einem Patch: alte Version in die `.env`, Deploy. Patches ändern die Datenbank nie.
- Nach einer Minor-Version zusätzlich die Datenbank von vor dem Update einspielen:

```sh
cd /opt/stacks/gymdeck && docker compose down
ls -1t /srv/gymdeck/backups/                       # passende Sicherung wählen
mv /srv/gymdeck/gymdeck.db /srv/gymdeck/gymdeck.db.defekt
rm -f /srv/gymdeck/gymdeck.db-wal /srv/gymdeck/gymdeck.db-shm
cp /srv/gymdeck/backups/DATEI.db /srv/gymdeck/gymdeck.db
chown 10001:10001 /srv/gymdeck/gymdeck.db
# GYMDECK_VERSION in der .env zurücksetzen, dann:
docker compose up -d
```

Alles, was seit der Sicherung eingetragen wurde, geht dabei verloren. Vorher möglichst einen Export ziehen.

## 7. Backup
- **PBS** sichert docker02 jede Nacht, darin auch `/opt/stacks/gymdeck` und `/srv/gymdeck`. Nichts einzurichten.
  Die Kartendaten unter `/srv/gymdeck-karte` landen dabei mit im Backup. Nötig ist das nicht, `karte.sh` lädt sie jederzeit neu.
- **Zusätzlich** legt gymdeck täglich und vor jeder Migration eine geprüfte Kopie der Datenbank in `/srv/gymdeck/backups` ab
  (`VACUUM INTO`, dann `PRAGMA integrity_check`). Aufbewahrt werden 14 tägliche und die letzten 5 vor Migrationen.
- **Von Hand:** `docker compose exec gymdeck /app/gymdeck backup`
- Außerdem gibt es im UI den vollständigen Export als JSON.
- `GYMDECK_SECRET_KEY` steckt nur in der `.env`. Eine Kopie gehört nach Vaultwarden.

## 8. Notfall

| Problem | Lösung |
|---|---|
| Passwort vergessen oder zweiter Faktor weg | Verwaltung → Benutzer → *Zugang zurücksetzen*. Beim einzigen Admin: `docker compose exec gymdeck /app/gymdeck reset-password <benutzer>` |
| Pocket ID nicht erreichbar | mit Passwort anmelden; falls abgeschaltet, `PASSWORD_LOGIN` aus der `.env` nehmen und `docker compose up -d` |
| Verdacht auf fremden Zugriff | NetBird-Service abschalten, dann Passwort zurücksetzen (beendet alle Sitzungen, löst Pocket ID; bei `PASSWORD_LOGIN=false` die Zeile vorher aus der `.env` nehmen und `docker compose up -d`) und Datenquellen-Tokens neu erzeugen |
| Karte fehlt, nur der Umriss erscheint | Liegen `karte.pmtiles` und `gelaende.pmtiles` in `/srv/gymdeck-karte`, und steht die Zeile in der `docker-compose.yml`? |
| `permission denied` auf `/data` | Besitzer `10001` und `:Z` prüfen, `ausearch -m avc -ts recent` |

## Im Homelab-Standard nachtragen
Sobald gymdeck läuft: Tabelle „Apps und Adressen“ (docker02, Port 8095, `gymdeck.netvrkit.de`), die Update-Ausnahme und der
öffentliche Service ohne NetBird-Login.
