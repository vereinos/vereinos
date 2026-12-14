# Code-Review Runde 1
Prüfungen: ./scripts/check – nicht ausgeführt (laut Auftrag); laut build.md grün (inkl. `pnpm --filter @vereinos/e2e typecheck` und `unit`). Kein lokales Go/gofmt/node verfügbar, daher keine eigene Nachprüfung möglich.

## Befunde
1. [niedrig] `core/cmd/vos-testcore/testcore.go:316-330` – `discard` liest mit `io.CopyN(io.Discard, r.Body, maxDiscard)` höchstens 64 KiB und verwirft den Rest des Bodys nicht explizit; bei einem größeren Body bleibt ungelesener Rest im Stream, bevor der Handler mit 202 antwortet. Das entspricht der Spec („Body höchstens 64 KiB lesen und verwerfen“) und ist für ein Testwerkzeug unkritisch (Go schließt/drained die Verbindung bei Bedarf selbst) → kein Handlungsbedarf, nur zur Kenntnis.
2. [niedrig] Die Abweichung `probe -members-optional` (build.md) ist nachvollziehbar begründet und eng gefasst: nur für `--module chat` gesetzt, Imkerei bleibt unverändert, ein abgelehntes Secret bleibt weiterhin Exit 3. Das Zurückweisen von `--break-secret` für den Chat ist in Doku und Hilfetext klar erklärt (AK 7, Variante „Doku sagt ausdrücklich …“). Keine Einwände.

## Prüfung gegen die Akzeptanzkriterien (anhand Diff, Tests und build.md-Protokoll)
- AK1–3, AK6–9: durch tabellengetriebene Go-Tests (`TestNewChecksRights`, `TestRunEmptyRights`, `TestDiscard`, `TestStatusExitCode`, `TestProbeCmdArgs`, `TestBrowsercheckChat`) sowie die im build.md protokollierten Läufe abgedeckt; Tests prüfen Verhalten (Statuscodes, Inhalt der Antwort, Rechte-Validierung), nicht Implementierungsdetails.
- AK4 (Gegenprobe Konsole): laut build.md lokal durchgeführt und zurückgenommen, nicht im Diff enthalten – korrekt, da „nicht committen“ gefordert war.
- AK5 (keine 404/401-Warnungen in `module.log`): durch die neuen Attrappen `POST /api/v1/module/notifications` und `/counters` plausibel erfüllt, laut Protokoll bestätigt.
- Die E2E-Schritte (`grundablauf.spec.ts`, `steps.ts`) decken alle sechs in der Spec genannten Schritte ab, inkl. Tastaturnavigation nach WAI-ARIA APG „Menu Button“ und Rückkehr des Fokus nach Escape.
- Die Doku-Änderungen in `docs/browserpruefung.md` erfüllen die geforderten Punkte (Aufruf, Attrappen, Testperson ohne Rechte, Laufzeit, „Was nicht geprüft wird“, Ablauf-Tabelle, Fehlerzeile zu `--break-secret`, Anleitung für neue Module).

## Einfachheit, Stabilität, Ressourcen, Konventionen
- `discard` ist klein, zustandslos, ohne Logging personenbezogener Daten (entspricht CLAUDE.md „Personenbezogene Daten nie in Logs“); loggt nichts, speichert nichts.
- Keine neue Abhängigkeit, Standardbibliothek (`io`, `net/http`) reicht aus.
- `exitCode(membersOptional bool)` ist eine minimale, klar benannte Erweiterung ohne unnötige Abstraktion; Rückwärtskompatibilität der Imkerei bleibt per Tabellentest abgesichert.
- `scripts/browsercheck`: neue Logik im bestehenden `case $module`-Muster, `shellcheck disable=SC2086` korrekt begründet und auf die einzige Stelle begrenzt, an der Wortaufspaltung gewollt ist (leer oder ein Flag).
- Kommentare im Code erklären das Warum (z. B. warum `-rights` bei Modulen ohne `provides.rights` leer sein darf, warum `probe -members-optional` nötig ist) und sind auf Englisch, Doku auf Deutsch – entspricht CLAUDE.md.
- Keine Polling-Schleife neu eingeführt; die bestehende 60er-Probe-Schleife wird nur um die Bereit-Bedingung erweitert, kein zusätzliches Ressourcenrisiko.

Urteil: OK
