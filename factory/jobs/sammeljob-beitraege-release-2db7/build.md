## Runde 1
Status: FERTIG
Commits:
- bab5d8d6 beitraege: report the right old creditor ID after two changes
- 40661664 beitraege: offer the members of the item for a return's bank fee

Geändert:
- `modules/beitraege/internal/store/migrations/0010_collection_creditor.sql` – neu: `collections.creditor_id` (NULL bei alten Läufen, CHECK wie `amend_old_creditor_id`), Trigger `collections_immutable` neu mit `NEW.creditor_id IS OLD.creditor_id`.
- `store/collections.go` – `CreateCollection` speichert die Gläubiger-ID der Datei (dieselbe Transaktion, dieselbe `creditor()`-Zeile wie `buildFile`); `SetCollectionState` reicht `creditor_id` an `book`; `CollectionItem.Members` (JSON `members`) aus `collection_item_charges` → `charges.member`, sortiert, `DISTINCT`, nie `null`.
- `store/booking.go` – `creditorNote`: Gläubigerdaten seit dem Anlegen unverändert → wie bisher (gemeldete alte ID leeren); geändert und Lauf kennt seine ID → an jedem Mandat des Laufs `amend_old_creditor_id = collections.creditor_id`, oder leeren, wenn das die heutige ID ist; NULL (Lauf vor 0010) → wie bisher. Nicht, wenn das Mandat schon einen späteren gebuchten Einzug hat (`last_collected_on` > Ausführungstag).
- `store/creditor.go` – `PutCreditor` leert nach einem ID-Wechsel `amend_old_creditor_id`, wo es der neuen ID gleicht (A→B→A), mit `updated_by_sub`/`updated_at`.
- `store/ledger_test.go` – `downgrade` (Test von 0009) nimmt vorher 0010 zurück (`undo0010`), sonst liefe 0009 nicht neu.
- `store/creditor_twice_test.go`, `api/collection_members_test.go`, `api/testdata/collection_creditor_twice.xml` – Tests (unten).
- `scripts/xsdcheck-pain008` – Alpine hat `libxml2 2.13.9-r3` entfernt (Skript endete mit „xmllint ließ sich im Image nicht installieren“), Pin auf `-r5`; danach alle Golden-Dateien gültig.
- `web/beitraege/src/components/return-dialog.tsx`, `types.ts` – Dialog nimmt `item.members`; `useMandates`, Lade-/Fehlerzustand, „kein Zahler“ und `MemberPicker` entfallen.
- `web/beitraege/src/locales/{de,en}.json` – `returns.mandatesError`, `returns.mandatesFirst`, `returns.feeMemberPick`, `returns.feeMemberNoPayer` gelöscht (ungenutzt).
- `web/beitraege/src/test/{data,fake-server}.ts`, `collections.test.tsx` – Fixture mit `members`, Fake prüft `fee_member` gegen `item.members`; Tests angepasst/neu.
- `web/e2e/flows/beitraege/ruecklastschrift.spec.ts` – neuer Browserfluss: Lauf-Detail `BOOKED` per `page.route`, Dialog mit zwei Mitgliedern, Foto, „Abbrechen“.
- `modules/beitraege/README.md`, `docs/datenschutz/beitraege.md`, `docs/hilfe/{de,en}/beitraege-einzug.md` – `creditor_id`, `members`, Buchungsregel, A→B→A, Gebühr trägt ein Mitglied des Postens.
- `modules/beitraege/module.json` – 2026.11.24.

