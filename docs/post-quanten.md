# Post-Quanten-Verschlüsselung: was heute wirklich gilt

Stand: **26.12.2026**. Bei jeder Änderung an Proxy, NetBird oder Go neu prüfen.

**Worum es geht:** Wer heute verschlüsselten Verkehr mitschneidet, könnte ihn später mit einem Quantencomputer lesen.
Dagegen hilft ein hybrider Schlüsselaustausch (`X25519MLKEM768`). Er schützt die **Vertraulichkeit**. Zertifikate und
Signaturen bleiben klassisch, das ist aber erst ein Problem, wenn es solche Rechner gibt.

## Stand je Verbindung

| Verbindung | Schlüsselaustausch | Post-quanten? | Beleg |
|---|---|---|---|
| iPhone → NetBird Proxy (VPS) | X25519MLKEM768 | **Ja, wenn das iPhone es anbietet** | Server geprüft an `immich.netvrkit.de` (gleicher Proxy). iOS ab 26 laut Sekundärquellen, nicht selbst gemessen |
| VPS → mgmt01 (NetBird-Tunnel) | WireGuard, ML-KEM nur falls eingeschaltet | **Ungeprüft, bis dahin als Nein behandeln** | NetBird ist laut Marco auf 0.85 und könnte ML-KEM. Es ist standardmäßig aus, die Einstellung ist nicht geprüft |
| mgmt01 → gymdeck (docker02:8095) | keiner, HTTP | **Unverschlüsselt** | nur im Heimnetz |
| gymdeck → Pocket ID | X25519MLKEM768 | **Ja** | Server geprüft an `id.netvrkit.de`; Go bietet es ab 1.24 von sich aus an |
| Kurzbefehl am iPhone → gymdeck (geplant) | wie iPhone → Proxy | **Ungeprüft** | hängt von der App Kurzbefehle und iOS ab |
| docker02 → ghcr.io | X25519 (klassisch) | **Nein** | geprüft, der Server bietet den Hybrid nicht an. Dort laufen nur Programm-Images, keine Trainingsdaten |
| Forgejo → GitHub (Mirror) | X25519 (klassisch) | **Nein** | `github.com` geprüft, HTTPS bietet den Hybrid nicht an. Betrifft Quellcode und Mirror-Token |
| docker02 → Pushover | X25519MLKEM768 | **Ja, wenn curl dort es anbietet** | Server geprüft, docker02 nicht |
| Git-Push → Forgejo | keiner, HTTP | **Unverschlüsselt** | `origin` ist `http://`, nur im Heimnetz |
| Zertifikate (Let's Encrypt), Passkeys, ID-Token (RS256) | – | **Nein** | klassische Signaturen |

**Ehrliche Zusammenfassung:** gymdeck ist nicht durchgehend post-quanten-geschützt. TLS endet auf dem VPS. Dort liegen die
Daten kurz im Klartext, und der Weg nach Hause gilt als nur klassisch verschlüsselt, bis ML-KEM in NetBird nachweislich an ist.

## Nächster Schritt: ML-KEM in NetBird einschalten
Das ist der offene Punkt 12 im Homelab-Standard und schließt die größte Lücke.

1. Prüfen, dass Server, Proxy **und** der Client auf mgmt01 auf mindestens 0.85 sind. Es müssen beide Tunnelenden sein.
2. Dashboard: *Settings → Clients → Post-Quantum Key Exchange* auf **Permissive**.
3. Strict vorerst nicht: Peers ohne ML-KEM verlieren damit die Verbindung.

Grenzen laut NetBird-Doku:
- Die Funktion ist als **experimentell** markiert und standardmäßig aus.
- Der eingebaute Proxy läuft höchstens im Modus „Permissive“. Scheitert der Austausch, kommt der Tunnel ohne ML-KEM zustande.
- Die Anmeldung der Peers untereinander bleibt klassisch.
- In der iOS-App ist ML-KEM noch nicht erschienen (Pull Request #281 offen). Für gymdeck ist das egal, weil das iPhone den
  Proxy ohne VPN erreicht.

**Mögliche Alternative:** Der Proxy kann TLS auch ungeöffnet durchreichen (L4). Dann endete TLS erst in gymdeck, und der VPS
sähe keine Inhalte. gymdeck bräuchte dafür ein eigenes Zertifikat. Derzeit nicht geplant.

## Regeln für den Code
- `tls.Config.CurvePreferences` **nie** setzen. Eine eigene Liste ohne den Hybrid schaltet ihn stillschweigend ab.
- `go`-Zeile in `go.mod` nie unter 1.24, sonst fehlt der Hybrid trotz neuer Go-Version.
- Kein `GODEBUG=tlsmlkem=0`.
- Beim Verbindungstest zum OIDC-Server `ConnectionState().CurveID` protokollieren.
- `OIDC_REQUIRE_PQ=true` erzwingt den Hybrid zum OIDC-Server. Standard ist `false`: bevorzugen, aber nicht erzwingen.

## Selbst prüfen
Braucht OpenSSL ab 3.5. `Negotiated TLS1.3 group: X25519MLKEM768` heißt: Der Server kann es. `<NULL>` heißt: nein.

```sh
for h in gymdeck.netvrkit.de immich.netvrkit.de id.netvrkit.de ghcr.io github.com api.pushover.net; do
  echo "$h: $(openssl s_client -connect $h:443 -servername $h -groups X25519MLKEM768 </dev/null 2>&1 | grep Negotiated)"
done
```

`gymdeck.netvrkit.de` liefert erst ein Ergebnis, wenn der NetBird-Service angelegt ist.
Was das iPhone tatsächlich aushandelt, sieht nur der Proxy.

NetBird-Versionen prüfen: `docker exec netbird netbird status` auf mgmt01, auf dem VPS die Image-Versionen.

## Quellen
- [NetBird: Post-Quantum Key Exchange](https://docs.netbird.io/client/post-quantum-key-exchange)
- [NetBird iOS, Pull Request #281](https://github.com/netbirdio/ios-client/pull/281)
- [Go 1.27 Release Notes](https://go.dev/doc/go1.27)
- [Traefik: TLS-Algorithmen](https://doc.traefik.io/traefik/security/tls-algorithms/)
