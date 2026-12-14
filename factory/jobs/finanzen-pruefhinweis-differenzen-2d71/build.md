## Runde 1
Status: FERTIG
Commits: 0e227c5e finanzen: audit page lists entries for review (hints) · f3e8e4b6 finanzen: section "Zur Durchsicht" on the audit page · bb7e6391 finanzen: help and procedure for audit hints, version 2026.11.75
Geändert:
- `modules/finanzen/internal/store/audithints.go` (neu) – Regeln `CASH_DIFFERENCE_CATEGORY` und `TRANSFER_BEFORE_COUNT`, `HintDays = 3`, `AuditHint`, eine SQL-Abfrage je Regel, Zusammenführen nach `chain_seq`, `AuditList` (≤ 1000).
- `modules/finanzen/internal/store/audits.go` – `AuditPage.Hints` (nicht `AuditFacts`), wird in `AuditPage()` berechnet; `auditFacts`/`digest`/Snapshot unverändert.
- `modules/finanzen/internal/store/audithints_test.go` (neu) – Tabellentests (a) und (b), Jahresgrenze, Übertragskorrektur, facts_sha256/Snapshot/Unterschreiben, Menge/Zeit.
- `modules/finanzen/internal/api/audithints_test.go` (neu) – API-Test (Recht, Vier-Augen an/aus, >1000, keine Personen/Texte, Log).
- `web/finanzen/src/pages/audit.tsx` – Abschnitt `hints` nach „Kassendifferenzen“, Komponente `DocNo` (Link nur mit `finanzen.lesen`), Stichprobe nutzt `DocNo`.
- `web/finanzen/src/types.ts`, `locales/de.json`, `locales/en.json`, `test/fake-server.ts` – Typ `AuditHint`, Feld `hints`, Texte de+en, leere Liste im Fake.
- `web/finanzen/src/audit.test.tsx` – vitest für den Abschnitt (de/en, Reihenfolge, zugeklappt, keine Fehlerfarbe, Link/Text, leer).
- `web/e2e/flows/finanzen-vorjahr/pruefung.spec.ts` – `SECTIONS` + `hints`, neuer Test „Zur Durchsicht Y-1“ (Fotos zugeklappt/aufgeklappt); `web/e2e/flows/finanzen/pruefung.spec.ts` – `SECTIONS` + `hints`.
- `docs/hilfe/{de,en}/finanzen-pruefhinweise.md` (neu, 36 Zeilen), `finanzen-pruefung.md` (59 Zeilen, ein Aufzählungspunkt mehr), `finanzen-vier-augen.md` (#umfang und #zaehlung verlinken), `docs/hilfe/hilfe_test.go` (Pflichtanker, Titel, Wortlaut-Test).
- `docs/finanzen-verfahren.md` – §13 Zeile `hints` + Absatz „Zur Durchsicht“, F4d-vii-[Verein]-Satz umgestellt, „Später“ gekürzt, Versionszeile 2026.11.75.
- `modules/finanzen/README.md`, `modules/finanzen/module.json` – Abschnitt und Version 2026.11.75.
Prüfungen (nacheinander auf Commit bb7e6391):
- `./scripts/check` – grün („✓ all checks passed“, `# skipped 0`, finanzen-vitest 1513 bestanden); keine wackligen Tests aufgetreten, keine Wiederholung nötig.
- `./scripts/browsercheck --module finanzen` – Exit 0, Summe 104/104 grün, 239 Tests, Ordner `.cache/browsercheck/20261202T104334Z`; die bekannte Lastschwäche „the reconciliation stayed busy“ trat nicht auf. Fotos (relativ zu WT): `.cache/browsercheck/20261202T104334Z/vorjahr/screenshots/finanzen-vorjahr/pruefung/{mobile-hell,mobile-dunkel,desktop-hell,desktop-dunkel}/zur-durchsicht-y-1/01-ina-prufseite-2025-zur-durchsicht-zugeklappt.png` und `…/02-ina-prufseite-2025-zur-durchsicht-aufgeklappt.png` (leerer Zustand, siehe Entscheidungen).
Review-Punkte: – (Runde 1)

### Akzeptanzkriterien
1. Regel (a): `audithints.go` erste Abfrage; Test `TestHintCashDifferenceCategory` (Ausgabe, Einnahme auf der Bank, umbenannt + deaktiviert, andere Kategorie „Kassendifferenz“ mit anderem Schlüssel, mehrere Zeilen → genau einmal, Zähldifferenz, Zähldifferenz nach Vier-Augen-Bestätigung, Storno, andere Kategorien) und `TestHintCarryCorrection` (Übertragskorrektur kein Treffer).
2. Regel (b): `audithints.go` zweite Abfrage + Berlin-Tag in Go; Test `TestHintTransferBeforeCount` (Zähltag, −3 Treffer, −4 kein Treffer, 10 Tage rückdatiert 1 Tag vorher erfasst, 00:30 Berlin am Tag −3 = Vortag in UTC → Treffer, 23:30 Berlin am Tag −4 → kein Treffer, nach der Zählung erfasst, Buchungstag nach Zähltag, Bank, andere LEDGER-Kasse, von der Bank, Zählung OPEN_TILL, OPEN_TILL beim Zählen/LEDGER heute, LEDGER beim Zählen/OPEN_TILL heute, Kassenschließungs-Rückbuchung, Storno, storniertes Original, Zählung mit Differenz, zwei Zählungen → frühere, zwei Umbuchungen in Kettenreihenfolge) und `TestHintAcrossYears` (Zählung nur im Folgejahr).
3. `TestHintsOutsideFacts`: geschlossenes Jahr mit Treffern beider Regeln; `facts_sha256` = SHA-256 des JSON von `AuditFacts` allein, kein `hints` darin, `AuditFacts` hat kein Feld `Hints`, gespeicherter Snapshot = Fakten-JSON, Entwurf nimmt beide Unterschriften, Bericht-Fakten = Snapshot. `printout/` und Vergleichsdateien nicht angefasst, `go test ./modules/finanzen/internal/printout/...` grün (Teil von check).
4. `api/audithints_test.go` `TestAuditHints`: nur `finanzen.pruefen`, 1002 Treffer → `count` 1002, `truncated`, 1000 Einträge; nur erlaubte Felder, kein `sub-`, kein Buchungstext, kein Kontoname; mit Vier-Augen an identisches `hints`-JSON; keine Belegnummer im Log.
5. `audit.test.tsx` „Zur Durchsicht (hints)“: de und en mit Anzahl, beiden Gründen, Hilfe-Link, nach „differences“, zugeklappt, kein `error`/`destructive` im Markup; Link ins Kassenbuch mit Leserecht (min-h-12); `DocNo` ohne Leserecht nur Text; leer „Zur Durchsicht (0)“ + Satz + „Keine“; `i18n.test.tsx`, `no-fixed-colors.test.ts` grün.
6. `finanzen-vorjahr/pruefung.spec.ts`: `SECTIONS` mit `hints` (Y-2-Test prüft jetzt zehn Abschnitte); Test „Zur Durchsicht Y-1“ auf dem Jahr mit der Übertragskorrektur: „(0)“, zugeklappt, keine Fehlerfarbe, aufgeklappt Satz + „Keine“, Hilfe-Link ≥ 48 px, zwei Fotos. Nur Lesen, `pageFetch` nicht nötig, keine Zeitlimits geändert, keine neuen Sperren nötig.
7. browsercheck Exit 0 (oben), Treffer beider Regeln nur per vitest/Go (siehe Entscheidungen); Hilfeseiten ≤ 60 Zeilen, `hilfe_test.go` grün.

### Entscheidungen
- **Storniertes Original bleibt Treffer** (beide Regeln): Die Spec nimmt nur Buchungen mit `reverses_id` aus. Getestet („reversed original“, „reversal“); Hilfe und Verfahrensdoku sagen es.
- **Erfassungstag in Europe/Berlin:** SQL filtert grob (`created_at ≥ Zähltag − 4 Tage` UTC, eine Obermenge), Go prüft den Berlin-Tag mit `retention.Today` wie die Nachbuchungen. Eine Abfrage je Regel; Zeilen kommen je Buchung nach `counted_on, created_at, id`, die erste passende gewinnt.
- **Kassenart zum Zeitpunkt der Zählung:** `cash_counts.mode`, nicht `accounts.cash_mode` (getestet in beide Richtungen).
- **Kassenschließung:** Die Rückbuchung von `CloseCashBox` entsteht immer nach der Zählung und fiele schon an „vor der Zählung erfasst“ heraus; der Test markiert deshalb eine sonst treffende Umbuchung per SQL in `cash_box_closings`, um den Ausschluss selbst zu belegen.
- **Link ohne Leserecht:** Die Oberfläche öffnet `/audit` nur mit `finanzen.lesen` und `finanzen.pruefen` (`permissionsOf.audit`), der Textfall tritt in der App also heute nicht auf. Er ist deshalb in `DocNo` gekapselt und direkt getestet; die Stichprobe nutzt dieselbe Komponente (die genannte kleine Unstimmigkeit, eine Zeile).
- **Treffer im Browser:** Die Daten der E2E-Durchgänge enthalten keine Treffer, und sie ohne Umbau zu erzeugen hieße, im laufenden Jahr der gemeinsamen Datenbank Kassendifferenz-Buchungen und Zählungen einer geteilten Kasse anzulegen. Darum zeigt das Foto den leeren Zustand (Y-1, wie AK 6), die Treffer beider Regeln prüfen vitest (de/en) und die Go-Tests. AK 7 („Prüfseite mit Treffern beider Regeln“ im browsercheck) ist damit nur über vitest belegt.
- **Kein Prüfbericht-Eintrag, keine Anzahl** im Bericht/Entwurf (Spec).
- **Aufwand:** `TestHintsMany` – 4000 Buchungen, 2000 Treffer, 20 Zählungen: ganze Prüfseite rund 0,8 s im Docker-Go-Lauf.

Hinweise für Reviewer: `audithints.go` SQL-Vorfilter vs. Go-Feinfilter; `AuditPage` bettet `AuditFacts` ein, `Hints` steht daneben – `digest()` läuft nur über `AuditFacts`. Neue Hilfeseite in `hilfe_test.go` eingetragen (Pflichtanker, Titel „For review“, Wortlaut ohne interne Schlüssel).

## Runde 2
Status: FERTIG
Commits: 8f27e224 finanzen: audit hints say what to do and that empty is no all-clear
Geändert:
- `web/finanzen/src/locales/de.json`, `en.json` – `audit.facts.hintsExplain` um Nachfragen und „nicht im gedruckten Prüfbericht → Feststellungen“ ergänzt; neuer Schlüssel `audit.facts.hintsNone` für den leeren Zustand.
- `web/finanzen/src/pages/audit.tsx` – leerer Zustand von „Zur Durchsicht“ zeigt `hintsNone` statt `none` (eine Zeile).
- `web/finanzen/src/audit.test.tsx` – leerer Zustand jetzt de und en mit `hintsNone`; neuer Test, dass die Sätze Bericht, Feststellungen und „keine Entwarnung“ nennen; Schleife „alle anderen leer“ erwartet bei `hints` den eigenen Satz.
- `web/e2e/flows/finanzen-vorjahr/pruefung.spec.ts` – Test „Zur Durchsicht Y-1“ erwartet `hintsNone`, Kommentar angepasst.
- `docs/hilfe/{de,en}/finanzen-pruefhinweise.md` – „die Kasse“/„the treasury“ als Programm → „VereinOS“ (4×/3×); Regel (b) in Alltagssprache „eine Kasse, in der jede Einnahme einzeln aufgeschrieben wird“ / „a cash box where every income is written down on its own“ (wie `finanzen-einrichten`). Je 36 Zeilen, nichts zusammengezogen.
Prüfungen (nacheinander auf Commit 8f27e224):
- `./scripts/check` – grün („✓ all checks passed“, `# skipped 0`, finanzen-vitest 1515 bestanden); keine wackligen Tests aufgetreten.
- `./scripts/browsercheck --module finanzen` – Exit 0, Summe 104/104 grün, 239 Tests, Ordner `.cache/browsercheck/20261202T110545Z`; Lastschwäche „the reconciliation stayed busy“ trat nicht auf. Foto leerer Zustand aufgeklappt (mobile-hell): `.cache/browsercheck/20261202T110545Z/vorjahr/screenshots/finanzen-vorjahr/pruefung/mobile-hell/zur-durchsicht-y-1/02-ina-prufseite-2025-zur-durchsicht-aufgeklappt.png`.
Review-Punkte:
- UX 1 (mittel, was tun / nicht im Bericht): behoben. „Feststellungen“ ist der echte Feldname (`audit.findings`), Anrede „ihr“ wie auf der übrigen Prüfseite.
- UX 2 (mittel, leerer Zustand): behoben, `hintsNone`; Überschrift „Zur Durchsicht (0)“ unverändert.
- UX 3 (niedrig, „die Kasse“ als Programm): behoben, „VereinOS“.
- UX 4 (niedrig, „Zählung jede Buchung einzeln führte“): behoben.
- Security 1 (niedrig, Umgehungen in `#grenzen` nennen): nicht übernommen – Entscheidung des Orchestrators: die Hilfe soll keine Anleitung zum Umgehen werden; der allgemeine Satz „Eine leere Liste heißt also nicht, dass alles stimmt“ bleibt.
- Code 1 (niedrig, `DocNo`-Textfall): nur genannt, keine Änderung verlangt.
Hinweise für Reviewer: Nur Texte; Version bleibt 2026.11.75, kein Merge mit main in dieser Runde.

## Merge mit main
Status: FERTIG
Commits: 3e0e74b9 Merge main into factory/finanzen-pruefhinweis-differenzen-2d71
Geändert: Merge von main 7264f647 (F3a-v, 2026.11.73, Migration 0030). Konflikte aufgelöst, beide Seiten behalten:
- `docs/finanzen-verfahren.md`: Änderungstabelle mit der Zeile 2026.11.73 (F3a-v) aus main, danach die Zeile dieses Jobs.
- `modules/finanzen/README.md`: Stand-Zeile mit „Zur Durchsicht“ (2026.11.74) vor F3a-v; `/closing`-Zeile aus main (F3a-v), `/audit`-Zeile dieses Jobs.
- `modules/finanzen/module.json`: Version 2026.11.74.
Version dieses Jobs von 2026.11.75 auf 2026.11.74 gesetzt, auch außerhalb der Konflikte: `docs/finanzen-verfahren.md` (Abschnitt „Zur Durchsicht“, Hinweis in der Prüfliste, Tabellenzeile), README (Stand, Überschrift „Zur Durchsicht auf der Prüfseite (2026.11.74)“ und Anker `…-20261174`), zwei Kommentare in `web/e2e/flows/finanzen-vorjahr/pruefung.spec.ts`. `git grep "11\.75\|20261175"` ist leer.
Prüfungen: ./scripts/check – grün beim ersten Lauf („✓ all checks passed“, `# skipped 0`, finanzen vitest 1541 bestanden). ./scripts/browsercheck --module finanzen – Exit 0 beim ersten Lauf, Ordner `.cache/browsercheck/20261204T095553Z`, Summe 104/104 grün, Tests: 239 bestanden.
Hinweise für Reviewer: keine Codeänderung durch den Merge außer den Versionsangaben.
