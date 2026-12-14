# Finanzen F4d-viii: Vier-Augen für Festkasse öffnen und schließen

## Ziel
Ist das Vier-Augen-Prinzip eingeschaltet, öffnet und schließt eine Person mit Einrichten und Buchen eine Festkasse heute noch allein. Dabei legt sie ein Konto an, bucht Wechselgeld um, gibt den Bestand zurück und deaktiviert die Kasse. Danach werden beide Schritte wie Storno und Jahresabschluss zum Antrag. Er wirkt erst, wenn eine zweite Person genau diesen Inhalt bestätigt. Ist der Schalter aus, ändert sich nichts.

## Umfang
- **Migration 0021** `store/migrations/0021_approvals_cash_box.sql`: Die Tabelle `approvals` wird umgebaut wie in 0018 (Trigger löschen, `approvals_new`, Zeilen 1:1 kopieren, Indizes und Trigger wörtlich neu). Die Aktionen kommen dazu:
  - `OPEN_CASH_BOX`: `object_id` = Kürzel (Muster `codePattern`), gleich `$.code`.
  - `CLOSE_CASH_BOX`: `object_id` = Konto-ID (36 Zeichen), gleich `$.account_id`.
  - Alle anderen CHECKs bleiben unverändert.
- **Payloads** sind kanonisch wie in F4d-i (Struct mit fester Feldfolge, SHA-256 der gespeicherten Bytes):
  - `OPEN_CASH_BOX`: `{"action","code","name","default_area","from_account_id","amount_cents","booked_on"}`, `default_area` schon aufgelöst (Vorgabe WGB).
  - `CLOSE_CASH_BOX`: `{"action","account_id","to_account_id","day","count_id","amount_cents"}`. `count_id` ist die letzte Zählung der Kasse. `amount_cents` ist der Bestand, der zurückgeht. Beide zusammen sind der **Prüfwert** des Kassenzustands.
- **Store** (`festkasse.go`, `approvals.go`), nach dem Muster `CloseYear`/`RequestClose`:
  - `OpenFestkasse` und `CloseCashBox` lesen `four_eyes` in ihrer Transaktion. Ist der Schalter an, ändern sie nichts und liefern `ErrFourEyes`.
  - Die Wirkung wird in `openFestkasse(tx, …)` und `closeCashBox(tx, …)` herausgezogen.
  - Neu sind `RequestOpenFestkasse` und `RequestCloseCashBox`. Sie lassen fällige Freigaben ablaufen und prüfen vorab alles, was die sofortige Aktion prüfen würde. Das geht als Probelauf der Wirkung in einem `SAVEPOINT`, der zurückgerollt wird, oder mit einer eigenen Prüffunktion. Es bleiben kein Konto, keine Buchung, keine Belegnummer und keine Protokollzeile übrig, und die Fehler sind dieselben. Danach folgt `insertApproval`.
  - `ConfirmApproval` bekommt zwei Zweige. Beide wirken als anfragende Person.
  - `CLOSE_CASH_BOX` vergleicht zuerst den Prüfwert: andere letzte Zählung oder anderer Bestand am Tag ergibt `ErrCashBoxChanged`. Danach laufen alle Prüfungen von `CloseCashBox` erneut.
  - `withAccounts` bleibt nur für REVERSE. Dadurch sieht eine Teilkasse die neuen Aktionen nicht.
- **API** (`api/festkasse.go`, `api/approvals.go`, Fehlerzuordnung in `server.go` eine Zeile):
  - `POST /api/festkassen` und `POST /api/accounts/{id}/close` antworten bei eingeschaltetem Schalter `202 {"approval","notified"}` (`approvalView`), sonst wie bisher.
  - Neuer Fehler `409 cash_box_changed`. Rechte und Routentabelle bleiben unverändert.
  - `mayDecide` bekommt neue Zweige: `finanzen.bestaetigen` **oder** (`finanzen.einrichten` **und** `finanzen.buchen`).
