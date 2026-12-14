## Runde 1
Status: FERTIG
Commits: 68c66de1 finanzen: four eyes for the difference of a count (F4d-vii)
Geändert:
- `modules/finanzen/internal/store/migrations/0024_approvals_count_difference.sql` – Umbau `approvals` wie 0023 (Spalten, Indizes, Trigger wörtlich), neue Aktion `COUNT_DIFFERENCE` (`object_id` 36 Zeichen = `$.account_id`, `$.counted_on` ein Tag). **Beim Merge in 0025 umbenennen** (0024 gehört F8-ii-b). Tests finden die Datei über `*_approvals_count_difference.sql`; README und Verfahrensdoku nennen schon 0025.
- `store/counts.go` – Wirkung als `saveCount(tx, …, gated)` herausgezogen; `SaveCount` liest `four_eyes` in seiner Transaktion und liefert bei `LEDGER` mit Differenz ≠ 0 `ErrFourEyes`, ohne etwas zu schreiben.
- `store/countapproval.go` (neu) – Payload (kanonisch, Reihenfolge wie Spec), `RequestCountDifference` (Probelauf im SAVEPOINT über `saveCount`, keine Belegnummer, `insertApproval`, je Kasse ein Antrag), `applyCountDifference` (Prüfwert `mode` + `book_cents` + `last_count_id` zuerst → `count_changed`, dann `saveCount` als anfragende Person; Zahlen müssen zur Payload passen), Ansicht mit `cash_box`, Konto für Teilkassen-Sicht und Kategorienamen (`categories`).
- `store/approvals.go` – Feld `Categories`, Zweig in `withAccounts` und `ConfirmApproval`, Kommentare.
- `api/counts.go`, `api/server.go` – `ErrFourEyes` → `requested` (`202 {"approval","notified"}`).
- `api/approvals.go`, `api/testdata/may_decide.json`, `web/finanzen/src/lib/rights.ts` – `COUNT_DIFFERENCE`: `{buchen}` oder `{bestaetigen}`; Teilkasse allein nie.
- `api/records.go` – Zweck, Kategorien (Stückelung, Beträge, Begründung, Zeilen), Empfänger, Nachweis.
- `approvalnotice` – Text nur mit Kürzel und Recht („die Buchen oder Bestätigen darf“), kein Betrag.
- Tests Go: `store/countapproval_test.go` (Migration über alle alten Aktionen × Zustände inkl. ACCOUNT_CHANGE und CHECKs; Tabellentest jeder Speicherweg mit/ohne Vier-Augen; Antrag ohne Wirkung, Payload byte-genau, `approval_pending`; nicht gezählt: Vorschau, `not_counted`, Erinnerung unverändert, `cash_counted` am 31.12.; Bestätigung: `counted_by_sub`/`COUNT_SAVED`/`ENTRY_BOOKED` auf Anna, `CONFIRMED` auf zweiter Person, `K-2026-0001` (keine Nummer verbraucht), Kette und `counts_intact` grün, Zählprotokoll, Hash mit `entry_id` gleich dem einer sofort gespeicherten Zählung; `late` bei Bestätigung 2 Tage später; Antrag-Fehlertabelle; Bestätigungs-Tabelle Zustand vorher/nachher inkl. Zählung ohne Differenz → `count_changed`, Kassenart, inaktiv, Jahr zu, Restore; same_person/payload_mismatch/expired/approval_closed; Wettlauf je Durchgang mit Invariante; Payload-Bindung), `api/countapproval_test.go` (Routen-Tabelle 201/202, Benachrichtigung, Sichtbarkeit je Recht inkl. Teilkasse eigene/fremde Kasse, Teilkasse zieht zurück und bestätigt nie, `count_changed` lässt PENDING, Logs ohne Payload, export/erase/records), `store_test.go` (TestSchema), `approvalnotice_test.go`.
- Oberfläche: `pages/count.tsx` (FourEyesHint direkt über dem Knopf, „Zählung beantragen“ nicht rot, Wartemeldung mit Benachrichtigungssatz, „Bis zur Bestätigung gilt die Kasse als nicht gezählt …“, Link, kein Druck; auch wenn der Schalter erst nach dem Laden umgelegt wurde; `approval_pending` Kontext `count`), `pages/approvals.tsx` (Karte „Kasse {Kürzel}: Zählung mit Differenz“, Dialog mit Stückelung nur ≠ 0, `extra` mit Hilfe-Symbol, Fehlerkontext je `mine`), `lib/errors.ts` (Kontexte `approvalCount`, `approvalCountMine`; Mine fällt auf approvalCount zurück), `four-eyes-card.tsx` (Zeile „Zählung mit Differenz“), `types.ts`, `lib/api.ts`, Locales (neuer Block `countApproval`, Fehlertexte, Intro Freigaben, Schaltertext „Gewöhnliche Buchungen und Zählungen ohne Differenz …“), `test/fake-server.ts`, `count-approval.test.tsx` (neu), `approvals.test.tsx` (Kartenliste).
- E2E `web/e2e/flows/finanzen-vorjahr/freigaben.spec.ts` – Test „Zählung mit Differenz mit Freigabe“ (Sperren `finanzen-vorjahr-y1`, dann `FOUR_EYES`; eigene Kasse `Z<n>` per API vor dem Einschalten): Anna zählt kurz und beantragt, Umbuchung aus der Kasse, Ole bestätigt → `409 count_changed` (`vos.expectAnswer`), lehnt ab; Anna zählt neu, Ole bestätigt in eigener Sitzung, Zählung und Differenzbuchung im Kassenbuch. Fotos: Zählseite mit Hinweis und Knopf, Wartemeldung, eigene Karte, fremde Karte, Bestätigungsdialog Anfang und Stückelung mit Knöpfen, Fehler `count_changed`.
- Doku: `docs/finanzen-verfahren.md` (Abschnitt 6 R4-g und Abschnitt 11 Schritt 5 R3-f mit Entscheidungsvermerk vom 2026-12-01, Abschnitt 16 Kurzfassung, Aktionstabelle, neuer Punkt „Zählung mit Differenz“ mit Sicherheitsliste, Lesen, Routentabelle, Oberfläche, Benachrichtigung, Aufbewahrung, Später ohne F4d-vii, Änderungsverzeichnis), `docs/datenschutz/finanzen.md` (Eintrag `approvals`, Benachrichtigung, R3-f-Vermerk jetzt mit Entscheidung), Hilfe de/en `finanzen-vier-augen` (#umfang ehrlich, neuer Abschnitt `#zaehlung`, 35 Zeilen), `finanzen-zaehlen#differenz` (57 Zeilen), `finanzen-freigaben` (60 Zeilen), README, `module.json` 2026.11.61.

Prüfungen (auf dem committeten Stand 68c66de1): `./scripts/check` – grün („✓ all checks passed“, `# skipped 0`). `./scripts/browsercheck --module finanzen` – Exit 0, 135 passed (der Selbsttest „absichtlich gescheitert“ scheitert wie vorgesehen); „Zählung mit Differenz mit Freigabe“ grün in mobile-hell, mobile-dunkel, desktop-hell, desktop-dunkel. Kein fremder Test an einem Zeitlimit gescheitert.

Review-Punkte: – (Runde 1)

Entscheidung des Maintainers (2026-12-01): **Variante A** – Zählung und Differenzbuchung entstehen erst mit der Bestätigung der zweiten Person; Buchungstag bleibt der Zähltag; bei Bestätigung nach mehr als einem Tag ist die Buchung eine sichtbare Nachbuchung; bis dahin gilt die Kasse als nicht gezählt; bei Ablehnung oder Ablauf gibt es keine Zählung. Vermerkt in `docs/finanzen-verfahren.md` (Abschnitte 6 und 11) und im R3-f-Punkt von `docs/datenschutz/finanzen.md`.

Entscheidungen (nachträglich prüfen) – als festgelegt umgesetzt:
1. Unter Vier-Augen nur LEDGER mit Differenz ≠ 0, ohne Betragsgrenze; OPEN_TILL-Losung ist keine Differenz.
2. Eine Aktion `COUNT_DIFFERENCE`, Bezug das Konto; je Kasse höchstens ein Antrag; eine Zählung ohne Differenz bleibt während des Antrags erlaubt und macht ihn ungültig (`count_changed` beim Bestätigen, Antrag bleibt PENDING).
3. Prüfwert `mode` + `book_cents` + `last_count_id`, Fehler das bestehende `count_changed` mit eigenen Texten im Freigabe-Kontext.
4. Bestätigen `buchen` oder `bestaetigen`; Teilkasse sieht und zieht zurück, bestätigt nie.
5. Kategorienamen in der Ansicht ergänzt (`categories`), nicht in der Payload.
6. Zähl-Erinnerung unverändert, ein wartender Antrag zählt nicht als Zählung.

Hinweise für Reviewer:
- **Migration beim Merge in 0025 umbenennen** (Datei heißt hier `0024_approvals_count_difference.sql`).
- **Version 2026.11.61** statt der in der Spec genannten .60 (.59 F8-v, .60 F8-ii-b laufen vorher); Überschneidungen in `module.json` (nur Version), README-Kopf (neuer Eintrag vorne) und Änderungsverzeichnis (neue letzte Zeile) sind beim Merge leicht aufzulösen.
- Reihenfolge der Prüfungen beim Bestätigen: erst Prüfwert, dann alle Prüfungen von `saveCount`. Inaktive Kasse und geschlossenes Jahr ändern den Prüfwert nicht und kommen deshalb als `account_inactive` bzw. `year_closed` (getestet).
- `SaveCount` fragt den Schalter erst nach der Begründungsprüfung, vor dem Buchen; ein Fehler bei den Zeilen kommt dann aus dem Probelauf des Antrags (dieselben Fehler).
- `approvalCountMine` existiert, obwohl die anfragende Person `count_changed` an der Freigabe praktisch nicht erhält (sie kann nicht bestätigen); so verlangt es die Spec, ihre Karte sagt dasselbe im `mineText`.
- Der Hinweis auf der Zählseite steht laut Spec direkt über dem Knopf, nicht am Seitenanfang (die Seite ist kein Dialog).

## Merge mit main
`git merge main` (52660a4c, F8-ii-b, finanzen 2026.11.60) als d5fa5164. Konflikte: `module.json` (Version → **2026.11.62**), README-Kopf (F4d-vii vorn, danach der F8-ii-b-Eintrag von main, dann der Rest; Zeilen `/inbox` von main, `/approvals` und `/count` von hier), Änderungsverzeichnis der Verfahrensdoku (Zeile .60 F8-ii-b von main, danach .62 F4d-vii). Migration per `git mv` in `0025_approvals_count_difference.sql` umbenannt, Inhalt unverändert (Kopfkommentar nennt keine eigene Nummer). Go-Tests des Moduls danach grün. F8-v (.61) wird beim eigenen Merge noch einen kleinen Textkonflikt an denselben Stellen ergeben.

## Runde 2
Status: FERTIG
Commits: d5fa5164 Merge branch 'main' into factory/finanzen-f4d-vii-zaehldifferenz-b40a · b7aa19b1 finanzen: clearer count request texts, labelled dialog help (F4d-vii)
Geändert:
- `web/finanzen/src/pages/count.tsx` – bei `gated` die Antrags-Fassung von „Fehlbetrag/Überschuss wird … gebucht“ und „Die Zählung wird … gespeichert“; Wartemeldung mit Frist aus `approval.expires_at`, nächstem Schritt (je `notified`), „nicht buchen, nicht neu zählen“ und Grund für fehlenden Druck.
- `web/finanzen/src/pages/approvals.tsx` – Hilfe im Bestätigungsdialog beschriftet („Hilfe zur Zählung“), Stückelung direkt nach der Differenz, „Bestätigt wird“ nur noch auf der Karte, Kategorie-Zeile ohne `wrap` (Wert bricht unter die Bezeichnung statt über die Spalte).
- `web/finanzen/src/locales/de.json`, `en.json` – neue/geänderte Texte `countApproval.{hint,final,differenceHintIn,differenceHintOut,requested,until,next.sent,next.tell,keep,notCounted}`, `card.confirmText` (Nachbuchung), `card.dialogHelp`.
- `web/finanzen/src/count-approval.test.tsx` – vitest: Sätze über dem Knopf für Vier-Augen Fehlbetrag/Überschuss, ohne Vier-Augen, ohne Differenz, offene Ladenkasse; Wartemeldung mit Frist, `next.sent`/`next.tell`, `keep`; Hinweis nennt „nicht schließen“; Dialog ohne doppelten Satz, Stückelung vor Begründung, Nachbuchung, Hilfe mit Text.
- `web/e2e/flows/finanzen-vorjahr/freigaben.spec.ts` – Foto 01 mit `show(request)` (Mitte) und Prüfung, dass Hinweis und Knopf nicht verdeckt sind (`elementFromPoint`); Wartemeldung prüft `keep` und `next.sent`; Dialog-Fotos „Anfang“ und „Ende“, Hilfe-Link mit Text.
- `modules/finanzen/internal/approvalnotice/*`, `api/countapproval_test.go`, `docs/datenschutz/finanzen.md` – kürzerer Benachrichtigungstext „Zählung der Kasse K1 mit Differenz: Bitte prüfen und bestätigen (wer Buchen oder Bestätigen darf).“
- `store/countapproval_test.go` – Sonderfall „open till“ als eigener Test `TestApprovalCountDifferenceOtherBox`; `…Late` als Tabelle mit „1 Tag später → nicht late“ und „2 Tage später → late“. `store/countapproval.go` – Kommentar zum Umlegen des Schalters zwischen Sperre und Antrag.
- Hilfe de/en: `finanzen-vier-augen#zaehlung` (kein Zählprotokoll, nicht buchen/neu zählen, Nachbuchung erklärt, frei bleibt „Ausgabe oder Umbuchung, etwa auf eine Theke“), `finanzen-zaehlen#bericht` (Beleg und Zählprotokoll erst nach Bestätigung, Verweis), `finanzen-freigaben` (Satz klar gefasst). Zeilen unverändert 35/57/60, de = en.
- `docs/finanzen-verfahren.md` – Abschnitt 16: frei bleibende Umbuchung auf eine Theke, Prüfhinweis und „Später“ um Umbuchungen kurz vor einer Zählung erweitert; Oberfläche F4d-vii an die neuen Texte angepasst, roter Knopf begründet.

Prüfungen (auf b7aa19b1): `./scripts/check` – grün („✓ all checks passed“, `# skipped 0`). `./scripts/browsercheck --module finanzen` – Exit 0, **Summe 96/96 grün**, **Tests: 211 bestanden**, Vorjahr-Durchgang grün, Bericht `.cache/browsercheck/20261201T151322Z`. Kein fremder Test an einem Zeitlimit gescheitert, keine Wiederholung.

Fotos (relativ zu WT, je `mobile-hell` und `mobile-dunkel`) unter `.cache/browsercheck/20261201T151322Z/vorjahr/screenshots/finanzen-vorjahr/freigaben/<projekt>/zahlung-mit-differenz-mit-freigabe/`:
- `01-zahlung-mit-differenz-hinweis-und-knopf.png` (Antrags-Satz, Hinweis und Knopf im Bild über der Navigation)
- `02-zahlung-mit-differenz-beantragt.png` (Wartemeldung)
- `05-freigaben-zahlung-bestatigen-anfang.png`, `06-freigaben-zahlung-bestatigen-ende.png` (Dialog)

Review-Punkte:
- UX 1 (Widersprüchliche Sätze) – behoben: bei Vier-Augen + Differenz „Die Zählung wird erst gespeichert, wenn eine zweite Person bestätigt.“ und „Der Fehlbetrag/Überschuss wird erst … gebucht, wenn eine zweite Person bestätigt.“ (steht damit schon bei der Differenz); sonst unverändert.
- UX 2 (Wartemeldung) – behoben: Frist mit Datum, nächster Schritt, nicht buchen/neu zählen, Grund für fehlenden Druck. **Abweichung:** Statt „wer Buchen oder Bestätigen darf, bekommt eine Nachricht“ steht „Alle mit der Rolle für Benachrichtigungen bekommen eine Nachricht. Gehört die zweite Person nicht dazu, sag ihr Bescheid …“, denn die Nachricht geht an `notify_role`, nicht an alle mit Buchen/Bestätigen – der vorgeschlagene Satz wäre sachlich falsch. Ohne Nachricht: „Es geht keine Nachricht hinaus. Sag der zweiten Person Bescheid …“.
- UX 3 (Folge „nicht gezählt“) – behoben: Hinweis „… gilt die Kasse als nicht gezählt und lässt sich nicht schließen.“ Hinweis bleibt direkt über dem Knopf; die Differenz-Stelle trägt jetzt den Antrags-Satz.
- UI 2 (Hilfe nur Symbol) – behoben: sichtbarer Text „Hilfe zur Zählung“.
- UI 1 / UX 6 (roter Knopf „Differenz buchen“) – bewusst nicht geändert, einheitlich mit allen Freigaben (Storno, Abschluss, Festkasse, Kontoänderung: Bestätigen ist endgültig); die Frage für alle Freigaben steht im Backlog.
- UI 3 (Foto 01) – behoben, Hinweis und Knopf im Bild und nicht verdeckt (geprüft). UI 4 (Kategorie-Zeile) – behoben. UI 5 – nur Hinweis, nichts zu tun.
- UX 5 (doppelter Satz, Stückelung nach Differenz) – behoben. UX 8 (Nachbuchung) – behoben in Dialog und Hilfe. UX 10 (Satz Freigaben-Hilfe) – behoben. UX 11 (Benachrichtigung) – gekürzt. UX 14 (`#bericht`) – behoben. UX 4, 7, 9, 12, 13 – ohne Handlungsbedarf.
- Security 1 – behoben in Hilfe de/en und Verfahrensdoku (inkl. Prüfhinweis und „Später“).
- Code 1 – Kommentar ergänzt, kein Code. Code 2 – eigener Test. Code 3 – Kästchen R3-f bleibt offen: es betrifft die Freigabe des ganzen Prüfpunkts, nicht nur die am 2026-12-01 entschiedene Frage (Variante A); der Beschluss steht weiter in Verfahrensdoku (Abschnitte 6 und 11) und Verarbeitungsverzeichnis. Code 4 – `spec.md` nicht angefasst (Datei des Spec-Writers); Beschluss vom 2026-12-01 bleibt in Runde 1 dieser Datei und in der Doku. Code 5 – ohne Eingriff (wie Review). Code 6 – Fall „1 Tag später → keine Nachbuchung“ ergänzt.

Offen für später: nichts aus den Reviews.

Hinweise für Reviewer:
- Version jetzt **2026.11.62**; F8-v (.61) gibt beim Merge noch einen Textkonflikt in README-Kopf und Änderungsverzeichnis.
- Die Frist in der Wartemeldung kommt aus `approval.expires_at` der 202-Antwort (Datum und Uhrzeit wie auf der Karte).
- Der Hinweis über dem Knopf nennt weiter den allgemeinen Benachrichtigungssatz (`approvalNotice.sent/tell`), die Wartemeldung den neuen, ausführlicheren.

## Merge mit main (2)
Status: FERTIG
Commits: b8c1a4d2 Merge branch 'main' into factory/finanzen-f4d-vii-zaehldifferenz-b40a · 191d7334 finanzen: drop unused help text of the count approval card
Geändert:
- `modules/finanzen/module.json` – Version 2026.11.62 behalten (main: .61).
- `modules/finanzen/README.md` – Kopf: Version 2026.11.62, F4d-vii vorn, danach der F8-v-Abschnitt aus main, dann F8-ii-b usw.; die Tabellenzeilen hat Git ohne Konflikt zusammengeführt.
- `docs/finanzen-verfahren.md` – Änderungsverzeichnis: .61 F8-v, danach .62 F4d-vii.
- `web/finanzen/src/locales/{de,en}.json` – unbenutzten Schlüssel `countApproval.card.help` entfernt (Niedrig aus review-code-2; benutzt wird nur `countApproval.card.dialogHelp`, auch nicht über `group()`/`${texts}.help`).
Fachlich nichts geändert; Migration bleibt `0025_approvals_count_difference.sql`.
Geprüft ohne Textkonflikt: `TestApprovalCountDifferenceYearEnd` sucht `cash_counted` per Schlüssel und verträgt den neuen Punkt `inbox_clear`; E2E-Liste `CHECKS` (years.ts) und `types.ts` enthalten beide Punkte in Reihenfolge des Kerns; Locales gültiges JSON und deckungsgleich (Test grün).
Prüfungen: ./scripts/check – grün („✓ all checks passed“, `# skipped 0`). ./scripts/browsercheck --module finanzen – Exit 0, Summe 96/96 grün, Tests: 211 bestanden, Ordner `.cache/browsercheck/20261201T153054Z`. Keine Wiederholung nötig.
Review-Punkte: Niedrig review-code-2 (`countApproval.card.help`) – behoben.
Hinweise für Reviewer: Nur Merge und eine Textschlüssel-Löschung.
