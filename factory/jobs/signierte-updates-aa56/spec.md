# Betrieb 20a: Modul-Images per Digest aus dem Katalog und Modul-Update mit Vorher-Backup und Rückweg
## Ziel
Heute installiert der Supervisor `<image>:<version>` und hält nur fest, welchen Digest der Tag beim ersten Pull hatte. Wer den Tag in der Registry verschiebt, bestimmt also, welcher Code beim Verein startet. Ein Update lehnt der Supervisor ab (`update_not_supported`). Nach diesem Job sind die Images der Katalog-Module auf einen Digest festgelegt, der im signierten Release mitkommt. Die Administration kann ein Modul mit `vos-supervisor update <id>` auf die Katalog-Version bringen: vorher verschlüsseltes Backup, danach Startprüfung, bei Fehler Rückweg auf die alte Version.

## Umfang
- **Vertrauenskette (Annahme, siehe Offene Fragen):** Die Festlegung kommt aus dem `.deb`, dessen `SHA256SUMS` schon mit `ssh-keygen -Y sign` signiert ist (#30). Der Katalog unter `/usr/share/vereinos/catalog` gehört root und wird schon heute streng geprüft. Es kommt also keine neue Kryptografie und keine neue Abhängigkeit dazu. Signaturen an den Images selbst (cosign) gibt es noch nicht.
- **Pin-Datei im Repository:** `packaging/module-images.json` mit `{"<id>": {"version": "YYYY.M.N", "digest": "sha256:<64 hex>"}}`. Der Digest ist der des Multi-Arch-Index. Er wird von Hand per PR eingetragen, nachdem das Image veröffentlicht ist (wie die Digests der Build-Images). Es ist eine zentrale Datei und liegt bewusst nicht unter `modules/<id>/` (der parallele Job ändert `modules/chat`). Solange ein Image fehlt, fehlt auch sein Eintrag.
- **`packaging/build-deb`:** schreibt je Modul mit Eintrag `catalog/<id>/image.json` (`0644`, root) mit `version` und `digest`. Bricht ab, wenn die `version` nicht der in `module.json` entspricht.
- **Wächter-Test** (neben `packaging/digest_test.go`): Die Datei ist gültiges JSON, jede ID ist ein Modul unter `modules/`, jede Version entspricht dem Manifest, jeder Digest passt auf `^sha256:[0-9a-f]{64}$`, und es gibt keine unbekannten Felder.
- **Katalog lesen (`core/internal/supervisor/catalog.go`):** `image.json` wird mit denselben Prüfungen gelesen wie `module.json` (kein Symlink, Eigentümer, Rechte, höchstens 4 KiB). Ein `catalogEntry` bekommt dafür `pin`. Bei abweichender Version oder ungültigem Inhalt fällt der Eintrag weg und kommt mit der Art des Problems ins Log. Fehlt `image.json`, bleibt der Eintrag sichtbar, ist aber nur mit `--no-pull` installierbar (Entwicklung mit `--catalog modules` und lokal gebauten Images). Sonst endet der Auftrag mit dem neuen Code `not_pinned`.
- **Installieren mit Pin:** `serve`-Auftrag `install` und neu `vos-supervisor install --catalog-id <id>` ziehen `<image>@<digest>` statt des Tags und prüfen den Repo-Digest danach wie heute `--digest`. Bei Abweichung gibt es den Code `digest_mismatch`. `install --manifest` ohne Katalog bleibt wie bisher.
- **Neuer Befehl** `vos-supervisor update <id> [--catalog <ordner>] [--no-pull] [--allow-rootful] [--recipients <datei>] [--out-dir <ordner>] [--dir <ordner>]` und `vos-supervisor update <id> --rollback`. Neue Datei `core/internal/supervisor/update.go`, Ablauf:
  1. Sperrdatei nehmen. Das Modul muss installiert sein und im Katalog stehen. Sonst Exit-Code 2.
  2. Versionsvergleich numerisch nach `YYYY.M.N`. Ist die Version gleich und der Digest gleich, gibt es „up to date“ mit Exit-Code 0. Bei gleicher Version mit anderem Digest oder bei älterer Version: Exit-Code 2.
  3. `database`, `ingress` (Port, Pfad), `egress` und `permissions` müssen im neuen Manifest gleich sein. Sonst Exit-Code 2 mit „needs consent, not supported yet“. Neue Rechte brauchen eine Zustimmung im Kern (Später). Nur `resources` und `name` dürfen sich ändern.
  4. `docker info` muss rootless melden. Dann `docker pull <image>@<digest>` und der Digest-Vergleich, noch bevor das Modul angefasst wird.
  5. **Vorher-Backup** bei `postgres`/`sqlite` über den bestehenden `create`-Weg, ohne Rotation. Ohne Empfänger gibt es Exit-Code 2 mit dem Hinweis auf `vos-core backup keygen`. Eine Abkürzung ohne Backup gibt es nicht. Module ohne Datenbank brauchen kein Backup.
  6. `modules/<id>/previous/` (`0700`) bekommt `module.json`, `compose.json` und `state.json` der alten Version. Dann wird die Markierung `modules/<id>/update.json` (`0600`, mit alter und neuer Version und Backup-Datei) angelegt.
  7. Neue `module.json`, `compose.json` schreiben, `compose up -d --no-build`, warten wie bei `install` (30 s, `db` healthy, Relay). Zusätzlich darf der Container nach weiteren 10 s weder `restarting` sein noch einen höheren `RestartCount` haben.
  8. **Erfolg:** `state.json` neu schreiben (`installed_at` bleibt, dazu `updated_at`), Markierung löschen. `previous/` bleibt bis zum nächsten Update. Ausgabe: `Module <id> updated from <alt> to <neu>.`
  9. **Fehler** (auch nach `SIGTERM`, sonst beim nächsten `--rollback`): `compose stop`, die Dateien aus `previous/` zurückschreiben, das alte Image ist per Digest noch lokal vorhanden. Ohne Datenbank wird die alte Version gestartet, Ausgabe „rolled back“, Exit-Code 1. Mit Datenbank bleibt das Modul aus, weil die neue Version die Daten schon migriert haben kann. Die Ausgabe nennt die Backup-Datei und die beiden Befehle `vos-supervisor backup restore <datei> --identity -` und `vos-supervisor start <id>`. Exit-Code 1.
  - Solange `update.json` besteht, lehnen `start`, `install` und `update` (außer `--rollback`) mit Exit-Code 2 ab und nennen `update <id> --rollback`.
- **Bestehender Code:** `install` meldet bei anderer Version oder anderem Digest weiter `update_not_supported`, nennt aber jetzt `vos-supervisor update <id>`. `list` zeigt `updating`, solange `update.json` besteht.
- **Doku:** `docs/supervisor.md` bekommt den Abschnitt „Update“, die Befehlsübersicht und den Katalog-Abschnitt (Pin). In `docs/installation.md` wird der Satz zu #20 zum Modul-Update angepasst. `CONTRIBUTING.md`: Pin eintragen.
- **Keine Migration** (der Supervisor hat keine Datenbank). 0037 bleibt frei.

## Nicht im Umfang
- Update über Oberfläche und Socket (`POST /v1/jobs` mit `update`, `update_available` in `GET /v1/catalog`, Recht, Prüfprotokoll).
- Automatisches Vorher-Backup beim Update des Kerns (`.deb`), `allowed_signers` im `.deb`, Prüfen von Signaturen in Go.
- Signaturen an Images (cosign/sigstore), Module Dritter, Katalog aus dem Netz, automatische Updates, Updates mit geänderten Rechten.
- Transport Test → Produktion mit Rollback (#19).

## Akzeptanzkriterien
1. Tabellentest `readCatalog`: Ein Eintrag mit gültiger `image.json` hat seinen Pin. Bei Symlink, falschem Eigentümer, Versionsabweichung, Digest mit falschem Format oder unbekanntem Feld fällt er weg, und das Log enthält keinen Inhalt.
2. Mit Pin (Fake-Docker wie in den bestehenden Tests) wird `docker pull` mit `<image>@sha256:…` aufgerufen, nie mit dem Tag. Weicht der Digest nach dem Pull ab, endet der Auftrag mit `digest_mismatch`, und Compose wird nicht gestartet.
3. Ohne `image.json` und ohne `--no-pull` endet ein Katalog-Install mit `not_pinned`, mit `--no-pull` läuft er wie heute.
4. Der Wächter-Test schlägt fehl bei abweichender Version, bei unbekannter Modul-ID und bei einem Digest im falschen Format. `build-deb` legt `image.json` nur für eingetragene Module an (Test in `packaging_test.go`).
5. `update`: „up to date“ gibt Exit-Code 0. Ältere Version, gleiche Version mit anderem Digest oder geänderte `permissions`/`egress`/`ingress`/`database` geben Exit-Code 2, ohne Pull, Backup oder Compose-Aufruf.
6. `update` eines `sqlite`- und eines `postgres`-Moduls ohne Empfängerdatei: Exit-Code 2, nichts geändert.
7. Erfolgreiches Update (Fake-Docker): Die Reihenfolge ist Pull, Backup, `previous/`, Markierung, `compose up`, Startprüfung. Danach hat `state.json` die neue Version und den neuen Digest, und die Markierung ist weg.
8. Die neue Version startet nicht. Ohne Datenbank laufen danach wieder die alten Dateien und das alte Image, Exit-Code 1. Mit Datenbank bleibt das Modul aus, und die Ausgabe nennt die Backup-Datei und den Restore-Befehl.
9. Nach einem simulierten Abbruch zwischen Schritt 6 und 8 lehnen `start` und `update` ab. `update --rollback` stellt den Zustand aus Fehlerfall 8 her.
10. Integrationstest mit echtem Docker (Build-Tag wie die bestehenden `integration_*`): Zwei lokal gebaute Versionen eines Testmoduls mit `sqlite`. Das Update gelingt, und eine absichtlich nicht startende dritte Version wird zurückgerollt.
11. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Der Pin kommt nur aus der root-eigenen Katalogdatei, also aus dem signierten Paket, nie vom Kern und nie über den Socket. Ein übernommener Kern kann weder Version noch Digest wählen.
- Das Vorher-Backup ist age-verschlüsselt wie jedes Modul-Backup (Empfänger aus `/etc/vereinos/backup-recipients.txt`). Unverschlüsselt bleibt nichts liegen. Es liegt im normalen Zielordner und läuft mit der Rotation dort aus (14 Tage, die 3 neuesten bleiben). Die Löschfrist richtet sich nach `docs/datenschutz/backup.md`.
- `previous/` und `update.json` enthalten keine personenbezogenen Daten und keine Geheimnisse. Secrets bleiben in `secrets/<id>` und werden nicht kopiert.
- Logs enthalten nur ID, Versionen, Digests, Dauer und Fehlerart, keine Ausgabe von `pg_dump` oder `docker cp`.
- Modulgrenzen: Ein Update ändert keine Rechte des Moduls. Änderungen an Rechten, Egress oder Ingress werden abgelehnt.

## Vorbild
YunoHost `app upgrade`: Vorher-Backup, bei Fehler Restore und ein klarer Hinweis. Wir übernehmen den Ablauf, spielen das Backup aber nicht automatisch ein, weil die Identität nie auf dem Server liegt. Home Assistant: Add-on-Updates mit optionalem Backup und Images per Digest (dort zusätzlich signiert).

## Später
- 20b: Update über Socket und Oberfläche (`update_available`, Auftrag `update`, Recht `core.modules.manage` mit frischer Bestätigung, Prüfprotokoll, Assistent mit „Später“/„Jetzt nicht“).
- 20c: automatischer Rückweg auch mit Daten ohne Identität (lokaler Schnappschuss: `CREATE DATABASE … TEMPLATE` bzw. Kopie des Volumes).
- 20d: Vorher-Backup von Kern und Modulen im `preinst` des `.deb`, `allowed_signers` im Paket.
- Änderungen an Rechten beim Update mit Zustimmung im Kern, Signaturen an Images und Module Dritter (siehe Offene Fragen).

## Offene Fragen
(Betrifft 20b ff., nicht diesen Job. 20a lässt sich mit der Annahme oben bauen.)
1. **Wie Images signiert werden.** Empfehlung: vorerst keine eigene Image-Signatur, sondern der Digest-Pin im signierten Release (dieser Job). Für Updates ohne neues `.deb` später einen eigenen signierten Katalog (`catalog.json` + `ssh-keygen -Y sign`, Namensraum `vereinos-catalog`, gleicher `allowed_signers`). Die Prüfung in Go geht mit `golang.org/x/crypto/ssh`: kein neues Go-Modul, `x/crypto` ist schon direkt eingebunden. Alternative: cosign/sigstore. Das bringt eine große neue Lieferkette und den Transparenz-Log als Abhängigkeit mit, ist aber Standard für OCI.
2. **Module Dritter.** Empfehlung: nur mit eigener Zeile in `allowed_signers` (eigener Namensraum je Anbieter), die die Administration bewusst einträgt. Alternative: Der Maintainer signiert geprüfte Fremd-Module mit (er haftet für fremden Code).
