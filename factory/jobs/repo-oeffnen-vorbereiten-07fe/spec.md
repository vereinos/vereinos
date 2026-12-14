# Repository öffnen: Doku aufräumen, Weg für Beitragende, Beispiel-Domains

## Ziel
Das Codeberg-Repository wird öffentlich. Wer es dann zum ersten Mal liest, stößt auf tote Links, veraltete Versionsnummern, interne Abnahmeprotokolle mit Fabrik-Job-IDs und Hardware des Maintainers, einen Widerspruch zum Release-Upload und Beispiel-Domains, die echten Dritten gehören. Danach sind README, CONTRIBUTING, SECURITY und die Installationsanleitung für Fremde stimmig, und Beispiele verweisen nur auf reservierte Domains.

## Umfang
Nur Doku, Locale-Texte und Test-Eingaben; kein Verhalten ändert sich, keine Migration.

1. **Tote Links:** In `SECURITY.md` (Z. 32) `docs/supervisor.md#signierter-katalog` → `docs/supervisor-schnittstelle.md#signierter-katalog`. In `CONTRIBUTING.md` die Textverweise „`docs/supervisor.md`, Katalog“ (Z. ~201) und „`docs/supervisor.md`, Signierter Katalog“ (Z. ~221) auf echte Links nach `docs/supervisor-schnittstelle.md#katalog` bzw. `#signierter-katalog` umstellen.
2. **`docs/installation.md` entrümpeln:**
   - Beispielversionen `2026.10.0`/`2026.11.0` in Fließtext und Befehlen durch `<version>` ersetzen (bei „z. B.“ im Abschnitt „Schritt für Schritt“: `2026.12.3`). Die Zeile `v=<version>` in den beiden sh-Blöcken unter „## Schritt für Schritt“ und „## Update“ bleibt exakt so, ebenso beide Überschriften (`packaging/guide_test.go` liest sie).
   - Den Absatz „**Noch von Hand auf der Test-VM zu prüfen:** …“ (Z. ~213) aus der Anleitung entfernen; die Prüfpunkte wandern als eigener Schritt „Update mit Backup prüfen“ in `docs/abnahme-debian-vm.md`. Der Satz davor (was automatisch geprüft ist) bleibt.
   - Abschnitt „## Abnahme“: alle datierten Protokolle (Container/VM mit Job-IDs, Hypervisor, CPU, „Dabei gefunden und behoben“, „Noch offen“) streichen. Überschrift bleibt (Anker `#abnahme` wird verlinkt) mit 2–3 Sätzen: was automatisch geprüft wird (`scripts/release`: lintian, `check-units`, `guide_test`), dass vor jedem Release die Checkliste [Abnahme auf einer Debian-13-VM](abnahme-debian-vm.md) läuft und das Ergebnis in den Release-Notizen steht.
   - Z. ~350 „Noch nicht enthalten: … Upload der Pakete auf Codeberg …“: „Upload“ aus der Liste nehmen und stattdessen sagen, dass `scripts/release` nichts hochlädt und der Maintainer die Dateien aus `dist/<version>/` nach dem Signieren als Codeberg-Release zum Tag `v<version>` veröffentlicht (genau die URLs aus den Installationsschritten).
   - „Abnahme (Maintainer)“ im Abschnitt Modul-Images bleibt (Ablauf, keine persönlichen Daten).
