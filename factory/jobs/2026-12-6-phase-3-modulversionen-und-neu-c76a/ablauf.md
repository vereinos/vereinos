# Ablauf bis zum Release 2026.12.6

Stand 2026-12-17. „Agent“ = Claude darf das ohne weiteres Ja (nichts wird veröffentlicht, kein Schlüssel). „Nur Maintainer“ = Schlüssel, Token, VM, Tag, Upload oder ein ausdrückliches Ja. Quellen: `docs/installation.md` (Release bauen, Modul-Images, Signieren), `docs/abnahme-debian-vm.md`, `CONTRIBUTING.md` (Modul-Image festlegen, Katalog signieren), `scripts/release`, `scripts/release-sign`, `scripts/catalog-sign`.

## Kurz vorweg: Was geht ohne Veröffentlichung?

| Abnahme-Teil | vor Veröffentlichung möglich? | Grund |
|---|---|---|
| Frische Installation per `install.sh` + `.deb` (scp) | ja | `docs/abnahme-debian-vm.md` Schritt 3 |
| Frische Installation per `get.sh` | **nein** | `get.sh` lädt Paket, `SHA256SUMS`, `.sig` von `github.com/…/releases/download/v2026.12.6/` und `allowed_signers` vom Tag `v2026.12.6` (`packaging/get.sh`, Zeilen 187–195). Braucht Tag, Signatur und Upload. |
| Update 2026.12.5 → 2026.12.6 per `apt-get install ./…deb` | ja | Paket per scp |
| Update per Kern-Update im Browser (`vos stand apply`) | **nein** | lädt signierte Dateien von `release_url` |
| **Modul installieren / aktualisieren** | **nein** | siehe unten |
| SDK per `go get vereinos.org/vereinos/sdk@v1.202612.0` | ja, sobald der SDK-Tag auf GitHub liegt | |

**Modul installieren ohne veröffentlichte Images geht mit dem echten Paket nicht.** `vos-supervisor.service` startet `serve` ohne `--no-pull`; der Supervisor zieht jedes Katalog-Modul als `ghcr.io/vereinos/vereinos-<id>@<digest>` (Pin aus `image.json`). `scripts/release --no-publish` pusht nichts, und seine OCI-Archive liegen nur im Arbeitsordner, den das Skript beim Beenden löscht. Ein per `docker load` eingespieltes Image hätte keinen Repo-Digest (→ `digest_mismatch`), und die Image-Adresse ist im Manifest fest auf ghcr.io (Registry-Spiegel gibt es nur für docker.io). Mit dem `--no-publish`-Paket endet „Modul hinzufügen“ deshalb mit „Version gibt es (noch) nicht“ (`image_not_found`); das prüft immerhin den Fehlerweg. Die einzige Ausweichlösung wäre die Entwicklungsumgebung (`vos-supervisor serve --catalog modules --no-pull`, lokal gebaute Images, `docs/supervisor.md`); die prüft aber nicht den Release-Weg. **Empfehlung:** Die Images vor der VM-Abnahme veröffentlichen (Schritt 6). Die neuen Tags sind dann zwar öffentlich, aber kein Paket und kein Katalog verweist auf sie, bis 2026.12.6 hochgeladen ist. Nachteil: Ein veröffentlichter Tag wird nie verschoben; findet die Abnahme einen Modulfehler, steigt dessen Version (z. B. 2026.12.1) und Schritte 6–8 laufen erneut.

## Reihenfolge