Akzeptanzkriterien:
1. `booking.go` (`creditorNote`, `bookMandate`), `collections.go` (Insert `creditor_id`). Tests: `store.TestCreditorChangedTwice/BOOKED` (Mandat Y, nächste Datei `CdtrSchmeId` Z, `OrgnlCdtrSchmeId` [Y] per `encoding/xml`), `api.TestCollectionCreditorTwiceFile` (Golden `api/testdata/collection_creditor_twice.xml`, `scripts/xsdcheck-pain008` grün: 12/12 Dateien gültig). Zusätzlich `TestCreditorChangedBackAfterCreating` (X→Y, L1, Y→X: Y) und `TestCreditorDataChangedAfterCreating` (nur Name geändert: geleert).
2. `store.TestCreditorChangedTwice/REJECTED` (bleibt X, Datei meldet X); bestehende `TestBookAmendments` (Fälle „old creditor cleared“, „creditor changed again after creating“, „item without report, creditor changed after creating“) und `TestRejectCollection` in `booking_test.go` unverändert grün.
3. `store.TestMigration0010`: Migrationen vor 0010 und 0010 selbst über `fs.Glob` + Präfix `migrations/0010_` gefunden; DB mit Läufen in allen fünf Zuständen (mit Posten und Zuordnungen); Zeilen von `collections`, `collection_items`, `collection_item_charges` byte-gleich (quote()-Vergleich), `creditor_id` überall NULL; je Zustand scheitern `UPDATE` auf `creditor_id`, `msg_id`, `collection_date`, `count`, `total_cents`, `creditor_iban_last4`, `file_sha256`, `created_at`, `retain_until`, `created_by_sub` (≠ NULL), `id` am Trigger; Leeren der Subs geht; der alte `SUBMITTED`-Lauf bucht wie bisher (gemeldete alte ID geleert, unbeteiligtes Mandat behält seine). `TestMigration0010OldCollectionChangedAfter`: alter Lauf, ID danach geändert → bleibt wie bisher. `creditor_id = NULL`/andere ID auf einem neuen Lauf scheitert (in `TestCreditorChangedTwice`).
4. `creditor.go`. Test `store.TestCreditorBackAndForth`: `amend_old_creditor_id` leer, `AmendPending` false, genau ein `MANDATE_CHANGED`/`CREDITOR` bleibt, nächste Datei ohne `OrgnlCdtrSchmeId` und `AmdmntInd true`.
5. `collections.go` (`collectionItems`). Tests: `api.TestCollectionMembersAPI` (Detail mit `members` je Posten, sortiert, ohne Doppelte; Liste ohne `"items"`/`"members"`; alle Pseudonyme stehen auch in `GET /api/charges` desselben Lesekontos), `store.TestCollectionItemMembers` (zwei Posten von A → A einmal).
6. Server unverändert (`returnFee` prüfte schon gegen die Posten). Tests: `api.TestReturnFeeMemberOfItemAPI` (VFL-2: Cleo eingezogen, danach zahlt nur Dora; `fee_member` Dora → `400 invalid`, Cleo → `201`, Gebühr bei Cleo), `store.TestCollectionItemMembers` (dasselbe auf Store-Ebene).
7. `return-dialog.tsx`. vitest in `collections.test.tsx`: „with one member in the item asks nobody …“ (Mandat zahlt heute Clara, Text „Die Gebühr trägt Anna Ahorn.“, keine Auswahl), „offers the members of the item when the mandate has no payers / other payers today“ (Radios Anna/Bernd, gesendet `m-anna`), „… one of two members of the item must be chosen …“.
8. vitest „books the fee without the mandates: the dialog never asks for them, even when they fail“ (3× `500` auf `/api/mandates` vorgemerkt, Buchung mit Gebühr klappt, 0 Aufrufe) und „the members of the item show at once, without waiting for the server“ (ersetzt die beiden Tests zum Lade-/Fehlerzustand der Mandate).
9. README (Routen `GET /api/collections/{id}`, `POST …/state`, Datei A→B→A, Bankgebühr), Datenschutz (Zeile `collections` mit `creditor_id`, Empfängerspalte `collection_items` mit `members`), Hilfe de/en (Bankgebühr). Version 2026.11.24. `./scripts/check` grün.
10. Nicht gebaut, und laut Auftrag keine Änderung unter `factory/`. Für den Orchestrator:
    - In `factory/ideen.md` zu streichen/kürzen: Zeile 21 (B2b) „amend_old_creditor_id bei A→B→A (B3a ignorieren)“ und „prenotices-Duplikate bei Mehrfachdruck (B3b: je Tag jüngste Zeile)“; Zeile 20 (B2a) „Member-Export nach Erase ohne Mandate trotz mandate_holds (mit B2b ansehen)“; Zeile 22 (B3a-2) „Gläubiger-ID am Lauf speichern (doppelter Gläubigerwechsel X→Y→Z meldet X statt Y)“; Zeile 30 (B5-iii) „Rücklastschrift-Dialog nennt Unumkehrbarkeit“, „Lade-/Fehlerhinweis wenn /api/mandates im Dialog fehlt“ (entfällt mit diesem Job), „Wiedereinzug-Häkchen beim Tageswechsel zurücksetzen“; Zeile 32 ganz (B5-iii Backend, `members`); Zeile 113 „Storno einer falsch erfassten Zahlung fehlt …“ wandert in den Backlog (unten). README-Satz `since` (B3b-2) und B5-i-Punkte laut Spec erledigt – falls noch in ideen.md.
    - Neue Backlog-Zeile unter „# Späteres Release“, Wortlaut:
      `- [ ] Beiträge: Storno einer falsch erfassten Zahlung (B9-i, Kategorie a) – heute nur über Erstattung, das bläht Einnahmen und Ausgaben in der Kasse auf; braucht neue Zahlungsart oder Gegenbuchung (Umbau der CHECK-Regel in payments, migrations/0002), Wirkung auf die Tagessummen im Feed (neue Revision) und auf schon in der Kasse gebuchte Vorschläge. Buchungsregel – Entscheidung des Maintainers nötig, bevor die Fabrik startet.`