- **Benachrichtigung** `approvalnotice.Message`: zwei Texte über die bestehende Art `finanzen.approval`. Sie nennen nur das Kürzel der Kasse, zum Beispiel „Das Öffnen der Festkasse F2 wartet …“ und „Das Schließen der Kasse F2 wartet …“. Der Tagelauf schickt die Nachricht unverändert erneut.
- **Oberfläche** (`web/finanzen`):
  - `festkasse-dialog.tsx` und `close-box-dialog.tsx` zeigen bei `me.four_eyes` einen Hinweis. Die Knöpfe heißen dann „Öffnen beantragen“ und „Schließen beantragen“. Nach `202` erscheint „… beantragt – wartet auf Freigabe“ mit Link auf `/approvals` und dem Satz aus F4d-v nach `notified`. Das passiert auch, wenn der Schalter erst nach dem Öffnen des Dialogs umgelegt wurde.
  - `pages/approvals.tsx` bekommt je Aktion eine Karte. Titel „Festkasse {code} öffnen“ mit Name, Quelle, Betrag und Tag. Titel „Kasse {code} schließen“ mit Zielkonto, Tag der Zählung und Betrag. Der Bestätigungsdialog zeigt dieselben Angaben.
  - `lib/rights.ts`: `mayDecide` wie im Server.
  - `lib/errors.ts`, Kontext `approval`: `cash_box_changed`, `code_exists`, `not_counted`, `count_stale`, `count_new_year`, `target_counted`, `account_inactive`, `cash_negative`. Bei `cash_box_changed` rät der Text: „Antrag zurückziehen, neu zählen, neu beantragen“.
  - Texte über i18n in de und en, Material-3-Tokens, 360 px zuerst.
- **Doku und Version**:
  - `docs/finanzen-verfahren.md` Abschnitt 16 (Tabelle **Aktionen**, Routentabelle, „Später“ ohne F4d-viii) und Abschnitt 11 (Festkasse), dazu das Änderungsverzeichnis.
  - `docs/datenschutz/finanzen.md` (Inhalt der neuen Payloads).
  - Hilfe `docs/hilfe/{de,en}/finanzen-freigaben.md` und `finanzen-festkasse.md` (je ≤ 60 Zeilen).
  - finanzen **2026.11.55** in `module.json` und README. Das Manifest bekommt keine weitere Änderung.

## Nicht im Umfang
- Vier-Augen für andere Kontoänderungen: Konto anlegen oder deaktivieren unter Einrichten, Teilkassen-Zuordnung (F4d-vi).
- Differenz der Zählung (F4d-vii).
- Sperre von Buchungen oder Zählungen, solange ein Schließen wartet.
- Neue Rechte, neue Benachrichtigungsart, Notausgang im Modul.
- Prüfseite und Prüfbericht (F4d-iv).

