## Runde 1
Status: FERTIG
Commits: d5152210 spenden: day totals of money donations as ledger feed (S7-i)
Geändert:
- `modules/spenden/internal/store/migrations/0009_ledger.sql` – `ledger_state` (epoch) und `ledger_feed` mit internen Spalten `method`, `earmarked`, `retain_until`; Trigger `ledger_feed_immutable` (kein UPDATE) und `ledger_feed_retained` (DELETE erst nach Fristende); keine CHECK-Liste der Arten, damit Option (b) ohne Tabellenumbau geht.
- `modules/spenden/internal/store/ledger.go` (neu) – Arten an einer Stelle (`ledgerKinds`, nur `MONEY`), feste deutsche Texte, Fortschreiben je Schlüssel (`updateLedger`), Ersteinrichtung (`ensureLedger`, eine Transaktion), Lesen (`Ledger`, `LedgerIDs` je in einer Anweisung mit epoch/head), `PurgeLedger`.
- `store/donations.go` – `addDonationsTx` (Erfassung und Import) und `CancelDonation` schreiben den Feed in ihrer Transaktion; Storno nimmt die Uhr einmal (`created_at` und Rückzahlungstag gleich).
- `store/store.go` – `Open` ruft `ensureLedger` nach den Migrationen.
- `store/restore.go` – `AckRestore` setzt in seiner Transaktion eine neue epoch.
- `retention/retention.go` – `LedgerRetainUntil` (31.12. + 8 Jahre).
- `daily/daily.go` – `PurgeLedger` im täglichen Lauf, im Log nur die Anzahl.
- `api/ledger.go` (neu), `api/server.go` – `GET /vos/ledger`, `GET /vos/ledger/ids` hinter `CallGuard`; Parameter streng (nur Ziffern, genau ein Wert), `503 unavailable` bei unbestätigter Wiederherstellung.
- `api/records.go` – Eintrag `ledger_feed` (lit. c mit § 63 Abs. 3 AO, Empfänger `internal`, `core`).
- `module.json` – `provides.ledger` mit vier Arten, alle `personal: true`; Version 2026.11.18.
- `README.md`, `docs/datenschutz/spenden.md`, `docs/hilfe/{de,en}/spenden.md` – Feed, Mindest-Kernversion (erstes Release mit K-F3, nach 2026.11.14), Anschluss in der Kasse, Datenschutz; Hilfe als Absatz „Vereinskasse“ im Abschnitt Zuwendungen (die Seite darf höchstens 60 Zeilen haben).
- Tests: `store/ledger_test.go` (neu), `api/ledger_test.go` (neu), `daily/daily_test.go`, `store/store_test.go` (Schema 9, 17 Tabellen), `store/receiptmail_test.go` (Migrationstest 0008 lässt jetzt alle ab 0008 weg), `api/vos_test.go` (Speicher `ledger_feed` im Verzeichnis).
Prüfungen: `./scripts/check` – grün („# skipped 0“, „✓ all checks passed“, `✓ modules/spenden/module.json`, spenden-Vitest 456/456). Ein erster Lauf scheiterte an zwei Zeitüberschreitungen in finanzen-/app-Vitests (Last 98 durch parallele Fabrik-Jobs, Oberfläche unverändert); der Lauf bei normaler Last war grün. `./scripts/browsercheck --module spenden` – Exit 0, 44/44 grün, 48 Tests bestanden.
Review-Punkte: – (Runde 1)
Akzeptanzkriterien → Tests:
- AK1 `TestManifestLedger` (module.json = `store.LedgerKinds`), Manifestprüfung in `scripts/check`.
- AK2 `TestMigration0009` (0008 mit Daten, UPDATE/DELETE scheitern).
- AK3 `TestLedgerConformance` (`conformtest.Ledger` mit Raw/Issuer/Kid für 2025 und 2026; Revision, reverses, Rückzahlung vorhanden).
- AK4 `TestLedgerRevisions`; AK5 `TestLedgerReturned` (23:30 UTC → Folgetag Berlin); AK6 `TestLedgerImport`.
- AK7 `TestLedgerProperty` (4 Seeds × 150 Schritte mit Erfassen, Import auch scheiternd, Sachspenden, Storno aller Gründe, Uhr über Mitternacht; Erwartung unabhängig aus `Donations` berechnet).
- AK8 `TestLedgerNoIdentifiers` (Spender-IDs, Pseudonym, Namen, Anschrift, Zweck, Spenden- und Storno-IDs, Konto, Zahlart-Schlüssel; CASH nur in `account_hint`).
- AK9 `TestMigration0009`, `TestLedgerStartInterrupted` (Abbruch nach 2 Einträgen, nichts bleibt; zweiter/dritter Start), Ende von `TestLedgerProperty` (Neuaufbau aus denselben Spenden = laufende Fortschreibung).
- AK10 `TestLedgerRestore`, `TestAckRestoreEpoch`; AK11 `TestLedgerPurge`, `TestLedgerEraseKeepsFeed`, `daily.TestPurgeImports`; AK12 `TestRecordsDocumented`.
Hinweise für Reviewer:
- **rev 1000:** Die Spec sagt nur „neue id“. Ohne Storno der alten id würde die Kasse beide buchen; deshalb schreibt der Bau in diesem (praktisch unerreichbaren) Fall einen `reverses`-Eintrag der alten id und eine neue id mit `rev` 1 – also zwei Einträge in einer Transaktion (`TestLedgerFullID`). Sonst gilt höchstens ein neuer Eintrag je Schlüssel und Transaktion.
- **Abgelaufene Schlüssel:** Für einen Tag, dessen Feed-Frist schon vorbei ist, schreibt `updateLedger` nichts (auch nicht bei der Ersteinrichtung), damit eine Spende mit verlängerter Frist nach dem Löschen ihres Feed-Eintrags keine neue id ohne Vorgänger erzeugt.
- **Storno-Eintrag (`reverses`):** gleiche Art, umgekehrte Richtung, gleiche Hinweise, Text mit „Storno: “. Rückzahlungstext nennt zusätzlich „frei/zweckgebunden“ („Rückzahlung Geldspenden, Lastschrift, frei (1)“).
- **Ersteinrichtung scheitert** → `Open` scheitert (wie eine Migration), der nächste Start versucht es neu.
- **Version:** 2026.11.18 auf Ansage des Auftraggebers statt `2026.12.x` der Spec.
- **Konsistenz:** `head`, `epoch` und Seite kommen aus einer SQL-Anweisung (ein Lese-Snapshot), damit kein Eintrag über `head` liegt.
- **R9 (Finanzen):** Option (a) gebaut; vor dem Merge muss ein Mensch R9 prüfen. Option (b) wäre je Art eine Zeile in `ledgerKinds` plus Manifest (Spalte `kind` hat bewusst keine Liste im CHECK).
- Der Worktree hat jetzt `web/node_modules` (`pnpm install --frozen-lockfile`, nicht in Git), sonst hätte `scripts/check` die Oberfläche übersprungen.

## Runde 2
Status: FERTIG
Commits: 3b0e5ea6 spenden: state what ledger revisions reveal, plainer feed texts
Geändert:
- `modules/spenden/internal/api/records.go` – `ledger_feed`-Kategorien de/en berichtigt: Summe und Anzahl mit jeder Änderung als neue Revision; aus aufeinanderfolgenden Revisionen eines Tages ergeben sich die Beträge einzeln erfasster und stornierter Spenden, nicht Namen/Spender/Zweck; daher pseudonyme personenbezogene Daten. „frei“ → „ohne Zweckbindung“.
- `docs/datenschutz/spenden.md` – Zeile `ledger_feed` ebenso (mit Rechenbeispiel 50/70/170 € → 50, 20, 100 €); Satz „weil er keinen Personenbezug speichert“ (Export/Erase) ersetzt durch die zutreffende Begründung (kein Eintrag nennt Person oder Zuwendung, Zuordnung nur mit den Spenden im Modul).
- `modules/spenden/README.md` – dieselbe Berichtigung; Artnamen und Textbeispiele neu; Hinweis, dass der Text beim Fortschreiben nicht verglichen wird.
- `docs/hilfe/{de,en}/spenden.md` – eigener Abschnitt „Vereinskasse“/„Cash book“ (`#vereinskasse`) mit fünf Punkten (Wozu, Was die Kasse sieht, Storno, Anschließen, Wiederherstellung); „Was die Kasse sieht“ nennt die Ableitbarkeit einzelner Beträge mit Beispiel. Platz durch Zusammenlegen von Absätzen in Bescheide, Spender und Import (Aussagen unverändert); beide Seiten 60 Zeilen.
- `modules/spenden/internal/store/ledger.go`, `module.json` – Artnamen „Geldspenden (ohne Zweckbindung)“, „Rückzahlung Geldspenden (ohne Zweckbindung)“ (en unverändert „unrestricted“/„earmarked“); Feed-Text „Geldspenden, Überweisung, ohne Zweckbindung, 3 Spenden“ bzw. „…, 1 Spende“; Kommentare zu Text und Personenbezug.
- `migrations/0009_ledger.sql` – Teilindex `donations_returned_at ON donations (created_at) WHERE cancel_reason = 'RETURNED'` (Code-Befund 1; 0009 ist noch nicht ausgeliefert).
- Tests: `store/ledger_test.go` – Texte nachgezogen; neu `TestLedgerText` (Tabelle, Singular/Plural, Storno, Rückzahlung), `TestLedgerTextChange` (Eintrag mit altem Text „frei (2)“ als letzte Revision: Neustart und `updateLedger` über alle Schlüssel schreiben nichts), `TestLedgerRefundIndex` (Abfrageplan nutzt den Index). `api/vos_test.go` – `TestRecordsDocumented` ruft `ledgerDocumented`: `/vos/records`, Verarbeitungsverzeichnis, README und Hilfe de/en müssen die Revisionsaussage enthalten und dürfen die alten Falschaussagen („keine einzelne Zuwendung“, „einzelne Zuwendungen“, „Namen, einzelne Spenden“, „no single donation“, „single donations“, „keinen Personenbezug speichert“) nicht enthalten.
Prüfungen: `./scripts/check` – grün („# skipped 0“, „✓ all checks passed“, `✓ modules/spenden/module.json`, spenden-Vitest 456/456). `./scripts/browsercheck --module spenden` – Exit 0, 44/44 grün, 48 Tests bestanden (Oberfläche unverändert).
Review-Punkte:
- Security 1 (mittel): behoben an allen genannten Stellen plus Verarbeitungsverzeichnis Zeile „Feed für die Vereinskasse“ (Export/Erase-Begründung); Prüfsatz in `TestRecordsDocumented`. Revisionsmodell unverändert.
- UX 1 / Code 3 (Hilfe-Absatz): behoben, eigener Abschnitt mit Gliederung.
- UX 2 (konkrete Version statt „erstes Release nach 2026.11.14“): nicht übernommen – die Kernversion mit K-F3 steht noch nicht fest; bei Release ersetzen (Hilfe de/en, README).
- UX 3 (deutsche Feed-Texte in en): hingenommen wie vom Review vorgeschlagen; die en-Hilfe übersetzt das Beispiel jetzt in Klammern.
- UX 4, UX 5: behoben („ohne Zweckbindung“, „3 Spenden“/„1 Spende“ in Feed-Text und Artnamen).
- Code 1 (Index): behoben (Teilindex in 0009, Test auf Abfrageplan).
- Code 2: keine Änderung (Review sagt selbst „keine Änderung nötig“).
Hinweise für Reviewer:
- Textänderung ohne neue Revision: `updateLedger` vergleicht nur Summe und Anzahl; `TestLedgerTextChange` hält das fest. Es gibt noch keinen ausgelieferten Bestand.
- Längster Text („Storno: Rückzahlung Geldspenden, Bareinzahlung bei der Bank, ohne Zweckbindung, 1000000 Spenden“) bleibt unter dem CHECK von 140 Zeichen.
- Version bleibt spenden 2026.11.18; R9 Option (a), Kern und `sdk/` unverändert.
