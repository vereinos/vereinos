## Runde 1
Status: FERTIG
Commits:
- 6b2d13c0f spenden: keep random ids out of the amount check in TestMyLists
- 204897e5d browsercheck: read the core log before the container goes

Geändert:
- `modules/spenden/internal/api/mine_test.go` – Beträge feldweise geprüft, Restsuche ohne eigene Kennungen, Fall mit erzwungenen Kennungen, Antwort in der Fehlermeldung
- `scripts/browsercheck` – Log von vos-core wird im Vordergrund gelesen, bevor der Container geht (nur `--core`)
- `core/cmd/vos-testcore/browsercheck_test.go` – Docker-Attrappe schreibt bei `logs -f` verspätet und kennt entfernte Container; `core.log` wird vollständig verglichen

Prüfungen: `./scripts/check` – grün. Darin übersprungen: Web (kein `web/node_modules` im Worktree; keine Web-Datei geändert).

### TestMyLists: Ursache im Test
Die Suche nach „9900“ lief über den ganzen Antworttext samt sechs zufälligen UUIDs.

| Beleg | vorher | nachher |
|---|---|---|
| ohne Zwang | 12 von 5000 Läufen rot, alle `my holds "9900"` | 0 von 5000 rot |
| erzwungen (alle UUIDs enden auf 9900) | rot | grün, bleibt als Unterfall `ids with the amount` |

Nicht schwächer: `amount_cents` und `total_cents` aller Einträge werden exakt verglichen. „9900“ wird weiter im ganzen Rest der Antwort gesucht, nur die sechs erwarteten eigenen Kennungen sind herausgenommen.

Gegenproben (zurückgenommen), beide Unterfälle rot:
- zusätzliches Antwortfeld mit 9900: `my holds "9900"`
- Filter `ownDonor` offen, fremde Spenden sichtbar: `donations …`

### TestBrowsercheckCore: Ursache im Skript
Die Vermutung stimmt. `cleanup` beendete das `docker logs -f` im Hintergrund, bevor es geschrieben hatte. `core.log` war dann leer, auch im echten Betrieb, etwa bei „vos-core hat sich beendet (siehe core.log)“. Jetzt liest das Skript das Log im Vordergrund, einmal je Container und direkt vor dem Entfernen. Dafür läuft vos-core ohne `--rm`; `cleanup` entfernt ihn wie bisher. Keine Wartezeit dazu, die Warteschleife nach `docker stop` entfällt.

| Beleg | vorher | nachher |
|---|---|---|
| ohne Zwang, 72 Prozesse parallel | 6 von 2880 Läufen rot, alle `core stopped: core.log ""` | 0 von 2880 rot |
| erzwungen (`logs -f` schreibt 1 s später) | rot | grün, die Verzögerung bleibt in der Attrappe |

Strenger als vorher: `core.log` muss genau das geschwärzte Log aller Starts sein, nicht nur `code=<geschwärzt>` enthalten.

Gegenproben (zurückgenommen), alle rot: altes Skript; Schwärzung entfernt; Log des ersten Starts nicht gesichert; `--rm` wieder gesetzt.

Echter Lauf mit Docker: `./scripts/browsercheck --core --flow core/meine-daten` Exit 0. `core.log` enthält beide Starts geschwärzt, kein Container oder Volume `vos-bc-*` blieb übrig.

### Funde zufälliger Treffer
Dort ist nichts geändert. Alle ergeben falschen Alarm (rot), kein Fund verdeckt einen Fehler. Häufigkeiten sind gerechnet, „~“ heißt: Zahl der Kennungen geschätzt. Zusammen etwa 1 von 400 vollen Testläufen. Die ersten vier habe ich mit je 4000 Läufen nachgemessen.

Zufall in Nr. 1–15: UUIDs (hex).