1. **Agent:** Diesen Job mergen (`factory/tools/merge-job`). Danach keine Fabrik-Jobs mergen, die `modules/<id>/` oder eine Bau-Eingabe aus `modules/<id>/Dockerfile.inputs` ändern, bis der Tag steht.
2. **Agent:** SDK-Tag prüfen: `git ls-remote github refs/tags/sdk/v1.202612.0` muss `6409bbe99…` zeigen. Fehlt er auf GitHub: **nur Maintainer** pusht ihn. Danach im Scratch-Ordner ein fremdes Testprogramm (`go mod init example.test/probe`, `go get vereinos.org/vereinos/sdk@v1.202612.0`, `import _ "vereinos.org/vereinos/sdk/vosauth"`, `go build`). Abnahmepunkt „fremdes Programm lädt das SDK über vereinos.org“.
3. **Agent:** Entwurf `dist/RELEASE-NOTES-2026.12.6.md` aus `CHANGELOG.md`: oben „Bitte die Imkerei aktualisieren …“, Modulversionen, „2026.12.5 ist überholt“, der Hinweis für die Untergrenze („Installationen unter 2026.12.6: erst den Kern aktualisieren, dann den Katalog einspielen“, `CONTRIBUTING.md`, Untergrenze anheben), Platz für das Abnahme-Protokoll. Dem Maintainer zeigen.
4. **Agent:** Probelauf auf sauberem `main`: `./scripts/release --no-publish 2026.12.6` → `dist/2026.12.6-unpublished/`. Optional zweiter Lauf und `diff` der beiden `SHA256SUMS` (Reproduzierbarkeit). Nichts davon signieren oder weitergeben.
5. **Nur Maintainer – VM-Abnahme Teil A (ohne Images):**
   - a) Update-VM: frische Debian-13-VM mit dem öffentlichen `get.sh` von **v2026.12.5**, Einrichtung, Backup-Schlüssel, alle fünf Module 2026.11.x installieren, Testdaten (Imkerei mit Stand und Karte). Diese VM bleibt für Teil B; vorher Snapshot.
   - b) Paket aus `dist/2026.12.6-unpublished/` per scp, `sudo apt-get install ./vereinos_2026.12.6_amd64.deb` (`docs/abnahme-debian-vm.md` Schritt 10): Backup vor dem Update, Daten da, Imkerei-Karte leer (erwartet), Module bieten „Auf 2026.12.0 aktualisieren“ an; das Update endet mit `image_not_found` (erwartet). Danach Snapshot zurücksetzen.
   - c) Frische VM per `install.sh` + `.deb` aus `-unpublished` (Schritte 3–7): Einrichtung, Grundfunktionen.
6. **Nur Maintainer – Ja zu „Images veröffentlichen“**, dann `docs/installation.md`, „Modul-Images veröffentlichen“ Schritte 1–3: Tagestoken, `docker login ghcr.io`, `./scripts/release 2026.12.6` auf `main` (Commit X). Alle fünf Zeilen `<id>: ghcr.io/vereinos/vereinos-<id>:2026.12.0`, am Ende „module pins differ … take over by pull request“. Schritt 4 (öffentlich stellen) entfällt, die Pakete sind seit 2026.12.5 öffentlich. Schritte 5–6: abmelden, Prüfschleife mit `release=2026.12.6` (alle `ok`), Token löschen.
7. **Agent:** Pins übernehmen per Pull Request (Schritt 7 dort): Branch `release-pins-2026.12.6`, `cp dist/2026.12.6/module-images.json packaging/module-images.json`, `./scripts/check`, `factory/tools/land release-pins-2026.12.6`. Dieser Commit Y ändert keine Bau-Eingabe der Module.
8. **Agent:** Neubau auf Y: `./scripts/release 2026.12.6`. Ohne Anmeldung möglich, weil die Images schon da sind: je Modul „already published with this digest“, kein Push, keine Meldung „pins differ“. `BUILDINFO` nennt Commit Y. (Weicht ein Digest ab, bricht das Skript ab: dann nicht weiter, Ursache suchen.)
9. **Nur Maintainer – VM-Abnahme Teil B (mit Images), aus `dist/2026.12.6/`:**
   - a) Update-VM aus Schnappschuss von 5a: Paket installieren, dann jedes Modul im Browser auf 2026.12.0 aktualisieren; Imkerei verlangt die Zustimmung zu den Browser-Zielen, danach Karte und Adresssuche wieder da. Daten aller Module vollständig.
   - b) Frische VM per `install.sh` + `.deb`: Modul installieren nach `docs/abnahme-debian-vm.md` Schritt 8 (mindestens Finanzen mit PostgreSQL und Imkerei mit `browser_origins`), Schritt 9 Backup, Schritt 11 Neustart.
   - Ergebnis je Schritt an den Agenten; **Agent** trägt es in die Release-Notizen ein.
