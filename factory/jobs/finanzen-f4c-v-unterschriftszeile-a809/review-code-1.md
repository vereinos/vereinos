# Code-Review Runde 1
Worktree .worktrees/finanzen-f4c-v-unterschriftszeile-a809, Commit 1d56022f.
Prüfungen: ./scripts/check – grün (Exit 0, "all checks passed"); ./scripts/browsercheck --module finanzen – grün (Exit 0, "Tests: 163 bestanden", "Durchgänge: Abläufe grün (Exit 0, 71 s) · Vorjahr grün (Exit 0, 85 s)", Summe 72/72 grün, je Projekt 18/18, Aufbau Vorjahr grün, Selbsttest erkannt; axe ungeprüft 36 nur als Hinweis).

## Befunde
1. [niedrig] web/finanzen/src/pages/closing.tsx:87 – Die Behauptung "keine zusätzliche Anfrage" stützt sich auf gleichen Query-Key und gleichzeitiges Einhängen von ClosingPage und YearView (beide im selben Commit, sobald `year` gesetzt ist); das stimmt nach Lesen des Codes. Kein Test zählt aber die Aufrufe von `GET /api/years/2025/closing`. → Optional: im Vitest `server.callsTo('GET', …/closing)` auf 1 prüfen, damit eine spätere Umstellung (z. B. YearView hinter anderer Bedingung) nicht still eine zweite Anfrage bringt.
2. [niedrig] web/finanzen/src/index.css:21-22 – Kommentarzeile ist länger als die übrigen (Umbruch uneinheitlich). → Beim nächsten Anfassen umbrechen.

Geprüft ohne Befund:
- ClubName nur bei `state === 'CLOSED'`, vor dem PageHeader; bei offenem Jahr kein Name (Vitest "printout of an open year", e2e). Hook liegt vor allen frühen Returns. Während des Ladens kein Name, danach erscheint er nur auf Papier (`hidden print:block`), also kein sichtbares Flackern.
- SignLine einmal, innerhalb des Nachweises als letztes Element (`nextElementSibling` null, bei zwei Abschlüssen weiter genau eine), nur im Druck (`hidden print:flex`), `break-inside: avoid` in index.css. PrintedAt trägt seine Druckklasse jetzt selbst. Kein toter Code.
- i18n: signPlace/sign in de und en vorhanden, beide genutzt, keine verwaisten Schlüssel; neutrale Wörter "Ort, Datum"/"Unterschrift" ohne Rolle, keine Prüferzeile.
- Tests: Vitest prüft Reihenfolge, Escaping, Fehlen ohne Namen (wartet auf /api/me, kein stilles Grün), Einzigkeit, Position; e2e prüft Lage unter dem Erklärsatz, Breite bei 360 px, Sichtbarkeit nur im Druck, Name über der Überschrift.
- Doku: Hilfe de/en, Verfahrensdoku (Änderungstabelle, Abschnitt Oberfläche), browserpruefung.md (zehn Tests) und README passend zum neutralen Wortlaut; Version 2026.11.34 in module.json und README. Kein Server-Code, keine Golden-Dateien im Diff.

Urteil: OK
