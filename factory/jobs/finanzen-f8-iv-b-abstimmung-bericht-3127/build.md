# Build: Finanzen F8-iv-b – Stand der Abstimmung im Prüfbericht festhalten

## Runde 1
Status: FERTIG
Commits: ad0d046e finanzen: record the reconciliation state for the audit report · 28b0c844 e2e: record the reconciliation by the answer of our own POST · 49018f36 e2e: allow the busy reconciliation before the first visit · 3b5888dd e2e: frame the recording part above the bottom bar at 360 px

Geändert:
- `modules/finanzen/internal/store/migrations/0026_audit_reconciliations.sql` (neu) – Tabelle `audit_reconciliations` (STRICT, PK `year`, `closing_id`, `checked_at`, `recorded_at`, `verdict` mit CHECK, `sources` JSON-Array ≤ 64 KiB, `retain_until`, keine `sub`); Trigger INSERT/UPDATE nur bei abgeschlossenem Jahr ohne Vermerk und ohne offenen Entwurf (UPDATE auch nicht auf ein anderes Jahr), DELETE nicht vor `retain_until`. **Nummer 0026 nur in diesem Worktree** (Vorgabe Orchestrator: lückenlos für den Runner); beim Merge in 0028 umbenennen. Tests finden die Datei über `*_audit_reconciliations.sql`; README nennt die Nummer einmal (Abschnitt F8-iv-b), die Verfahrensdoku einmal (Änderungsverzeichnis).
- `store/auditreconcile.go` (neu) – Typen `RecordedSource`, `AuditReconciliation`, `ReconciliationInput`; `ReconciliationVerdict` (die eine Urteilsregel; `inbox.Verdict` delegiert jetzt dorthin); `RecordReconciliation` (Prüfungen wie `CreateAuditDraft`, UPSERT, Urteil neu berechnet, `RecordRetainUntil`, Prüfprotokoll `AUDIT_RECONCILIATION`/`RECORDED`, Objekt Jahr); `RecordedReconciliation`.
- `store/audit.go` – Aktion `AUDIT_RECONCILIATION`, Detail `RECORDED`.
- `store/audits.go` – `AuditReport.Reconciliation`, gelesen mit `closing_id` = Abschluss und `recorded_at ≤ draft.created_at`.
- `store/purge.go`, `daily/daily.go` – Fristlauf löscht den Stand mit dem Jahr vor den Abschlüssen, Zähler `AuditReconciliations` im Log.
- `inbox/ids.go` – Verdict-/Complete-Konstanten aus `store`, `inbox.Recorded` kürzt auf module/name/cutoff/state/groups.
- `api/auditreconcile.go` – Zwischenablage `heldReconciliations` (je SHA-256(sub)+Jahr nur das letzte, 15 min, höchstens 256, nur Speicher, Uhr injizierbar); GET legt ab (auch `inbox.Unreachable`); `POST …/record` (strenger Body, 409 `reconciliation_expired`, Log nur Jahr/Urteil/Zahl der Quellen) und `GET …/recorded` (`{"recorded": …|null}`).
- `api/server.go` – zwei Routen mit `allRights: lesen+pruefen`, Store-Interface, Feld `held`.
- `api/audit.go` – Entwurfsbericht ohne `finanzen.lesen` ohne Abschnitt.
- `api/records.go` – Record `audit_reconciliations` (keine Personen), `audit_log`-Zweck nennt das Festhalten.
- `printout/audit.go` – Abschnitt „Abstimmung mit den Quellen“ zwischen „Prüfseite“ und „Stichprobe“, Urteil neu berechnet, Wortlaut = de.json.
- Web: `pages/audit-reconciliation.tsx` (RecordPart: festgehaltener Stand mit Zeitpunkten und „bis wann ersetzbar“, Knopf „Stand festhalten“ (primär, nicht rot) mit ConfirmDialog „Festhalten“/„Abbrechen“, Sätze bei gesperrt, Fehlertexte), `pages/audit.tsx` (Sperre und Abschluss durchreichen), `types.ts`, `lib/api.ts`, `test/fake-server.ts`, `locales/de.json`+`en.json` (`notStored` → `kept` mit dem Satz der Entscheidung, neuer Block `reconciliation.record`).
- Hilfe: `docs/hilfe/{de,en}/finanzen-abstimmung-festhalten.md` (neu, 41 Zeilen), `finanzen-abstimmung.md` (Absatz ersetzt, verlinkt), `finanzen-pruefung.md` (#bericht ein Absatz), `docs/hilfe/hilfe_test.go` (Pflichtabschnitte, Titel).
- Doku: `docs/finanzen-verfahren.md` (Abschnitt 13: Satz „Gespeichert wird nichts“ und „später, F8-iv-b“ ersetzt, neue Absätze „Stand festhalten“ und „Im Prüfbericht“, „Druck“ ergänzt; Abschnitt 17 Tabelle + „Später“; Änderungsverzeichnis 2026.11.67), `docs/datenschutz/finanzen.md` (Zeile `audit_reconciliations`, `audit_log`-Aktion/Detail, Prüfpunkt **R13-i** [Annahme] mit Wortlaut), `modules/finanzen/README.md` (Kopf 2026.11.67, Abschnitt F8-iv-b, Prüfprotokoll, Fristen), `module.json` 2026.11.67.
- E2E: `web/e2e/flows/finanzen-vorjahr/pruefung.spec.ts` (neuer Ablauf „Abstimmung festhalten Y-2“), `web/e2e/flows/finanzen/pruefung.spec.ts` (offenes Jahr: Satz statt Knopf, `kept`).
- Tests angepasst: `store/approvals_test.go` (`undoApprovals` droppt die neue Tabelle), `store/store_test.go` (31 Tabellen).

Prüfungen:
- `./scripts/check` auf Endstand 3b5888dd – grün („✓ all checks passed“, `# skipped 0`; keine der bekannten wackligen Tests gescheitert).
- `./scripts/browsercheck --module finanzen` auf 3b5888dd – Exit 0, Ordner `.cache/browsercheck/20261201T190450Z`, Summe 100/100 grün, 223 Tests bestanden (Abläufe grün, Vorjahr grün). `core/cmd/vos-testcore` nicht geändert, daher keine Läufe für spenden/beitraege.
- Frühere Läufe (nicht gelöscht): `20261201T184005Z` Exit 1 (97/100: Ablauf erkannte einen von einem anderen Projekt festgehaltenen Stand als eigenen → Schleife über die eigene POST-Antwort), `20261201T184915Z` Exit 1 (99/100: 429 der Abstimmung vor `expectAnswer` → Erlaubnis vor dem ersten Aufruf), `20261201T185718Z` Exit 0 (100/100, Fotos bei 360 px schnitten Fehlertext/Knopf ab → Bildausschnitt angepasst).
- Fotos (relativ zu WT, je `mobile-hell` und `mobile-dunkel`; Desktop dieselben Namen von oben):
  `.cache/browsercheck/20261201T190450Z/vorjahr/screenshots/finanzen-vorjahr/pruefung/<projekt>/abstimmung-festhalten-y-2/`
  `01-abstimmung-2024-vor-dem-festhalten-hinweis.png` (Hinweis), `02-abstimmung-2024-vor-dem-festhalten.png` (Knopf), `03-stand-festhalten-bestatigung.png`, `04-abstimmung-2024-zu-alt-zum-festhalten.png` (409 mit Knopf), `05-abstimmung-2024-festgehalten.png` (Zeitpunkte, bis wann ersetzbar, Knopf), `06-abstimmung-2024-mit-dem-entwurf-eingefroren.png` (Satz statt Knopf), `07-druckfenster-entwurf-mit-abstimmung.png`, `08-prufentwurf-abschnitt-abstimmung.png` (Abschnitt im Bericht);
  offenes Jahr: `.cache/browsercheck/20261201T190450Z/screenshots/finanzen/pruefung/<projekt>/kassenprufung/05-abstimmung-festhalten-erst-nach-dem-abschluss.png`.

AK → Code / Test:
1. Store: `store/auditreconcile.go`, Migration · `TestRecordReconciliation` (tabellengetrieben: offenes Jahr, kein Jahr, Buchender ×2, ungültige Eingaben; Erfolg, Ersetzen; offener Entwurf und Vermerk in Go und per SQL UPDATE/DELETE/INSERT; DELETE vor `retain_until`), `TestRecordReconciliationRestore`, `TestMigrateToReconciliations` (DB mit Stand 0025, Datei über Namen).
2. API: `api/auditreconcile.go` · `TestRecordReconciliationRights` (403 ohne lesen/pruefen, Teilkasse, 401), `TestRecordReconciliationFlow` (409 ohne GET, fremdes `checked_at`, anderes Jahr, anderes Konto, nach 15 min mit injizierter Uhr; Body mit Zahlen 400; `/recorded` = Antwort; Prüfprotokoll; Log ohne `checked_at`/sub).
3. Ehrlichkeit: `TestRecordReconciliationHonest` (API+Bericht „nicht geprüft (nicht erreichbar)“, nie „passen zusammen“), `TestRecordReconciliation` (Store: timeout → `incomplete`, Gruppen weg), `TestAuditReconciliation` (Printout: gespeichertes „ok“ mit Quelle ohne Antwort → incomplete).
4. Datensparsamkeit: `TestRecordedKeys` (Schlüssel genau cutoff_on/groups/module/name/state, keine Spalte mit sub), `inbox/TestRecorded`; Log-Assert in `TestRecordReconciliationFlow`.
5. Bericht: `printout/audit.go` · Golden `audit_draft.html`/`audit_note.html` unverändert (`git diff` leer, `TestAudit`), neu `audit_draft_reconciled.html`/`audit_note_reconciled.html` mit einer Quelle „nicht geprüft“; `TestReportReconciliation` (nach `created_at` festgehalten und anderer Abschluss → kein Abschnitt); Entwurfsbericht ohne `finanzen.lesen` in `TestRecordReconciliationFlow`; Wortlaut = UI `TestReconcileWording`.
6. Pflicht-Endpunkte: `TestRecordsReconciliation`, `TestRecordsDocumented` (Doku-Zeile), Export/Erase-Tests unverändert grün; `TestPurgeReconciliations`.
7. Oberfläche: vitest `audit-reconciliation.test.tsx` (Bestätigen und Stand sehen, 409-Text, `draft_open` lädt neu, gesperrt bei Entwurf/Vermerk/Befangen/offenem Jahr, eingefroren/früherer Abschluss, Texte de=en, Satz der Entscheidung in Seite und Hilfe, Jargon auch in neuer Hilfe); E2E `finanzen-vorjahr/pruefung.spec.ts` „Abstimmung festhalten Y-2“ (Abgleich, gewolltes 409 per `pageFetch` + `vos.expectAnswer`, Festhalten, Entwurf → Knopf weg, Hinweis, Entwurfsbericht mit Abschnitt; Aufräumen in `cleanUp`/`finally`).
8. `./scripts/check`, `./scripts/browsercheck` grün (oben).

Entscheidungen:
- E2E des Festhaltens im Durchgang „Vorjahr“ statt in `flows/finanzen/pruefung.spec.ts`: Dort ist das Jahr offen, Festhalten geht nicht (`year_open`). Der erste Durchgang prüft nur den Satz „erst nach dem Abschluss“. Sperre `finanzen-vorjahr-y2` wie alle Entwurfs-Abläufe auf Y-2; `finanzen-vorjahr-y1`/`FOUR_EYES` braucht der Ablauf nicht (kein Vier-Augen, nicht das Vorjahr Y-1).
- Zwischenablage je Konto **und Jahr** (Vorgabe Orchestrator, Spec sagte je Konto), Schlüssel SHA-256(sub) statt sub, insgesamt höchstens 256 Einträge (ältester fliegt).
- Urteil an zwei Stellen neu berechnet (Store beim Speichern, Printout beim Drucken) – ein manipulierter Datensatz ergibt nie „passen zusammen“.
- Antworten beider Routen einheitlich `{"recorded": …}` (Spec: „200 mit dem Stand“ bzw. `{"recorded": null}`).
- Trigger lehnt auch bei nicht abgeschlossenem Jahr ab (zusätzlich zur Spec, wie `audit_drafts_insert`).
- Tabelle ohne Personen trotzdem als Record in `/vos/records` und Zeile in der Datenschutz-Doku (der Doku-Test verlangt beides deckungsgleich; Vorbild `count_reminders`).
- Kurzurteil der Anzeige „Festgehalten: Stand vom … – {Urteil}“ eigene Texte (`record.verdict.*`), ok = „Kasse und Quellen stimmen überein“, weil der bestehende Test „passen zusammen“ genau einmal in `reconciliation` erlaubt.
- „Erneut abgleichen“ ändert den festgehaltenen Stand nicht; das Ersetzen geschieht nur über „Stand festhalten“ mit Frage, die sagt, dass der alte ersetzt wird.
- Im Druck schreibt `html/template` das „+“ der Beträge als `&#43;` (sichtbar „+“).

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Migration heißt hier `0026_…`; beim Merge auf 0028 umbenennen, sonst nichts (Tests über Namensmuster; README und Änderungsverzeichnis nennen die Nummer je einmal).
- Die Projekte im Vorjahr-Durchgang teilen die Datenbank und die Person Ina: Der Ablauf wertet deshalb die Antwort seines eigenen POST aus und gleicht bei einem 409 (anderes Projekt hat inzwischen abgeglichen) bis zu dreimal neu ab; der einmal festgehaltene Stand von Y-2 bleibt (10 Jahre, nicht löschbar).
- `inbox.Verdict` ist jetzt eine Hülle um `store.ReconciliationVerdict`; Verhalten unverändert (bestehende Tests grün).

Offen für später:
- Listen „fehlt in der Kasse“ und „in der Quelle nicht mehr vorhanden“ (Kennungen) optional im Prüfbericht, nach Datenschutzprüfung.
- Hinweis im Kassenbericht (R13-h), ob eine Abstimmung festgehalten wurde.
- Festhalten auch mit offenem, noch unsigniertem Entwurf, wenn Prüfer das wünschen.

## Runde 2
Status: FERTIG
Commits: d27ed744 finanzen: word the recorded reconciliation for the general meeting · a3215e75 finanzen: tell two results of the same minute apart by seconds

Geändert:
- `printout/audit.go` – Berichtsabschnitt in eigenen Worten für die Mitgliederversammlung (Titel, Einleitung, Urteil als Momentaufnahme mit Zeitpunkt, „Für diesen Bericht festgehalten am“, „Berücksichtigt ab“, Gruppen umschrieben, Beträge als „n Einträge · Einnahmen … · Ausgaben …“); Gründe „nicht geprüft (…)“ bleiben die der Seite; Zustände über `store`-Konstanten.
- `printout/audit_test.go`, `testdata/audit_{draft,note}_reconciled.html` – neue Sätze; Test ohne Softwarewörter, jedes Urteil (außer no_sources) mit „zu diesem Zeitpunkt“, genau ein „passten Kasse …“; `TestReconcileHelp`: Hilfe de zitiert den Wortlaut. `audit_draft.html`/`audit_note.html` byte-gleich (nicht im Diff).
- `store/auditreconcile.go`, `inbox/ids.go` – Zustände `busy`/`too_many`/`changed`/`timeout` als `store.Reconcile*`, `inbox.State*` verweisen darauf (Code 3).
- `api/auditheld_test.go` (neu) – Verdrängung beim 257. Konto, Ersetzen verdrängt niemanden, parallele put/get (Code 1).
- `api/auditrecord_test.go` – Titel über `printout.ReconcileTitle`.
- `web/finanzen/src/pages/audit-reconciliation.tsx` – RecordPart: angezeigtes Ergebnis = festgehaltenes → nur ein Satz (Live-Region, nach eigenem Festhalten mit Fokus), kein Knopf, kein Kasten, keine Bestätigungsmeldung mehr; neueres Ergebnis → Kasten mit festgehaltenem Stand, Satz „Im Prüfbericht steht weiter …“, Knopf „Festgehaltenen Stand ersetzen“ (nicht rot), Dialog „… ersetzen?“/„Ersetzen“; bei `reconciliation_expired` Knopf „Erneut abgleichen“ unter der Meldung; zwei Ergebnisse derselben Minute mit Sekunden.
- `web/finanzen/src/lib/format.ts` – `formatTime(…, seconds)`.
- `locales/de.json`+`en.json` – Begriffe vereinheitlicht („Ergebnis“ = Seite, „festgehaltener Stand“ = Bericht), neue Schlüssel `replaceButton`, `replaceTitle`, `replaceConfirm`, `current`, `newer`; `done` entfernt; Minute und 15 Minuten in `kept`; Sperrsätze nennen, wer abschließt bzw. verwerfen kann.
- `audit-reconciliation.test.tsx` – neue Abläufe (ein Satz nach dem Festhalten, Fokus, neueres Ergebnis mit Ersetzen, gleiche Minute, „Erneut abgleichen“ unter 409, Sperrsätze, kein „Stand“ in den Ergebnis-Texten).
- E2E `finanzen-vorjahr/pruefung.spec.ts` – Knopf/Dialog „festhalten“ oder „ersetzen“ (ein Stand früherer Läufe bleibt), „Erneut abgleichen“ unter dem 409, Foto „festgehalten“ ohne Knopf, neues Foto „neu abgeglichen, ersetzen“, Bericht mit Einleitung, Momentaufnahme-Satz, „Für diesen Bericht festgehalten am“; `againButton` im Ergebnisteil (zweiter gleichnamiger Knopf). `finanzen/pruefung.spec.ts` nur Kommentar.
- Hilfe `finanzen-abstimmung-festhalten` de/en (49 Zeilen, Absätze getrennt; #bericht zitiert den Abschnitt de bzw. sagt ihn auf Englisch, en ohne deutsche Wörter), `finanzen-abstimmung` und `finanzen-pruefung` de/en angepasst.
- Doku: `docs/finanzen-verfahren.md` §13 („Im Prüfbericht“ neu, inkl. „Urteil bei jedem Druck neu aus den gespeicherten Quellen“ – Code 5; neuer Absatz „Auf der Prüfseite“; Änderungsverzeichnis), `docs/datenschutz/finanzen.md` R13-i mit neuem Wortlaut, `modules/finanzen/README.md`.

Prüfungen:
- `./scripts/check` auf a3215e75 – grün („✓ all checks passed“, `# skipped 0`, finanzen vitest 1338/1338; keiner der bekannten wackligen Tests rot, keine Wiederholung nötig). Ein Lauf auf d27ed744 war ebenso grün.
- `-race`: läuft nicht in `./scripts/check` (Alpine-Image ohne cgo). Einmalig `go test -race -run TestHeld ./modules/finanzen/internal/api/` im lokal vorhandenen Image `golang:1` – grün.
- `./scripts/browsercheck --module finanzen` auf a3215e75 – Exit 0, Ordner `.cache/browsercheck/20261202T074528Z`, Summe 100/100 grün, 223 Tests bestanden (Abläufe und Vorjahr grün). Vorheriger Lauf `20261202T073439Z` (auf d27ed744) ebenfalls Exit 0, 100/100; danach Sekunden-Korrektur, weil Foto 06 zweimal dieselbe Minute zeigte.
- Fotos (relativ zu WT), je `mobile-hell` und `mobile-dunkel` unter `.cache/browsercheck/20261202T074528Z/vorjahr/screenshots/finanzen-vorjahr/pruefung/<projekt>/abstimmung-festhalten-y-2/`: vor dem Festhalten `01-abstimmung-2024-vor-dem-festhalten-hinweis.png`, `02-abstimmung-2024-vor-dem-festhalten.png`; Dialog `03-ergebnis-festhalten-bestatigung.png`; zu alt `04-abstimmung-2024-zu-alt-zum-festhalten.png`; festgehalten ohne Knopf `05-abstimmung-2024-festgehalten.png`; neu abgeglichen mit „ersetzen“ `06-abstimmung-2024-neu-abgeglichen-ersetzen.png`; eingefroren `07-…`; Berichtsabschnitt `08-druckfenster-entwurf-mit-abstimmung.png`, `09-prufentwurf-abschnitt-abstimmung.png`. Offenes Jahr: `.cache/browsercheck/20261202T074528Z/screenshots/finanzen/pruefung/<projekt>/kassenprufung/05-abstimmung-festhalten-erst-nach-dem-abschluss.png`.

Review-Punkte:
- UX 1 (Jargon im Bericht) – behoben: „Bereich“ statt „Quelle“, kein Eingangskorb, „Berücksichtigt ab“ statt Stichtag, Gruppen umschrieben, Einleitungssatz; Test verbietet die Wörter.
- UX 2 (Momentaufnahme) – behoben: „Stand {Zeit}: Zu diesem Zeitpunkt … Spätere Änderungen sind nicht berücksichtigt.“; „nicht geprüft (Grund)“ unverändert.
- UX 3 (nach dem Festhalten) – behoben: ein Satz statt Aufforderung, Knopf, Kasten und Bestätigung.
- UX 4 (neuer Abgleich) – behoben: Satz „Im Prüfbericht steht weiter …“, Knopf „Festgehaltenen Stand ersetzen“ (Standard, nicht rot), Dialog bleibt (Titel/Bestätigen „ersetzen“).
- UX 5 (Minute/15 Minuten) – behoben in `kept` und Hilfe. UX 6 – behoben („Erneut abgleichen“ unter der Meldung). UX 7 – behoben (wer abschließt: Recht „Abschließen“, meist Kassenwart; wer verwirft: „Kasse prüfen“ ohne Mitarbeit an der Kasse, laut Hilfe `finanzen-pruefung`). UX 8 – behoben (en-Hilfe ohne deutsche Wörter, sagt, dass der Bericht deutsch ist). UX 9 – behoben (Knopf „Ergebnis festhalten“, Kopf „Festgehaltener Stand für den Prüfbericht“, `checkedAt` „Ergebnis der Abstimmung von …“, 409 „Dieses Ergebnis ist zu alt zum Festhalten.“). Abweichung vom Spec-Wortlaut („Stand festhalten“, „Dieser Stand ist zu alt“) bewusst: die Spec selbst nennt „Stand“ unter Jargon, und das Review verlangt einheitliche Begriffe.
- UI 2 (Foto mit Quelle und Beträgen) – Offen für später: Die Vorjahr-Testdaten haben keine angeschlossene Quelle; dafür bräuchte es einen Umbau von vos-testcore/Testdaten. Ersatz: Golden `audit_draft_reconciled.html`/`audit_note_reconciled.html` mit Quelle, Einnahmen/Ausgaben und einer nicht geprüften Quelle (TestAuditReconciliation), Tabelle mit bekannter Klasse `facts`/`val`.
- UI 3 (Fokus) – nach eigenem Festhalten bekommt der Satz den Fokus (vitest prüft `document.activeElement`). UI 4 – mit UX 3 behoben. UI 1 – kein Handlungsbedarf.
- Code 1 – behoben (Tests, `-race` einmalig außerhalb von check). Code 3 – behoben (Konstanten; `inbox/TestRecorded` prüfte alle `State*` schon). Code 5 – behoben (Halbsatz §13). Code 2 und 4 – Offen für später.
- Security – keine Befunde.

Hinweise für Reviewer:
- Wortlaut Berichtsabschnitt (de, `printout/audit.go`): Titel „Abstimmung mit den angeschlossenen Bereichen“; Einleitung „Die Kasse wurde mit den Daten der angeschlossenen Bereiche der Vereinsverwaltung verglichen, zum Beispiel Beiträge oder Spenden. Bereiche, die nicht angeschlossen sind, wurden nicht geprüft.“; „Stand {Zeit}: {Urteil} Spätere Änderungen sind nicht berücksichtigt.“ mit ok „Zu diesem Zeitpunkt passten Kasse und Bereiche zusammen.“, deviations „Zu diesem Zeitpunkt wichen Kasse und Bereiche voneinander ab. Unten steht je Bereich, was nicht übereinstimmte.“ (+ „Außerdem hat nicht jeder Bereich vollständig geantwortet.“), incomplete „Nicht jeder Bereich hat vollständig geantwortet. Ob Kasse und Bereiche zu diesem Zeitpunkt übereinstimmten, lässt sich so nicht sagen.“, pending „Zu diesem Zeitpunkt gab es keine Abweichung, aber die Kasse hatte noch nicht alles aus den Bereichen bearbeitet. Unten steht, was noch offen war.“, no_sources „Es war kein Bereich angeschlossen, mit dem die Kasse hätte verglichen werden können. Geprüft wurde darum nichts.“; „Für diesen Bericht festgehalten am {Zeit}.“; je Bereich „Berücksichtigt ab {Tag}.“, Gruppen „als neue Buchung übernommen“, „einer schon vorhandenen Buchung zugeordnet“, „nicht übernommen (liegt vor diesem Tag)“, „bewusst nicht übernommen (anderer Grund)“, „noch nicht bearbeitet“, „durch eine spätere Änderung ersetzt“, „in der Kasse, im Bereich nicht mehr vorhanden“, „im Bereich, noch nicht bei der Kasse angekommen“, „fehlt in der Kasse, müsste aber schon da sein“, Werte „{n} Einträge · Einnahmen {€} · Ausgaben {€}“, sonst „nicht geprüft ({Grund})“. Die englische Fassung steht in der en-Hilfe #bericht (der Bericht selbst ist deutsch).
- „Bereich“ ist im Kassenbericht auch der steuerliche Bereich; im Prüfbericht kommt dieser nicht vor, und die Einleitung erklärt „Bereiche der Vereinsverwaltung“. Falls das stört: Wort in `printout/audit.go` zentral tauschbar.
- Der Bericht weicht jetzt bewusst vom Seitenwortlaut ab (Seite für Prüfer, Bericht für die Versammlung); `TestReconcileWording` bindet nur noch die Gründe an die Seite, `TestReconcileHelp` den Bericht an die Hilfe.
- Migration bleibt `0026_audit_reconciliations.sql`, Version 2026.11.67, kein Merge mit main in dieser Runde.

## Merge mit main
Status: FERTIG
Commits: f7d107cf Merge branch 'main' into factory/finanzen-f8-iv-b-abstimmung-bericht-3127 (main = e681e36d, Finanzen 2026.11.66)
Konflikte gelöst (beide Seiten behalten):
- `modules/finanzen/module.json` – Version 2026.11.67 (JSON gültig).
- `modules/finanzen/internal/store/audit.go` – `DetailNotifyRole` (F4d-ix) und `DetailRecorded`; in `auditDetails` `DetailUnlinked` (F8-ii-e) und `DetailRecorded`.
- `modules/finanzen/README.md` – Kopfzeile: F8-iv-b (2026.11.67) vor F8-ii-e und F4d-ix, „nichts gespeichert“ bei F8-iv weiter gestrichen; Absatz Prüfprotokoll mit `NOTIFY_ROLE` und `AUDIT_RECONCILIATION`.
- `docs/finanzen-verfahren.md` – API-Tabelle: Zeile `unlink` plus die drei Zeilen der Abstimmung; Abschnitt 17: Absatz „Verknüpfung lösen“ plus „Später“ dieses Jobs; Änderungstabelle in der Reihenfolge .65, .66, .67.
- `docs/datenschutz/finanzen.md` – Zeile `audit_log`: `NOTIFY_ROLE`, `CUTOFF`/`REOPENED`/`UNLINKED` von main plus `AUDIT_RECONCILIATION`/`RECORDED` dieses Jobs.
Migration: `git mv 0026_audit_reconciliations.sql 0028_audit_reconciliations.sql` (Inhalt unverändert); Nennungen in README (Abschnitt Tabellen) und Verfahren (Änderungstabelle .67) auf 0028; die „Migration 0026“ von F4d-ix und „0027“ von F8-ii-e bleiben.
Tests: `TestMigrateToReconciliations` spricht vom Stand 0027 und erwartet 27 Migrationen davor; `TestSchema` erwartet 31 Tabellen (main 30 + `audit_reconciliations`); `/vos/records` und Doku-Test grün. Locales de/en deckungsgleich (automatisch gemergt).
Prüfungen auf f7d107cf:
- `./scripts/check` – grün („✓ all checks passed“, `# skipped 0`), ohne Wiederholung.
- `git diff --name-only main...HEAD -- core/cmd/vos-testcore` – leer, daher nur `--module finanzen`.
- `./scripts/browsercheck --module finanzen` – Exit 0, Ordner `.cache/browsercheck/20261202T081225Z`, Summe 100/100 grün, 227 Tests bestanden (Abläufe und Vorjahr grün).
