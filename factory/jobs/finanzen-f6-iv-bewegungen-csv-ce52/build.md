## Runde 1
Status: FERTIG
Commits: 5b45290f finanzen: CSV of the moves of a reserve (F6-iv)
(Vorher `git merge main --no-edit`: bereits aktuell auf 4e47e04f.)

Geändert:
- `modules/finanzen/internal/printout/reservemovescsv.go` (neu): `ReserveMovesCSV` (BOM, `;`, CRLF, Dezimalkomma, `csvText`, immer deutsch, Kopf `Jahr;Art;Betrag;Beschlossen am;Gremium;Nach Prüfvermerk eingetragen`, Zeile `;Stand;…` nur mit Bewegung) und `ReserveMovesCSVName` (erste 8 Zeichen der ID, sonst `x`).
- `…/printout/reservemovescsv_test.go` (neu): exakte Bytes mit Zuführung, Auflösung, beiden Gegeneinträgen, `after_audit`, Stand; nur Kopf ohne Bewegung (leer und nil); Name/Zweck/Fundstelle/Grund/`recorded_at` fehlen; Tabellentest Dateiname mit `/`, `"`, Leerzeichen, Umlaut, Großbuchstaben.
- `…/api/reserves.go`, `…/api/server.go`: Handler `getReserveMovesCSV` (Store.Reserve + writeCSV, ID aus dem Store-Ergebnis), eine Route `GET /api/reserves/{id}/moves.csv`, `RightRead` ohne `partial`.
- `…/api/reserves_test.go`: `TestReserveRights` um die Route erweitert (Routenzähler, 401/403 Teilkasse/ohne Recht, 200 lesen/lesen+abschließen, `text/csv`, 404 unbekannte ID; Lesen+Teilkasse 403 ergibt sich wie bei `reserves.csv` aus der Routenlogik – siehe Hinweis), `TestReserveAuditAndLogs` liest die neue Route (kein Prüfprotokoll, keine Namen/Beträge im Log), neuer `TestReserveMovesCSVRoute` (genaue Datei, `Content-Disposition` ohne Namen, nur Kopf ohne Bewegung).
- `web/finanzen/src/pages/reserve.tsx`: Komponente `Actions` mit „Bewegungen als CSV“ (outline, `Download`-Icon, nur bei `d.moves.length > 0`) neben „Drucken“, `saveFile`, Meldung `overview.csvDone`, Fehler über `ChangeError`; alles `print:hidden`, am Handy untereinander in voller Breite.
- `web/finanzen/src/lib/api.ts` (`reserveMovesCSV`), `lib/reserves.ts` (`reserveMovesCSVName`, gleiche Regel wie Go), `test/fake-server.ts` (Route moves.csv).
- `locales/de.json`/`en.json`: `reserve.csv` „Bewegungen als CSV“ / „Moves as CSV“; Chip `reserves.afterAudit`/`afterAuditHelp` gekürzt auf „nach Prüfung eingetragen“ / „recorded after audit“.
- `web/finanzen/src/reserve.test.tsx`: Knopf mit/ohne Bewegung, Aufruf und Dateiname, Meldung, nichts in localStorage, en, Dateiname-Regel, Teilkasse ohne Knopf; Chip-Texte angepasst.
- `web/e2e/flows/finanzen/ruecklagen.spec.ts`: Download auf der Verlaufsseite (Dateiname, Meldung, Inhalt über `pageFetch` ohne Name/Zweck/Fundstelle/Grund), Foto „Rücklage Verlauf CSV“; Kommentar zum Chip-Wortlaut. Kein `route.fetch`, keine Zeitlimits geändert.
- `docs/hilfe/{de,en}/finanzen-ruecklagen-verlauf.md`: Absatz zum Knopf unter `#verlauf`, Chip-Wortlaut, CSV-Spalte im Abschnitt `#nach-pruefung` (je 30 Zeilen); `finanzen-ruecklagen.md` de/en: zitierter Chip-Wortlaut (58 Zeilen).
- `docs/finanzen-verfahren.md` Abschnitt 15: Absatz „Bewegungen als CSV“, Routentabelle, Chip-Wortlaut; Änderungsverzeichnis 2026.11.58.
- `modules/finanzen/module.json`, `README.md`: Version 2026.11.58, Kopf-Eintrag F6-iv, API-Zeile, Seitenbeschreibung, Chip-Wortlaut.

