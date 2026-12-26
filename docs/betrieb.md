# Betrieb

Grundlage ist der [Homelab-Standard](https://claude.ai/artifact/7SZgPYV8ky1wbemzH9cLtF).
Die Dateien für docker02 entstehen in Phase 0 unter `/deploy`. Bis dahin gelten die Beispiele hier.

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

1. Auf GitHub leeres **privates** Repo `mrcdlm/gymdeck` anlegen.
2. Fine-grained Token nur für dieses Repo: *Contents* und *Workflows* jeweils Read and write. Ablaufdatum notieren, danach
   scheitert der Mirror still.
3. Forgejo → gymdeck → Einstellungen → Push-Mirror: `https://github.com/mrcdlm/gymdeck.git`, Benutzer `mrcdlm`, Token als Passwort,
   „Beim Pushen von Commits synchronisieren“ an, Intervall `8h`.
4. GitHub: Dependabot-*Alerts* dürfen an sein, *Updates* nicht. Deren Branches löscht der Mirror wieder.

Ein Runner in Forgejo ist nicht nötig. Tags immer zusammen mit `main` pushen, das macht `patch.sh` automatisch:

```sh
git push origin main v0.1.0
```

## 2. Image auf ghcr.io
GitHub → Packages → gymdeck → Package settings → *Change visibility* → **Public**. Danach braucht docker02 keinen Token.
**Das lässt sich nicht rückgängig machen.** Das Repo bleibt privat. Im Image dürfen deshalb keine Zugangsdaten, echten Daten
oder internen Adressen stecken.

## 3. Stack auf docker02

```sh
mkdir -p /opt/stacks/gymdeck /srv/gymdeck
chown 10001:10001 /srv/gymdeck && chmod 700 /srv/gymdeck
```

`/opt/stacks/gymdeck/docker-compose.yml`:

```yaml
name: gymdeck
services:
  gymdeck:
    image: ghcr.io/mrcdlm/gymdeck:${GYMDECK_VERSION:?GYMDECK_VERSION fehlt in .env}
    container_name: gymdeck
    restart: unless-stopped
    read_only: true
    cap_drop: [ALL]
    security_opt: [no-new-privileges:true]
    pids_limit: 256
    tmpfs:
      - /tmp:size=64m,mode=1777
    ports:
      - "8095:8080"
    env_file: .env
    environment:
      TZ: Europe/Berlin
    volumes:
      - /srv/gymdeck:/data:Z
    labels:
      - diun.enable=false
    healthcheck:
      test: ["CMD", "/app/gymdeck", "healthcheck"]
      interval: 30s
      timeout: 5s
      retries: 3
      start_period: 20s
```

`/opt/stacks/gymdeck/.env` (danach `chmod 600 .env`):

```sh
GYMDECK_VERSION=0.1.0
GYMDECK_BASE_URL=https://gymdeck.netvrkit.de
# openssl rand -base64 32 · zusätzlich in Vaultwarden sichern
GYMDECK_SECRET_KEY=
# Nur diese Adresse darf die echte Client-IP mitteilen (mgmt01, nach dem ersten Zugriff im Log prüfen)
TRUSTED_PROXIES=<IP von mgmt01>

# Optional: Login über Pocket ID. Leer = aus
OIDC_ISSUER=
OIDC_CLIENT_ID=
OIDC_CLIENT_SECRET=
# PASSWORD_LOGIN=false
# OIDC_REQUIRE_PQ=true

# Optional: Ping nach dem täglichen Backup
# HC_PING_URL=http://<IP von mgmt01>:8000/ping/…
```

Ohne `GYMDECK_SECRET_KEY` sind TOTP-Geheimnisse und Garmin-Schlüssel in einem Backup nicht mehr lesbar.

**Erster Start:** `docker compose up -d`, dann `docker compose logs gymdeck`. Dort steht der Einrichtungscode für das erste Konto.

`/healthz` antwortet mit 200, wenn Server und Datenbank arbeiten, und verrät sonst nichts, auch keine Version.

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
2. In gymdeck mit Passwort anmelden → Einstellungen → **„Pocket ID verknüpfen“**.
3. Am iPhone in der installierten App testen. Erst dann, falls gewünscht, `PASSWORD_LOGIN=false`.

gymdeck fragt nur die Scopes `openid profile` an. Zugeordnet wird über Issuer und `sub`, nie über die E-Mail.

## 6. Updates

**Patches (0.1.0 → 0.1.1) laufen automatisch.** Das ist eine bewusste Ausnahme vom Homelab-Standard, wie bei Pocket ID, und
sollte dort eingetragen werden.

1. GitHub prüft täglich auf bekannte Lücken. Treffer lassen den Workflow scheitern, GitHub schickt eine Mail (in Phase 0 prüfen, dass sie ankommt).
2. Im Code Server: `./scripts/patch.sh`. Aktualisiert Go und Pakete auf die neuesten Patches, testet, zeigt die Änderungen.
   Nach deinem Ja: Commit, Tag, Push.
3. GitHub testet erneut und baut das Image.
4. docker02 prüft nachts um 03:15, also nach dem PBS-Backup (00:30) und vor dem Neustart-Fenster (04:15).

**Was der Timer auf docker02 tut:**
- Er sucht auf ghcr.io das höchste `X.Y.Z` mit gleichem `X.Y`. Nie eine neue Minor-Version, nie abwärts.
- Datenbank sichern, exakte Version in die `.env` schreiben, `docker compose pull` und `up -d`.
- Bis zu 2 Minuten auf `healthy` warten. Sonst alte Version zurück in die `.env`, neu starten, die fehlerhafte Version merken und
  nicht erneut versuchen.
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
- **Zusätzlich** legt gymdeck täglich und vor jeder Migration eine geprüfte Kopie der Datenbank in `/srv/gymdeck/backups` ab
  (`VACUUM INTO`, dann `PRAGMA integrity_check`). Aufbewahrt werden 14 tägliche und die letzten 5 vor Migrationen.
- **Von Hand:** `docker compose exec gymdeck /app/gymdeck backup`
- Außerdem gibt es im UI den vollständigen Export als JSON.
- `GYMDECK_SECRET_KEY` steckt nur in der `.env`. Eine Kopie gehört nach Vaultwarden.

## 8. Notfall

| Problem | Lösung |
|---|---|
| Passwort vergessen oder zweiter Faktor weg | `docker compose exec gymdeck /app/gymdeck reset-password <benutzer>` |
| Pocket ID nicht erreichbar | mit Passwort anmelden; falls abgeschaltet, `PASSWORD_LOGIN` aus der `.env` nehmen und `docker compose up -d` |
| Verdacht auf fremden Zugriff | NetBird-Service abschalten, dann Passwort zurücksetzen (beendet alle Sitzungen) und Datenquellen-Tokens neu erzeugen |
| `permission denied` auf `/data` | Besitzer `10001` und `:Z` prüfen, `ausearch -m avc -ts recent` |

## Im Homelab-Standard nachtragen
Sobald gymdeck läuft: Tabelle „Apps und Adressen“ (docker02, Port 8095, `gymdeck.netvrkit.de`), die Update-Ausnahme und der
öffentliche Service ohne NetBird-Login.