## Akzeptanzkriterien
1. Migration 0021 übernimmt REVERSE-, FOUR_EYES_OFF- und CLOSE_YEAR-Zeilen (PENDING und entschieden) unverändert, und alle Trigger und CHECKs von 0018 gelten weiter. Eine OPEN_CASH_BOX-Zeile mit `$.code` ≠ `object_id` und eine CLOSE_CASH_BOX-Zeile mit `$.account_id` ≠ `object_id` scheitern am CHECK. `TestSchema` ist angepasst.
2. Mit `four_eyes = 0` antworten beide Routen wie bisher (`201`/`200`), und in `approvals` entsteht keine Zeile. Alle bestehenden Festkasse-Tests bleiben unverändert grün.
3. Mit Schalter an liefert `POST /api/festkassen` `202` mit PENDING `OPEN_CASH_BOX`. Es entsteht weder Konto noch Buchung, keine Belegnummer wird verbraucht, `APPROVAL`/`REQUESTED` ist geschrieben. Unzulässige Anträge scheitern sofort mit denselben Fehlern wie ohne Vier-Augen (`code_exists`, `cash_negative`, `year_closed`, `account_inactive`, `restore_unconfirmed`, `invalid`). Ein zweiter Antrag mit demselben Kürzel ergibt `409 approval_pending` (Tabellentest mit Zustand vorher und nachher).
4. Bestätigt ein anderes Konto `OPEN_CASH_BOX`, entstehen in derselben Transaktion Konto und Umbuchung. `created_by_sub`, `ACCOUNT_CHANGED` und `ENTRY_BOOKED` laufen auf die anfragende Person, `APPROVAL`/`CONFIRMED` auf die zweite, und die Kette prüft grün. Ist das Kürzel inzwischen vergeben oder deckt die Quelle den Betrag nicht mehr, kommt `code_exists` bzw. `cash_negative`. Dann wird alles zurückgerollt, und die Freigabe bleibt PENDING.
5. Mit Schalter an liefert `POST /api/accounts/{id}/close` `202` mit PENDING `CLOSE_CASH_BOX`. Die Payload enthält `count_id` und `amount_cents`, die Kasse bleibt aktiv, und der Bestand ändert sich nicht. Vorab scheitern `not_counted`, `count_stale`, `count_new_year`, `target_counted`, `account_inactive` und `invalid` sofort. Ein zweiter Antrag für dieselbe Kasse ergibt `409 approval_pending`.
6. Bestätigt ein anderes Konto `CLOSE_CASH_BOX`, wird der Bestand zurückgebucht, `cash_box_closings` geschrieben und die Kasse deaktiviert, alles im Namen der anfragenden Person. Gibt es nach dem Antrag eine neue Zählung am selben Tag oder einen anderen Bestand, kommt `409 cash_box_changed`. Bei einer Buchung nach der Zählung kommt `409 count_stale`. In beiden Fällen bleibt alles unverändert und die Freigabe PENDING (Tabellentest).
7. Rechte (Tabellentest `mayDecide` und Routen):
   - Bestätigen dürfen `bestaetigen` allein und `einrichten` + `buchen`.
   - `buchen` allein, `einrichten` allein und `abschliessen` allein erhalten `403` beim Bestätigen und Ablehnen und `404` beim Lesen.
   - Eine Teilkasse sieht keine der beiden Aktionen.
   - `same_person`, `payload_mismatch`, `expired` (7 Tage, Tagelauf), `approval_closed` und Zurückziehen gelten für beide Aktionen.
8. Nach dem Antrag geht genau eine Nachricht `finanzen.approval` an `notify_role`. Ihr Text nennt nur das Kürzel, keinen Namen, keinen Betrag und kein `sub` (Test der gesendeten Felder). `/vos/export` enthält die neuen Freigaben. `/vos/erase` zieht eigene offene zurück. `/vos/records` nennt die neuen Inhalte mit der Frist von 1 Jahr. Logs enthalten keine Payload.
9. Oberfläche (vitest mit Fake-Server):
   - Beide Dialoge zeigen bei `four_eyes` Hinweis und „… beantragen“, nach `202` die Wartemeldung mit Link und keine neue Kasse bzw. keine deaktivierte Kasse in der Liste.
   - Die Seite „Freigaben“ zeigt beide Karten mit Kürzel, Konten, Betrag und Tag. Die Knöpfe richten sich nach `mayDecide`.
   - Für `cash_box_changed` gibt es einen eigenen Text.
   - Alle neuen Texte gibt es in de und en (`i18n.test.tsx`, `no-fixed-colors.test.ts`).