Prüfungen: `./scripts/check` – grün („✓ all checks passed“, `# skipped 0`). `./scripts/browsercheck --module finanzen` auf dem committeten Stand – Exit 0, 92/92 grün, Bericht `.cache/browsercheck/20261201T092622Z`. Keine fremden Zeitlimit-Fehler.

Fotos (relativ zu WT, Ordner `.cache/browsercheck/20261201T092622Z/screenshots/finanzen/ruecklagen/<projekt>/rucklagen/`, Projekte `mobile-hell`, `mobile-dunkel`, `desktop-hell`):
- Verlaufsseite mit Knopf und Meldung: `08-rucklage-verlauf-csv.png`
- Chip im Verlauf: `09-rucklage-verlauf-kennzeichen.png` (bei 360 px zweizeilig)
- Chip in der Liste: `11-rucklagen-kennzeichen.png`

Entscheidungen der Spec (übernommen): Betrag positiv, Richtung in „Art“, Zeile „Stand“ statt neuer Summe (keine Überlaufprüfung nötig); „Beschlossen am“ = `decided_on`, kein Eintragstag; Dateiname aus den ersten 8 Zeichen der UUID; alle Jahre ohne Filter; Chip-Text gekürzt, Anker `#nach-pruefung` und seine Überschrift bleiben.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Gremium „OTHER“ heißt in der CSV „anderes Gremium“ (vorhandenes `bodyName` aus `budget.go`), nicht „Sonstiges“ wie in der Klammer der Spec: so steht es identisch in Oberfläche (`de.json`), Haushaltsplan-Druck und Haushalts-CSV. Die Spec verlangt den „deutschen Namen des festen Werts“; eine zweite Bezeichnung für denselben Wert wäre widersprüchlich.
- Reihenfolge der Zeilen = `ReserveDetail.Moves` aus dem Store (im API-Test sichtbar: Gegeneintrag nach der späteren Zuführung); keine eigene Sortierung.
- Lesen+Teilkasse: In `TestReserveRights` erhält `mixed` (lesen+teilkasse) bei allen Leserouten 200 – das ist das bestehende Verhalten von `reserves.csv` und `GET /api/reserves/{id}` (Teilkasse wird nur allein gesperrt). „403 wie bei reserves.csv“ in AK 3 ist damit für „Teilkasse allein“ erfüllt; die Route verhält sich exakt wie `reserves.csv`.
- Altwortlaut „nach dem Prüfvermerk eingetragen“ bleibt nur in historischen Einträgen (Änderungsverzeichnis 2026.11.54, README-Kopf F6-iii, `factory/backlog.md`) und als Fließtext in `finanzen-ruecklagen.md` Z. 55 (Satzbau „wenn eine Bewegung … nach dem Prüfvermerk eingetragen wurde“, kein Chip-Zitat); `git grep` geprüft.
- Konflikte mit .56/.57 erwartet nur in `module.json`, README-Kopf, Änderungsverzeichnis und `server.go` (eine Zeile).

## Vor dem Merge
Status: FERTIG
Commits: 03502463 finanzen: set version 2026.11.56, clarify sub cash access and CSV amounts
Geändert:
- `modules/finanzen/module.json`, README-Kopf, Änderungsverzeichnis `docs/finanzen-verfahren.md`: Version 2026.11.58 → 2026.11.56 (dieser Job mergt direkt nach 2026.11.55); `git grep 2026.11.58` leer.
- `docs/finanzen-verfahren.md`, Zeile F6-iv: „Teilkasse nie“ → „Teilkasse ohne `finanzen.lesen` nie“ (Security-Review). Weitere Stellen geprüft (`git diff main...HEAD`): README und Hilfe de/en führen die ungenaue Formulierung nicht neu ein („für Teilkassen gesperrt“ im README ist Bestand aus F6-iii, nur Nachbartext geändert).
- `docs/hilfe/{de,en}/finanzen-ruecklagen-verlauf.md`: ein Satz, dass die Beträge der Bewegungen in der CSV immer positiv stehen und die Richtung in der Spalte „Art“ (UX-Review niedrig); je 30 Zeilen.
Prüfungen: ./scripts/check auf dem committeten Stand – grün („✓ all checks passed“, `# skipped 0`). Browsercheck nicht nötig, kein Oberflächencode geändert.
