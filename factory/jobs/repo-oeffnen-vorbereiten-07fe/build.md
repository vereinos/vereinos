## Runde 1
Status: FERTIG
Commits: 7b52e06f Prepare repository for opening: docs, contributing, example domains
Geändert:
- `SECURITY.md`: nur der Link auf `docs/supervisor-schnittstelle.md#signierter-katalog`.
- `CONTRIBUTING.md`: neuer Abschnitt `## Beitragen` (Issue, Fork, Branch, `./scripts/check`, Englisch, PR gegen `main`, EUPL-1.2, SECURITY.md, Claude Code optional); „Claude Code im Team“ und „Ablauf“ als `###` unter `## Maintainer und Softwarefabrik`; die zwei Textverweise auf `docs/supervisor.md` als Links auf `supervisor-schnittstelle.md#katalog` / `#signierter-katalog`.
- `README.md`: Satz zu 2026.12.3 als erster installierbarer Version; „Mitmachen“ verlinkt `CONTRIBUTING.md#beitragen`.
- `docs/installation.md`: Beispielversionen → `<version>` (z. B. `2026.12.3`), „Noch von Hand …“ entfernt, `## Abnahme` auf 2 Sätze gekürzt (lintian, check-units, TestInstallGuide; VM-Checkliste, Ergebnis in Release-Notizen), Upload-Satz ersetzt (scripts/release lädt nichts hoch, Maintainer veröffentlicht `dist/<version>/` als Codeberg-Release zum Tag `v<version>` unter den URLs der Installationsschritte). `v=<version>`-Zeilen und Überschriften unverändert.
- `docs/abnahme-debian-vm.md`: Job-ID raus, Versionen → `<version>`/`<neue version>`, neuer Schritt „10. Update mit Backup prüfen“ (die vier Prüfpunkte aus installation.md), bisheriger Schritt 10 → 11, Protokoll: Release-Notizen, Fehler als Codeberg-Issue. Den Satz „Ein Release auf Codeberg gibt es noch nicht“ durch „Die Abnahme läuft vor dem Release“ ersetzt, weil er nach dem ersten Release falsch wäre.
- `web/app/src/locales/de.json`, `en.json`: `name@example.org`, `verein.example`, `myclub.example`.
- `core/cmd/vos-core/mail_wiring_test.go`, `core/internal/mail/http_test.go`, `core/internal/mail/mail_test.go`: Test-Adressen auf `example.org` (Fall „sender too long“ jetzt 262 Zeichen, weiter `CodeTooLong`).
- `web/app/src/lib/desk.ts`: lokale Variable `b` → `byLang` in `deskText`, rein kosmetisch. Grund: Akzeptanzkriterium 6 (`\bb\.de\b`) traf sonst den Code `b.de` (Eigenschaftszugriff, keine Domain); die Spec zählte diese Stelle nicht mit. Kein Verhalten geändert.
Prüfungen: ./scripts/check – grün (erster Lauf rot durch Zeitüberschreitung in `role-edit-scoped.test.tsx` unter Last, nicht von dieser Änderung berührt; Wiederholung grün). Akzeptanz-greps 1, 2 und 6 geprüft: 1 und 6 leer, 2 nur „Neu nach 2026.11.6“ und `2026.11.14`.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- `SECURITY.md` ändert sich (nur Link); laut CONTRIBUTING braucht das eine zweite Person.
- Der neue VM-Schritt hat die Nummer 10, der alte wurde 11; es gab keine Verweise auf die Schrittnummer 10.
- Keine persönlichen Angaben in geänderten Texten; „der Maintainer“ nur als Rolle.

## Runde 2
Status: FERTIG
Commits: 6610a32b Polish texts for first-time readers after review
Geändert:
- web/app/src/locales/de.json – `verein.example.de` (2×) und `verein.example` in `desk.ip` (2×) → `verein.example.org`, reservierte Domain mit vertrauter Endung.
- web/app/src/locales/en.json – `myclub.example` in `desk.ip` (2×) → `myclub.example.org`.
- CONTRIBUTING.md – Punkt 4 nennt CLAUDE.md als Ort aller Konventionen für Menschen wie für Claude Code; unter „Images per Digest“ ein Satz, dass der Abschnitt samt „Modul-Image festlegen“ und „Katalog signieren“ vor allem den Maintainer betrifft. Überschriften und Anker unverändert.
- README.md – Klammer „(eine 2026.12.0 erscheint nicht)“ und der Satz zu internen Nummern gestrichen.
- docs/abnahme-debian-vm.md – Schritt 10: Einleitungssatz umgestellt („Automatische Tests prüfen das Backup … nur mit …“); Zielwert `sudo chmod 644 /etc/vereinos/backup-recipients.txt` ergänzt (0644 laut docs/backup.md, Z. 29/43/64, und keygen).
- docs/installation.md – „Neu nach 2026.11.6:“ aus der Überschrift des Absatzes „Umleitung auf `public_url`“ gestrichen; der Inhalt (Reverse-Proxy und `Host`-Header) bleibt, weil er für jedes Update hinter einem Proxy gilt. Kein Test und kein Anker hängt an dem Text (grep in packaging/*_test.go und docs/).
Prüfungen: auf Wunsch des Orchestrators nur gezielt – i18ncheck grün, `go test ./packaging/...` grün, vitest `domain-setup`, `app-shell`, `admin-modules` (53 Tests) grün. Volles `./scripts/check` macht der Orchestrator vor dem Merge.
Review-Punkte:
- code 1 / security 1 / ux 2 (`verein.example.de`): behoben.
- code 2 (chmod-Zielwert): behoben.
- code 3 (Umbenennung in desk.ts): laut Review so lassen.
- security 2 (Historie, Autorenfeld): keine Code-Änderung; Entscheidung des Maintainers vor dem Öffnen.
- ux 1 (`verein.example`/`myclub.example` in desk.ip): behoben.
- ux 3, 4 (CONTRIBUTING): behoben.
- ux 5 (README-Klammer): behoben.
- ux 6 (Satzbau Schritt 10): behoben.
- ux 7 („Neu nach 2026.11.6“): neutral gefasst, Absatz bleibt.
Hinweise für Reviewer: Testdaten mit `verein.example` (z. B. domain-setup.test.tsx, docs/installation.md `--domain verein.example`) bleiben unverändert; sie sind reserviert und nicht für Vorstände sichtbar bzw. Befehlsbeispiele. SECURITY.md in dieser Runde nicht angefasst.