10. Der Browserablauf `freigaben.spec.ts` (Durchgang „Vorjahr“, Sperre `finanzen-vier-augen`): Anna beantragt das Öffnen einer Festkasse, und Ole bestätigt. Anna zählt und beantragt das Schließen, und Ole bestätigt. Danach ist die Kasse inaktiv. `./scripts/browsercheck --module finanzen` endet mit Exit 0. Verfahrens- und Datenschutzdoku, Hilfe (≤ 60 Zeilen je Sprache) und Version 2026.11.55 sind angepasst, `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Bindung an den Inhalt wie in F4d-i: Die Wirkung liest nur die gespeicherte Payload. `same_person` wird über den `sub` geprüft, im Modul und per CHECK. Der Prüfwert verhindert, dass beim Schließen ein anderer Betrag wirkt als der, den die zweite Person gesehen hat.
- Keine neuen Rechte. Beantragen erfordert unverändert Einrichten **und** Buchen (R3-j). Bestätigen dürfen `bestaetigen` oder wer beide Rechte selbst hat. Zurückziehen darf immer die anfragende Person. Die Teilkasse ist ausgeschlossen wie bei FOUR_EYES_OFF und CLOSE_YEAR.
- Payload: Kürzel, Kassenname, Konten-IDs, Betrag und Tag, also Daten des Vereins. Der Kassenname soll laut Hilfe keine Namen von Personen enthalten. Zweck ist die Vier-Augen-Kontrolle, lit. f. Die Frist bleibt 1 Jahr ab Antrag (`retention.ApprovalRetainUntil`). Der dauerhafte Nachweis liegt in Buchung, Konto, `cash_box_closings` und `audit_log`.
- Modulgrenzen: nur Tabellen des Moduls, kein neuer Kernzugriff, keine Manifeständerung außer der Version.

## Bedienung
Kein Assistent, nur die bestehenden Dialoge und Karten, deshalb gibt es kein „Später“/„Jetzt nicht“. Alle Texte laufen über i18n (de + en). Bei 360 px stehen die Karten untereinander, und die Knöpfe sind mindestens 48 px groß.

## Vorbild
Eigenes Muster aus F4d-ii: `CloseYear` liefert `ErrFourEyes`, dann folgen `RequestClose` und `closeYear(tx)`. `checklist_sha256` dient dort als Stand-Schutz, hier übernommen als Prüfwert. Die Migration folgt 0018.

## Entscheidungen (nachträglich prüfen)
1. **Aktionsnamen** `OPEN_CASH_BOX` und `CLOSE_CASH_BOX`: Schließen gilt für jede aktive Barkasse, nicht nur für Festkassen.
2. **Bezug beim Öffnen ist das Kürzel.** Das Konto gibt es erst nach der Bestätigung. Das Kürzel verhindert zwei offene Anträge für dieselbe Kasse. Wer das Kürzel in der Zwischenzeit direkt vergibt, lässt die Bestätigung an `code_exists` scheitern.
3. **Prüfwert nur beim Schließen** (`count_id` + `amount_cents`, neuer Code `cash_box_changed`).
   - Beim Öffnen prüft die Umbuchung bei der Bestätigung ohnehin alles neu, also Quelle, Jahr, gezählte Tage und Kasse nicht negativ, wie beim Storno.
   - Ein Prüfwert über den ganzen Quellbestand würde jeden Antrag durch eine beliebige Buchung ungültig machen.
4. **Bestätigen:** `bestaetigen` **oder** `einrichten` + `buchen`. `mayDecide` wird dafür in Server und `lib/rights.ts` erweitert und kann jetzt „alle Rechte einer Gruppe“ prüfen.
   - Das entspricht der Logik von F4d-ii: die Kontrollrolle oder wer es selbst tun dürfte.
   - `buchen` allein reicht nicht, weil Öffnen und Schließen auch Kontoänderungen sind.
5. **Notausgang:** wie bei F4d-ii (Entscheidung vom 2026-11-30, Variante a). Die Verwaltung des Kerns gibt einem zweiten Konto `finanzen.bestaetigen`. Ein unbestätigter Antrag verfällt nach 7 Tagen. Die Hilfe sagt das.
6. **Buchen während eines offenen Schließ-Antrags bleibt möglich.** Es macht den Antrag ungültig (`count_stale`/`cash_box_changed`). Die Oberfläche rät dann: zurückziehen, neu zählen, neu beantragen.
7. Die Migration 0021 ist nötig, weil SQLite den CHECK auf `approvals.action` nicht ändern kann. Sie berührt 0020 (F8-ii) nicht.

## Später
- `- [ ] Finanzen Kleinkram (aus F4d-viii): Kassenbuch kennzeichnet eine Kasse mit offenem Schließ-Antrag („Schließen wartet auf Freigabe“) und Einrichten → Konten zeigt offene Öffnen-Anträge; Knopf „Kasse schließen“ wird dann zu „Zur Freigabe“ (≤ 4 AK)`