| Nr. | Datei:Zeile, Test | Bedingung | Häufigkeit je Lauf |
|---|---|---|---|
| 1 | `modules/spenden/internal/api/vos_test.go:91`, TestAccountExportErase | Export enthält nicht „5000“, „09111“ | 7,2e-4; gemessen 4/4000 |
| 2 | `modules/beitraege/internal/api/mandates_test.go:546`, TestMandateAccount | Export enthält nicht „3000“ | 6,9e-4; gemessen 3/4000 |
| 3 | `modules/finanzen/internal/api/entries_test.go:469`, TestEntriesAuditAndLogs | `object_id LIKE '%2026-%'` ist 0 | ~3,7e-4; gemessen 1/4000 |
| 4 | `core/internal/members/fields_test.go:452`, TestBirthDateRight | Mitgliederliste enthält nicht „1965“ | 2,3e-4; gemessen 1/4000 |
| 5 | `modules/finanzen/internal/api/closing_test.go:296`, TestClosingExportErase | Export enthält nicht „30000“ | ~1,4e-4 |
| 6 | `modules/finanzen/internal/api/inboxdecide_test.go:427`, TestInboxBookAPI | `object_id LIKE '%12345%'` ist 0 | ~1,1e-4 |
| 7 | `modules/spenden/internal/api/ledger_test.go:123`, TestLedgerNoIdentifiers | Antwort enthält nicht „09111“ | ~9e-5 |
| 8 | `modules/spenden/internal/store/donors_test.go:341`, TestAddressSealed | Datenbankdatei enthält nicht „09111“ | ~7e-5 |
| 9 | `modules/spenden/internal/api/s2b_test.go:221`, TestRun | Vorschau enthält nicht „09111“ | 4,6e-5 |
| 10 | `modules/spenden/internal/api/imports_test.go:277`, TestImportMatch | Vorschau enthält nicht „09113“ | 2,3e-5 |
| 11 | `modules/finanzen/internal/daily/remind_test.go:295`, TestCountReminderRecipients | Schlüssel und Texte enthalten nicht „10000“ | 1,1e-5 |
| 12 | `modules/finanzen/internal/api/budgets_test.go:574`, TestBudgetAuditAndLogs | Protokoll enthält nicht „4711230“, „1200000“, „9876543“ | ~2e-6 |
| 13 | `modules/finanzen/internal/api/reserves_test.go:385`, TestReserveAuditAndLogs | Protokoll enthält nicht „4711230“, „9876543“ | ~1,3e-6 |
| 14 | `modules/spenden/internal/api/mine_test.go`, TestMyInKind (Zeile 422 vor diesem Job) | Antwort enthält nicht „200000“ | 1,2e-6 |
| 15 | `budgets_test.go:600`, TestBudgetExportErase; `reserves_test.go:416`, TestReserveExportErase (beide `modules/finanzen/internal/api`) | Export enthält nicht „4711230“ | ~1e-7 bis 3e-7 |
| 16 | `core/internal/auth/factors_test.go:151, 244, 295, 323–349, 384` | „falscher“ TOTP-Code ist zufällig gültig (Zufalls-Secret, 6 Ziffern) | zusammen ~3e-5 |
| 17 | `web/e2e/flows/core/backup.spec.ts:96` (Web, Playwright) | „0000“ gilt als falsches Ende eines neuen age-Schlüssels (Bech32) | 9,5e-7 je Projekt |
| 18 | `modules/beitraege/internal/api/ledger_test.go:161`, ebenso „DEBIT“ im Test von Nr. 7 | Antwort enthält nicht „DEBIT“, „RETURN“, „OFFSET“ (Epoche aus `rand.Text`) | je ~7e-7 |
| 19 | `core/internal/ingress/address_test.go:43`, TestRandomSuffixDistinct | 1000 Zufallsendungen sind alle verschieden | 5,9e-7 |

Verwandt, aber keine Kennungen (Häufigkeit nicht geschätzt): In Beiträge und Spenden steht `duration_ms` im geprüften Log. Rot bei genau passender Dauer: `modules/beitraege/internal/api/returns_test.go:188` („350“), `modules/beitraege/internal/api/vos_test.go:223` („4321“), `modules/spenden/internal/api/imports_test.go:677` („7654“). Kleines Zeitfenster zwischen Portprüfung und Nutzung: `core/cmd/vos-core/backchannel_tcp_test.go:31`, `core/internal/supervisor/relay_tcp_integration_test.go:175`.

Abdeckung: alle Go-Tests und Web-Tests (`web/*`, `modules/*/web`) per Mustersuche, Treffer im Code gelesen; nicht jede Testzeile einzeln. In den Web-Unit-Tests kein Fund (feste Testdaten).

Review-Punkte: keine (Runde 1)

Hinweise für Reviewer:
- `scripts/browsercheck` ohne `--core` liest `testcore.log` und `module.log` weiter mit `docker logs -f` im Hintergrund und kann sie aus demselben Grund verlieren. Kein Test prüft diese Dateien; nicht im Auftrag, daher nicht geändert.
- Wird das Skript hart beendet (SIGKILL), bleibt jetzt auch ein schon beendeter vos-core-Container liegen; ein laufender blieb schon bisher.
- `amountInIDs` tauscht `crypto/rand.Reader` für die Dauer des Unterfalls; im API-Paket der Spenden läuft kein Test parallel.
- Kein Merge vor dem Ja des Maintainers (Spec, Punkt 4).