3. **`docs/abnahme-debian-vm.md`:** Job-ID `debian-paket-ad94` aus Z. 3 entfernen; Z. ~209 „in Installation, Abnahme eintragen“ → „in den Release-Notizen festhalten“, Fehler als Codeberg-Issue (nicht `factory/backlog.md`). Neuer Schritt aus Punkt 2.
4. **`CONTRIBUTING.md` umbauen:** Direkt nach der Einleitung ein neuer Abschnitt `## Beitragen` (≤ 15 Zeilen): Issue lesen/anlegen, auf Codeberg forken, klonen, Branch anlegen, `./scripts/check` grün, Commit-Nachrichten auf Englisch, Pull Request gegen `main` auf Codeberg; Beiträge stehen unter EUPL-1.2; Sicherheitslücken nach `SECURITY.md`; Claude Code ist erlaubt, aber nicht nötig. Die bisherigen Abschnitte „Claude Code im Team“ und „Ablauf“ kommen unter eine neue Überschrift `## Maintainer und Softwarefabrik` (als `###`). Alle Überschriften, auf die verlinkt wird (`#images-per-digest`, `#katalog-signieren`, `#modul-image-festlegen`, `#neues-modul`, `#lizenzhinweise-der-fremdteile`, `#module-mit-oberfläche-unter-docker-desktop`), behalten ihren Text.
5. **`README.md`:** Im Abschnitt „Installation“ ein Satz: Installierbar ab Release **2026.12.3**, dem ersten veröffentlichten; ältere Versionsnummern gab es nur intern (eine 2026.12.0 erscheint nicht). Im Abschnitt „Mitmachen“ auf `CONTRIBUTING.md#beitragen` verweisen.
6. **Beispiel-Domains** (Bestand per `git grep` außerhalb `factory/`: 7 Stellen, keine Snapshots, Fixtures oder `sdk/testdata` betroffen):
   - `web/app/src/locales/de.json`: `[geschwärzt]` → `name@example.org`; `verein.de` (Z. 1108, 1115) → `verein.example`. `en.json`: `myclub.org` (Z. 1108, 1115) → `myclub.example`. Andere Sprachen haben diese Schlüssel nicht.
   - Tests: `core/cmd/vos-core/mail_wiring_test.go` `[geschwärzt]` → `a@example.org`; `core/internal/mail/http_test.go` `[geschwärzt]` (2×) → `y@example.org`; `core/internal/mail/mail_test.go` `"@x.de"` → `"@example.org"` (Adresse bleibt über der Längengrenze, Fall prüft weiter `CodeTooLong`).
   - Beibehalten: `example.net`/`.example`/`.test` (reserviert), `web.de` und Anbieter/Quellen wie `developer.datev.de` (echte Namen, keine Beispiele).

## Nicht im Umfang
- Alles unter `factory/` (auch der README-Link auf `factory/backlog.md` bleibt).
- `CLAUDE.md` (Beispiel `./scripts/release 2026.10.0`) und `.claude/`.
- Repository-Owner `oerm` in Clone-/Download-URLs – das ist die öffentliche Adresse, kein persönliches Datum.
- Inhaltliche Überarbeitung anderer Doku, ein Link-Checker, PR-Vorlagen unter `.forgejo/`.

## Akzeptanzkriterien
1. `git grep -n 'supervisor.md#signierter-katalog\|supervisor.md`, Katalog\|supervisor.md`, Signierter' -- SECURITY.md CONTRIBUTING.md` findet nichts; die neuen Links zeigen auf vorhandene Überschriften in `docs/supervisor-schnittstelle.md`.
2. `git grep -nE '2026\.1[01]\.[0-9]+|Ryzen|Cockpit|Noch von Hand|debian-paket-ad94|backup-timer-paket-e715|kern-update-rollback-f9af|Upload der Pakete' -- docs/installation.md docs/abnahme-debian-vm.md` findet höchstens den Hinweis „Neu nach 2026.11.6“ und die Katalog-Untergrenze `2026.11.14`; `## Abnahme` existiert noch.
3. `./scripts/check` ist grün, insbesondere `TestInstallGuide` in `packaging/guide_test.go` und die geänderten Mail-Tests.
4. `CONTRIBUTING.md` hat `## Beitragen` vor `## Arbeitsumgebung` mit Fork, Branch, `./scripts/check` und Pull Request auf Codeberg, und `## Maintainer und Softwarefabrik` mit den Fabrik-Teilen; alle sechs oben genannten Anker existieren weiter (Abgleich per `grep '^#'`).
5. `README.md` nennt 2026.12.3 als erste installierbare Version und verlinkt `CONTRIBUTING.md#beitragen`.
6. `git grep -nP 'beispiel\.de|\bb\.de\b|\bz\.de\b|@x\.de|\bverein\.de\b|myclub\.org' -- . ':!factory'` findet nichts.

## Sicherheit & Datenschutz
Keine Rechte- oder Datenänderung. Geänderte Texte enthalten keinen Namen, keine Hardware und keine sonstigen persönlichen Angaben des Maintainers („der Maintainer“ als Rolle ist erlaubt). Beispiel-Domains nur aus RFC 2606/6761 (`example.org/.com/.net`, `.example`, `.test`), damit keine Test- oder Hilfstexte echte Dritte adressieren. `SECURITY.md` ändert sich nur im Link (zweite Person laut CONTRIBUTING trotzdem nötig – im Review vermerken).

## Bedienung
Nur zwei Platzhaltertexte in `de.json`/`en.json` ändern sich; keine neuen Schlüssel, Quelle de + en bleibt vollständig.

## Später
- Release-Notizen-Vorlage für das Abnahmeergebnis (wo genau Abnahme-Ergebnisse veröffentlicht werden).
- Beispielversion in `CLAUDE.md` angleichen.
- PR- und Issue-Vorlagen unter `.forgejo/` für Fremde.
