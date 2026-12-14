## Runde 1
Status: FERTIG
Commits: ae465d82 beitraege: creditor data, mandate change, revoke, expiry, form (B2b)
Geändert:
- `modules/beitraege/internal/store/migrations/0004_creditor_amend.sql` – Gläubiger-Spalten in `settings` (Alles-oder-nichts-CHECK), `amend_smnda`/`amend_old_creditor_id`/`old_iban_enc`/`iban_changed_on` an `mandates` mit CHECKs, Tabelle `prenotices` (STRICT, CASCADE), Indizes.
- `internal/crypt/crypt.go` – `SealOld/OpenOld` (AAD `mandates.iban\0<id>\0amended`) und `SealCreditor/OpenCreditor` (AAD `settings.creditor_iban`); gemeinsame `seal/open`.
- `internal/store/creditor.go` – `ValidCreditorID` (Mod 97-10 ohne Stellen 5–7, DE 18, sonst 8–35), `PutCreditor` mit Audit und `amend_old_creditor_id` an aktiven Mandaten, `Creditor` (maskiert).
- `internal/store/mandates.go` – `MandateExpiryMonths`, `MandateExpiresOn`, `PrenoticePlanDraft`, gemeinsamer Monatsend-Helfer `addMonthsClamped` (auch für `MandateRetainUntil`), neue Listenfelder `amend_pending`/`iban_changed_on`/`expires_on`, Dublettenprüfung nur gegen aktive Mandate (`checkIBANFree`), Member-Export mit `mandate_holds` (`held`), alter IBAN, `iban_changed_on` und `prenotices` für den Kontoinhaber.
- `internal/store/mandatechange.go` – `ChangeMandate` (PATCH), `RevokeMandate`, `ExpireMandates`.
- `internal/store/mandateprint.go` – Fälligkeitsplan (offene Posten ab heute + `computePlan` für laufendes und nächstes Jahr, je Tag summiert), `MandatePrintForm` und `HolderPrintReport`: Rendern im Callback innerhalb der Transaktion, dadurch ohne Audit keine Seite und keine `prenotices`; `Prenotices`.
- `internal/store/charges.go` – `planInputFor` aus `prepareRun` herausgelöst (vom Plan mitgenutzt), Verhalten unverändert.
- `internal/store/audit.go` – Aktion `CREDITOR_CHANGED`, neue Details, `object_id` NULL bei leerer Kennung.
- `internal/store/subjects.go`, `store.go` – Konto-Export/-Erase um `creditor_changed_by_sub` und `prenotices.created_by_sub`; `mustExist` nimmt `querier`.
- `internal/printout/` (neu) – Druckseiten mit `html/template`, Texte de/en in Go, eingebettetes CSS mit Hash-CSP, kein Skript.
- `internal/api/` – Routen, `PATCH` mit 64 KiB/JSON-Prüfung in `api()`, `409 creditor_missing`, `GET /api/settings` mit `creditor`, Records `prenotices` und `creditor_by`, Mandats-Records/Audit/TOMs ergänzt.
- `cmd/beitraege/main.go` – `ExpireMandates` im Tageslauf vor `PurgeMandates`, loggt nur die Anzahl.
- Tests: `store/creditor_test.go` (Gläubiger-ID, `MandateExpiresOn`, Grep-Test „36“, Verfall mit Uhr, Migration 0004 auf B2a-DB, Spalten-CHECKs, Fälligkeitsplan), `api/creditor_test.go` (Gläubiger, PATCH, Widerruf, Formular mit Golden-Files de/en, Auskunft mit Golden-Files, ohne Gläubiger, ohne Schlüssel, gesperrter Kontoinhaber im Export, Konto-Export/-Erase, Log-Test), `printout_test.go`, Rollen- und Records-Tests erweitert, `crypt_test.go`.
- `docs/datenschutz/beitraege.md`, `modules/beitraege/README.md`, `module.json` (2026.11.7) – Records, Verfall mit Beispiel, Druckseiten, „Prüfpunkt R1/R2/R3“ (+R4), Routen, Bundesbank-Hinweis (R5).
Prüfungen: ./scripts/check – grün
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Abweichung/Ergänzung: `PATCH` nimmt zusätzlich `allow_duplicate` (wie `POST /api/mandates`), sonst käme eine gewollte Dublette (Geschwister bei einem Elternteil mit zweitem Mandat) nicht durch. Mindestens `holder_name` oder `iban` ist Pflicht (`400 invalid`). Dieselbe IBAN nochmal ist keine Änderung (kein SMNDA).
- Formular und Auskunft sind `POST` mit `{lang}` (JSON), Antwort `text/html`. Der Formular-Druck an einem beendeten Mandat ergibt `409 mandate_ended`; die Auskunft geht auch für beendete Mandate. Das Formular braucht den Kern (Zugehörigkeiten und Namen) – sonst `503 core_unavailable`.
- Widerruf braucht nur `KeyForMandateWrite` (kein Schlüsselmaterial): ohne Schlüssel `503`, mit falschem Schlüssel geht er durch – wie `DELETE` in B2a.
- `amend_old_creditor_id` und `old_iban_enc` setzen auch `updated_by_sub`/`updated_at` am Mandat.
- Der Verfall setzt `updated_by_sub` nicht (Modul handelt), Audit mit `sub` NULL.
- Art.-14-Text nennt die Aufbewahrungsfrist aus `MandateRetainMonths`; „Quelle“ ist „das Mitglied, für das Sie zahlen“ – Teil von R3.5.
- Golden-Files: `modules/beitraege/internal/api/testdata/{form,holder_report}_{de,en}.html`, neu schreiben mit `go test ./modules/beitraege/internal/api -run 'TestMandateForm|TestHolderReport' -update`.

