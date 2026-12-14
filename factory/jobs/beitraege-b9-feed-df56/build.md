## Runde 1
Status: FERTIG
Commits: bb7ec446 beitraege: offer the cash book a ledger feed (B9-i)
Geändert:
- `modules/beitraege/internal/store/migrations/0009_ledger.sql`: `ledger_state`, `ledger_feed` (mit `msg_id`, `pmt_inf_id`, `end_to_end_id`, internen `src`, `retain_until`), Trigger gegen `UPDATE` und frühes `DELETE`, Indizes `payments_paid_on` (Tagessummen) und `charges_fee_type` (Gebührenposten `rf:<Posten>`).
- `modules/beitraege/internal/store/ledger.go`: neu – Arten an einer Stelle (`ledgerKinds`, Konstanten `kindCollection` … `kindRefund`), Körnung an einer Stelle (`ledgerFactsOf` + Schlüssel der Ereignisse, `paymentKey`), `updateLedger` (feste Einzelbuchungen nur `rev` 1; Tagessummen mit Revision, `reverses` bei 0 und nach `rev` 1000), `ensureLedger`, `Ledger`, `LedgerIDs`, `PurgeLedger`, `feedPayment`.
- `store/collections.go` (`SetCollectionState` → Eintrag beim Wechsel nach `BOOKED`, nach dem `UPDATE` in derselben Transaktion), `store/returns.go` (`ReturnItem`: Rücklastschrift und ggf. Gebühr), `store/charges.go` (`CreatePayment`, `Refund`), `store/restore.go` (`AckRestore` setzt neue `epoch`), `store/store.go` (`ensureLedger` in `Open`).
- `internal/api/ledger.go` (neu, Muster S7; 503 über `Store.Restore().Locked`), `api/server.go` (Routen hinter `s.Calls.Wrap`, Store-Interface), `api/records.go` (`ledger_feed`, Rechtsgrundlage § 63 Abs. 3/§ 147 AO).
- `cmd/beitraege/main.go`: `PurgeLedger` im täglichen Lauf, Log nur Anzahl.
- `module.json`: Version 2026.11.22, `provides.ledger` mit sechs Arten, alle `personal: true`.
- Doku: README (Abschnitt „Feed für die Vereinskasse (B9-i)“ mit Mindest-Kernversion K-F3, Anschluss, Release-Satz), `docs/datenschutz/beitraege.md` (Zeile `ledger_feed` + Absatz mit den drei Wegen), Hilfe de/en `beitraege-abrechnung.md` neuer Abschnitt `{#vereinskasse}`.
- Tests: `store/ledger_test.go` (neu), `api/ledger_test.go` (neu), `api/vos_test.go` (`ledgerDocumented`), `store/store_test.go` (19 Tabellen), `cmd/beitraege/main_test.go`.

Prüfungen: `./scripts/check` auf dem committeten Stand – grün („✓ all checks passed“, `# pass 80`, `# fail 0`, `# skipped 0`, Manifest-Prüfung `✓ modules/beitraege/module.json`, Oberfläche beitraege 499 Tests grün). `./scripts/browsercheck --module beitraege` auf demselben Stand – Exit 0, 52/52 Zellen grün (13 Abläufe × 4 Projekte), 56 Tests bestanden, Selbsttest erkannt, Ordner `.cache/browsercheck/20261130T125853Z`; die Oberfläche ist unverändert.

Review-Punkte: – (Runde 1)

Abdeckung der AK:
1. `TestManifestLedger` (api), `vos module validate` in `./scripts/check`.
2. `TestMigration0009`: Datenbank wird mit Daten auf Stand 0008 zurückgesetzt (Feed, Index, Zeile 9 entfernt), dann Start; `UPDATE`/frühes `DELETE` scheitern.
3. `TestLedgerConformance` (api): `conformtest.Ledger` mit `Raw`, `Issuer`, `Kid` für 2026 und 2027; Daten: Lauf, Rücklastschrift mit Gebühr, Tagessumme mit Revision, Erstattung, Gebührenersatz, alle sechs Arten.
4. `TestLedgerCollection`, `TestLedgerScenario` (DISCARDED/REJECTED/SUBMITTED/CREATED schreiben nichts; gescheiterte Buchung kein Eintrag; Betrag = `total_cents` = `bookedCents`, `msg_id` = `pmt_inf_id`).
5. `TestLedgerReturn` (Korrektur + Storno der Gebühr ändern `head` nicht; Neuaufbau nimmt die ursprüngliche Gebühr).
6. `TestLedgerDayTotals` (Tabelle), `TestLedgerFullID`, `TestLedgerZero`.
7. `TestLedgerProperty` (3 Seeds × 160 Schritte: Läufe gebucht/abgelehnt/verworfen, Rücklastschriften mit/ohne Gebühr, Zahlungen inkl. auf Gebührenposten, Erstattungen, Verrechnungen, Zeit) gegen unabhängige Summen aus `collections`/`payments`/`charges`; danach Neuaufbau = laufende Fortschreibung. 25-mal wiederholt stabil.
8. `TestLedgerNoIdentifiers` (Body gegen Pseudonyme, Posten-/Zahlungs-/Lauf-/Einzugsposten-/Mandats-IDs, Referenzen, Kontoinhaber, `"iban_last4"`, Beitragsart, `"Abteilung"`, `AM04`, Notiz, `rf:`; SEPA-Kennungen nur in `bank_ref`, genau 3 Einträge mit `bank_ref`).
9. `TestMigration0009`, `TestLedgerStartInterrupted`, `TestLedgerStartLarge` (3000 Zahlungen).
10. `TestLedgerRestore` (api), `TestAckRestoreEpoch` (store).
11. `TestLedgerPurge` (store), `TestLedgerEraseKeepsFeed` (api), `TestPurge` (cmd).
12. `TestRecordsDocumented` → `ledgerDocumented`: `/vos/records` de/en, Verarbeitungsverzeichnis, README, Hilfe de/en nennen „aufeinanderfolgenden …“, End-to-End-Kennung, „wenigen Lastschriften“, personenbezogene Daten.

Hinweise für Reviewer:
- Entscheidungen nach Empfehlung: (1a) ein Eintrag je Lauf, (2a) Rücklastschriften einzeln mit `end_to_end_id`. Ein Wechsel betrifft nur `ledgerKinds`, `ledgerFactsOf`, `ledgerText` und die Schlüssel in `SetCollectionState`/`ReturnItem`.
- Ersteinrichtung sortiert nach Tag, dann nach Reihenfolge der Arten; dadurch steht bei gleichem Tag `fees.payment` vor `fees.fee-recovery` (anders als die Reihenfolge der Ereignisse, für die Kasse ohne Belang).
- `fees.return-fee` liest die Gebühr als Posten `rf:<Einzugsposten>` mit `revision = 1` ohne Storno; `CancelCharge`/`CorrectCharge` rufen den Feed bewusst nicht auf.
- Ist ein Einzugsposten bei der Ersteinrichtung schon gelöscht (nur Daten älter als 8 Jahre), entfallen Rücklastschrift/Gebühr dazu; deren Schlüssel wären ohnehin fast abgelaufen.
- Neue Indizes in 0009 (`payments_paid_on`, `charges_fee_type`) für Fortschreibung und große Bestände, durch `TestLedgerIndexes` belegt.
- Keine Änderung an Kern, `sdk/`, anderen Modulen oder der Oberfläche; keine neue Abhängigkeit.