Prüfungen:
- `./scripts/check` auf dem committeten Stand (40661664) – grün, siehe unten „Endstand“.
- `./scripts/xsdcheck-pain008` – „✓ alle Dateien gültig“ (12 Dateien inkl. `collection_creditor_twice.xml`).
- `./scripts/browsercheck --module beitraege` – siehe unten „Endstand“.

Entscheidungen:
- **Buchungsregel für alle Mandate des Laufs**, nicht nur für Posten, die eine alte ID gemeldet haben: Nach dem Buchen kennt die Bank für jedes Mandat des Laufs dessen Gläubiger-ID. Ausnahme: Ein späterer Einzug des Mandats ist schon gebucht (`last_collected_on` > Tag) – dann gilt dessen ID, das Buchen fasst das Feld nicht an.
- **Gleiche ID nach Änderung nur der Stammdaten** (Name/Anschrift/Konto nach dem Anlegen): Bisher blieb die gemeldete alte ID stehen und wurde ein zweites Mal gemeldet; jetzt wird sie geleert, weil `creditor_id` des Laufs = heutige ID. Gilt nur für Läufe ab 0010.
- **A→B→A ohne eigenen Prüfprotokoll-Eintrag**: Das Leeren steht unter `CREDITOR_CHANGED` (gibt es schon) und setzt `updated_by_sub`; kein neues Detail im Prüfprotokoll (kein neuer Wortlaut in der Kassenprüfung).
- **`members` auch in den anderen Antworten mit Posten** (`POST /api/collections`, `POST …/state`, `item` der Rücklastschrift): Sie liefern dasselbe Lauf-Detail und brauchen `beitraege.einziehen` (⊇ `lesen`); sonst verlöre die Oberfläche die Mitglieder nach einem Zustandswechsel. Die Liste `GET /api/collections` hat weiter keine Posten.
- **Kein Mitglied im Posten** (nur möglich, wenn Sollposten vor dem Lauf gelöscht wären): Dialog zeigt keine Auswahl, „Buchen“ mit Gebühr bleibt mit „Wähle, wer die Gebühr trägt.“ gesperrt; der Server lehnte ohnehin ab.
- **Browsercheck mit gespieltem Lauf**: Ein Lauf lässt sich erst ab dem Ausführungstag buchen, den der Check nie erreicht (so auch `einzug.spec.ts`). Der neue Fluss spielt deshalb nur `GET /api/collections/<e2e-id>` per `page.route` (wie `kern-update`/`eingangskorb`) und sendet nichts. Kein Eingriff in `core/cmd/vos-testcore`.
- **`scripts/xsdcheck-pain008`** gepinnte Paketversion angehoben (nur `-r3` → `-r5`), weil die Vorgabe „Test gegen das XSD“ sonst nicht lief.

Offen für später: nur das Storno (Kategorie a, Maintainer-Entscheidung, Wortlaut oben).

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- `booking.go`: Die drei Fälle in `bookMandate` (`switch`) und die Bedingung `!later`.
- Golden-Dateien in `sepa/testdata` und `api/testdata/collection.xml` unverändert (byte-gleich, `git diff` leer).
- `TestMigration0009` nimmt jetzt 0010 per `undo0010` zurück (DROP COLUMN + alter Trigger aus 0006 gelesen).

Endstand (Commit 40661664, nacheinander, kein paralleler eigener Lauf):
- `./scripts/check` – „✓ all checks passed“, `# skipped 0`; Go-Pakete von beitraege ok; vitest beitraege 535/535 (ui 91, topbar 191, chat 272, finanzen 1559, spenden 472, app 2459, imkerei 2274). Kein wackliger Test aufgetreten, keine Wiederholung nötig.
- `./scripts/browsercheck --module beitraege` – Exit 0, Ordner `.cache/browsercheck/20261204T123339Z`, Summe 60/60 grün (15 Abläufe × 360 px/Desktop × hell/dunkel), Tests: 64 bestanden, Selbsttest erkannt, Hinweise: axe ungeprüft 26 (kein Fehler). Neue Fotos: `screenshots/beitraege/ruecklastschrift/{mobile,desktop}-{hell,dunkel}/rucklastschrift/02-rucklastschrift-gebuhr-mit-mitgliederauswahl.png` (360 px: Dialog mit Gebühr 3,50, Häkchen, Auswahl „Mia Quitte“/„Ida Apfel“). `core/cmd/vos-testcore` nicht geändert, daher kein Lauf für spenden/finanzen.
- Die Auswahl steht in der Reihenfolge der Pseudonyme (wie vom Server), nicht alphabetisch nach Namen – wie bisher bei den Zahlern.