## Runde 2
Status: FERTIG
Commits: 78acd460 beitraege: clearer texts on the mandate form and holder report
Geändert:
- `internal/printout/printout.go` – alle Texte de/en überarbeitet (Details unten), Art.-14-Hinweis als Frage/Antwort-Liste, Spalte „Wofür“ im Plan, getrennte Spalten „Angekündigt am“/„Angekündigt durch“ in der Auskunft, `sentence()` gegen „e. V..“, englisches Datum `2 Jan 2006`, Zeiträume in Worten (`3. Quartal 2027`, `Q3 2027`, `August 2027`, `2. Halbjahr 2027`), Leertext für Mandat ohne Mitglieder; `Form` nimmt zusätzlich die Namen der Beitragsarten; Tabellen über `aria-labelledby` an der einzigen Überschrift statt verstecktem `<caption>`.
- `internal/printout/print.css` – `.draft` inline neben dem Erklärsatz, `.small`, `.qa` (CSP-Hash ändert sich automatisch).
- `internal/store/mandateprint.go` – `PlanLine.Items []PlanItem` (Beitragsart, Zeitraum, Anzahl Mitglieder, Betrag) je Tag; Summe je Tag und `prenotices` unverändert.
- `internal/api/mandates.go` – Formular lädt die Beitragsarten aus dem Zwischenspeicher (`Directory.FeeTypes`, Fehler → `503 core_unavailable` wie die Namen).
- Tests: `store/creditor_test.go` (Plan mit Posten, ein Tag mit zwei Posten), `printout_test.go` (`TestFormPlanItems`: mehrere Posten mit Betrag, unbekannte Beitragsart, alle Zeitraumarten, kein „e. V..“; `TestSentence`), `api/creditor_test.go` (neue Pflichtstrings, `TestMandateFormEmpty` mit Golden-Files `form_empty_{de,en}.html`), alle Golden-Files neu.
- `modules/beitraege/README.md`, `docs/datenschutz/beitraege.md` – Plan-Zeilen mit Beitragsart/Zeitraum, Art.-14-Gliederung und Kontaktweg.
Prüfungen: ./scripts/check – grün
Review-Punkte (review-ux-1.md):
1. „Entwurf“ – behoben: steht jetzt mit Satz „Dieser Plan ist vorläufig: Beträge und Termine können sich noch ändern … Ändert sich etwas, kündigen wir es Ihnen vor dem Einzug an. Ihre Unterschrift gilt für das Mandat, nicht für diese Beträge.“ Inhaltlich nichts Neues (Ankündigung vor Änderung stand schon in PlanNote); gehört zu R2.
2. Doppelte Überschrift – behoben: eine Überschrift „Wann wir wie viel abbuchen (Vorabankündigung)“ bzw. „Angekündigte Abbuchungen (Vorabankündigungen)“, Tabelle per `aria-labelledby`; ein Satz erklärt die Vorabankündigung.
3. Wofür – behoben: Formular mit Spalte „Wofür“ (z. B. „Beitragsart 0, 2028 für 2 Mitglieder“; mehrere Posten an einem Tag je mit Betrag). Die Auskunft liest gespeicherte `prenotices` ohne Postenbezug; dort steht stattdessen der vom Review angebotene Hinweis „Ein Betrag kann die Beiträge mehrerer Mitglieder und Zeiträume zusammenfassen.“ (kein Schemaeingriff).
4. Art.-14 – behoben: Liste „Wer ist verantwortlich? / Woher? / Wozu? / Warum dürfen wir das? / Wie lange? / Welche Rechte? / Wie erreichen Sie uns?“. Rechtsgrundlage (lit. f), Frist (`MandateRetainMonths`) und Rechte unverändert, nur in Alltagssprache mit den Fachwörtern in Klammern. Kontakt: Die Gläubigerdaten haben nur Name und Postanschrift (keine E-Mail/Telefon im Modul), daher „Schreiben Sie an die Anschrift unter ‚Wer ist verantwortlich?‘ und nennen Sie die Mandatsreferenz …“.
5. Bisherige IBAN – behoben, aber **nicht** mit dem Vorschlag des Reviews: Nach Konzept 5.3/SMNDA wird ab dem nächsten Einzug schon die neue IBAN belastet (mit Änderungsmeldung an die Bank); die alte bleibt nur bis zum gebuchten Einzug gespeichert. Text jetzt: Label „Bisherige IBAN“ und Satz „Wird nicht mehr belastet. Ab dem nächsten Einzug buchen wir von der neuen IBAN ab und melden Ihrer Bank dabei den Kontowechsel; bis dahin bewahren wir die bisherige IBAN auf.“
6. Spalte „Art“ – behoben: „Angekündigt am“ / „Angekündigt durch“ mit „das Mandatsformular“ (en „the mandate form“).
7. Erklärzeile Begriffe – behoben (kleine Schrift unter den Gläubigerangaben, SEPA-Begriffe bleiben).
8. „Wenden Sie sich dafür an Ihre Bank.“ – behoben als eigener Absatz nach dem unveränderten Pflichttext (en „Contact your bank for this.“).
9. „e. V..“ – behoben über `sentence()`; englisches Datum jetzt „15 Jul 2027“.
10. „Ändern sie sich“ – behoben: „Wenn sich Beträge oder Termine ändern, kündigen wir das vorher an.“
11. Druckhinweis Handy – behoben.
12. Zustände – behoben für leeren Plan und Mandat ohne Mitglieder (Golden-Files `form_empty_*`, Leertexte über den Katalog de/en). Eine fehlende Gläubiger-Anschrift gibt es nicht (Pflichtfeld, Alles-oder-nichts-CHECK; ohne Gläubiger `409 creditor_missing`); die Anschrift des Kontoinhabers ist ein Leerfeld zum Ausfüllen.
Hinweise für Reviewer:
- Rechtsinhalte (Fristen, Erstattungs-Pflichttext, Ermächtigung, lit. b/f) sind wortgleich bzw. sinngleich; der Entwurf-Satz und die Art.-14-Formulierung gehören zu R2/R3.5 beim Maintainer.
- Der Satz zur alten IBAN beschreibt das Soll nach B3a; ein Lauf, der vor der Änderung erstellt, aber noch nicht gebucht ist, könnte noch die alte IBAN tragen – das regelt B3a.
- Die Summe je Tag (und damit `prenotices`) ist gleich geblieben; neu ist nur die Aufteilung `Items`.