10. **Nur Maintainer:** Freigabe von Release und Signatur.
11. **Nur Maintainer:** `./scripts/release-sign 2026.12.6` → `dist/2026.12.6/SHA256SUMS.sig`.
12. **Nur Maintainer:** Tag `v2026.12.6` auf Commit Y setzen und pushen (Regel „Tags unveränderlich“).
13. **Nur Maintainer:** GitHub-Release `v2026.12.6` mit allen Dateien aus `dist/2026.12.6/` plus `SHA256SUMS.sig` als **Pre-release** (Vorabversion) anlegen, nicht „Latest“. `v2026.12.5` bleibt „Latest“ und noch ohne Hinweis „Überholt“.
14. **Agent:** Nach dem Upload ohne Server prüfen: `SHA256SUMS`, `.sig` und `allowed_signers` vom Tag laden, `ssh-keygen -Y verify` und `sha256sum -c` wie im ausführlichen Weg der Installationsanleitung.
15. **Nur Maintainer – Abnahme Teil C (geht erst jetzt):** frische VM mit `curl -fsSL https://github.com/vereinos/vereinos/releases/download/v2026.12.6/get.sh | sh`; auf einer weiteren 2026.12.5-VM das Kern-Update im Browser (`vos stand apply`, Rückweg). Ein Fehler hier wird 2026.12.7, der Tag bleibt.
15a. **Erst wenn Teil C bestanden ist:** Nur Maintainer: Release `v2026.12.6` auf „Latest“ stellen (Pre-release abwählen) und bei `v2026.12.5` oben „Überholt durch 2026.12.6“ ergänzen. Agent: Installationsbefehle in `README.md` und `docs/installation.md` per Pull Request auf 2026.12.6 umstellen. Vorher bleiben sie auf 2026.12.5 (Entscheidung Maintainer 2026-12-17). Geprüft: Das Kern-Update im Browser lädt `<release_url>/v<version>/…` mit der gewünschten Version und sucht nicht nach „Latest“; eine Vorabversion lässt sich damit testen.
16. **Agent:** Pull Request „Untergrenze anheben“: `packaging/catalog-floor` = `2026.12.6 <git rev-parse 'v2026.12.6^{commit}'>`, `TestCatalogFloor`, „zurzeit 2026.11.14“ in `docs/installation.md`, `docs/supervisor-schnittstelle.md`, `CONTRIBUTING.md`; Backlog-Zeile abhaken.
17. **Nur Maintainer, optional:** signierter Katalog (`./scripts/catalog-sign dist/vereinos-catalog.json` aus frischem Klon außerhalb der Fabrik, nach 16). Für 2026.12.6 **nicht nötig**: Das Paket bringt dieselben Pins im Paket-Katalog mit, und 2026.12.5-Server können einen Katalog mit `contract` ohnehin nicht lesen. Sinnvoll erst bei der nächsten Modulversion zwischen zwei Releases.
18. **Agent:** `factory/stand.md`, Backlog und Merkzettel nachführen; geparkten Finanzen-Job auf die neuen Pfade hinweisen.

## Nachträge aus dem Code-Review (gelten vor den Schritten oben)

- Remote für GitHub ist immer `github` (nicht `origin`): Schritt 12 `git push github v2026.12.6`, vor Schritt 16 `git fetch github tag v2026.12.6`.
- Schritte 4, 6, 8: `scripts/release` braucht einen sauberen Arbeitsbaum; `factory/backlog.md` und `factory/board.json` vorher committen (oder in einem frischen Klon bauen).
- Schritt 13: Im Text der Vorabversion oben „Noch in der Abnahme, bitte nicht installieren“; in Schritt 15a entfernen.
- Schritt 15: Das Kern-Update im Browser braucht eine Stand-Datei mit Zielversion 2026.12.6; dabei auch den Rückweg auf die vorige Version prüfen. Die genauen Klicks vor dem Test aus der Doku zusammenstellen.

## Protokoll

- 2026-12-17, Teil A (b), lokale VM `vereinos-abnahme` (Debian 13, ohne Domain): Update 2026.12.5 → 2026.12.6 per Paket bestanden. Sicherungen vor dem Update (Kern, 5 Module), Dienste und Module laufen, Audit intakt, Anmeldung mit Sicherheitsschlüssel, Testeinträge da, 5 Modul-Updates angeboten, Imkerei-Karte und Adresssuche leer (erwartet), Datenschutz-Hinweis beim Anbieter sichtbar.
- Schnappschüsse: `vor-update-2026.12.6`. Offen: Teil A (c) Neuinstallation (Hetzner), Teil B, Teil C.
- 2026-12-17: Images 2026.12.0 veröffentlicht (ohne Anmeldung ladbar, Digests stimmen). Teil B (a) bestanden: alle fünf Module auf 2026.12.0 aktualisiert, laufen, Daten da; Imkerei: Karte und Adresssuche wieder da. Die .deb aus dem Veröffentlichungslauf sind byte-gleich mit dem getesteten Probe-Paket. Offen: Neuinstallation (A c / B b, Hetzner), Teil C.
