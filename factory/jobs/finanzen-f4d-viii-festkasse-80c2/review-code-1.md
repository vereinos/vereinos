# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (selbst gelaufen, ein Durchgang, alles grün, `# skipped 0`)

Belege je AK (Code und Test):
1. Migration `0020_approvals_cash_box.sql`: CHECKs, Indizes und Trigger wie 0018, neue CASE-Zweige. Der CHECK für `OPEN_CASH_BOX` entspricht dem von `accounts.code`. Belegt durch `TestMigrateToApprovalsCashBox` (alte Aktionen und Zustände, Fehlfälle) und `TestSchema`. Tests und Texte hängen nicht an der Nummer; die Migration wird über `*_approvals_cash_box.sql` gefunden. Nur README und Doku nennen 0021, das stimmt nach der Umbenennung.
2. Beide Routen rufen zuerst die Sofort-Aktion auf. Bei `four_eyes = 0` läuft alles wie bisher, die alten Festkasse-Tests sind unverändert.
3. `RequestOpenFestkasse` macht einen Probelauf in `SAVEPOINT dry_run` und rollt ihn zurück. Die Fehler sind dieselben, danach folgt `insertApproval`. Belegt durch `TestApprovalOpenCashBox` und `TestApprovalOpenCashBoxRefused`, darin Belegnummer und Zustand vorher und nachher.
4. Der Zweig `ActionOpenCashBox` in `ConfirmApproval` läuft als anfragende Person. Belegt durch `TestApprovalOpenCashBox` und `TestApprovalOpenCashBoxChanged` (`code_exists`, `cash_negative`, Freigabe bleibt PENDING).
5. `RequestCloseCashBox` nutzt `checkClosing` mit denselben Fehlern. `count_id` und `amount_cents` stehen in der Payload. Belegt durch `TestApprovalCloseCashBox` und `...Refused`.
6. Der Prüfwert (`cashBoxState`) wird vor `closeCashBox` verglichen, `checkClosing` läuft danach erneut. Belegt durch `TestApprovalCloseCashBoxChanged` (Tabelle mit `cash_box_changed`, `count_stale` und `target_counted`; Zustand unverändert, PENDING).
7. `mayDecide` mit Gruppen und `may_decide.json` (16 neue Fälle, von Go und `rights.test.ts` gelesen). `approvalVisible` hat einen Tabellentest in `api/cashboxapproval_test.go`. `same_person`, `payload_mismatch`, `expired` und `approval_closed` sind für beide Aktionen getestet. Ein Wettlauf ist es nur zufällig, siehe Befund 1.
8. Die Texte nennen nur das Kürzel. Der Marker-Test in `approvalnotify_test.go` und `approvalnotice_test.go` deckt beide Aktionen ab. Der Rückfall auf den allgemeinen Text greift, wenn das Kürzel nicht zum Muster passt. `records.go` ist angepasst.
9. vitest `festkasse-approval.test.tsx`, `approvals.test.tsx`, `rights.test.ts` sowie i18n und Farben laufen im grünen Check.
10. E2E „Festkasse mit Freigabe“ liegt vor. Der Builder berichtet `browsercheck` mit Exit 0 (92/92). Ich habe ihn nicht selbst wiederholt.

## Befunde
1. [mittel] modules/finanzen/internal/store/cashboxapproval_test.go:~640-684 (`TestApprovalCashBoxDecided`, Wettlaufteil) – Die Schleife über beide Aktionen hat ein `return`, sobald ein Durchgang `CONFIRMED` ergibt. Bestätigen gegen Zurückziehen geht je nach Zeitpunkt beliebig aus. Ist das beim ersten Durchgang (`OPEN_CASH_BOX`/withdraw) ein Bestätigen, endet der Test, ohne `CLOSE_CASH_BOX` oder „zwei Bestätigungen“ je gesehen zu haben. Das Ergebnis hängt also vom Zufall ab, und die geforderte Absicherung für beide Aktionen ist nicht belegt. → Das `return` entfernen und je Durchgang ein frisches Kürzel (`F9`, `F8`, …) bzw. eine frische Kasse nehmen. Oder besser deterministisch prüfen: beide Teilnehmer an einem Startsignal (`chan struct{}`) loslassen und wiederholen. Mit `ok == 1` als Invariante in jedem Durchgang bleibt der Test unabhängig vom Sieger.
2. [niedrig] web/e2e/flows/finanzen-vorjahr/freigaben.spec.ts, Schritt 5 (`const closeIt = …`) – falsch eingerückt (10 statt 8 Leerzeichen). → Einrücken.
3. [niedrig] store/approvals.go `ConfirmApproval`, Zweig `ActionCloseCashBox` – `cashBoxState` läuft vor `checkClosing`. Ist die Kasse inzwischen inaktiv oder das Jahr abgeschlossen, kommt zuerst der Prüfwertfehler oder ein `preview`-Fehler statt `account_inactive`/`year_closed`. Beides sind saubere 409, das Verhalten ist zulässig. → Nur in einem Satz im Kommentar festhalten, keine Änderung nötig.

Bewertungen zu den Schwerpunkten:
- **Probelauf:** sauber. `dryRun` rollt immer zurück (`ROLLBACK TO` und `RELEASE`, Fehler des Probelaufs bleiben erhalten). Alle Zähler liegen in der DB, es bleibt nichts im Speicher.
- **`festkasse.go`:** `CloseCashBox` validiert Tag und Ziel jetzt innerhalb der Transaktion. Das ändert die Fehlerreihenfolge nicht, die alten Tests sind grün.
- **i18n-Unterkontexte:** `approvalOpenBox` und `approvalCloseBox` mit Rückfall auf `approval` (`APPROVAL_CONTEXTS`) sind genauso gebaut wie `approvalOff` und `approvalClose`, also sauber und nicht fehleranfällig. Fehlt einem Code der eigene Text, greift der Rückfall, und ein Test prüft, dass keiner „Storno“ nennt.
- **E2E:**
  - `vos.expectAnswer(path, 409)` ist ein vorhandener Mechanismus (`beitraege/saetze`, `spenden/bestaetigung`, `kern-update`) und hier richtig vor dem Klick gesetzt.
  - Es gibt kein `route.fetch`.
  - `test.setTimeout(240_000)` ist kein angehobenes Limit für eine bestehende Datei: `haushalt.spec.ts` nutzt denselben Wert, `pruefung.spec.ts` und `uebertrag.spec.ts` bis 300 s. Der Ablauf hat sechs Schritte mit vier Anmeldungen.
  - Die Reihenfolge der Sperren (`finanzen-vorjahr-y1`, dann `FOUR_EYES`) ist richtig.
- **Ältere Unschärfe „Freigaben mit zweiter Person“:** Sie schaltet Vier-Augen ohne `finanzen-vorjahr-y1` ein. Ein anderer Ablauf, der unter dieser Sperre Jahresabschluss, Festkasse oder Storno prüft, könnte ein 202 statt der Direktwirkung sehen. Das ist ein latent wackliger Test, aber nicht Teil dieses Jobs und in beiden Läufen nicht aufgetreten. Er sollte als eigener Backlog-Punkt behoben werden, am einfachsten indem derselbe Test dieselbe Sperrreihenfolge nimmt. Kein Befund für diesen Job.
- **Neues Feld `cash_box`:** `omitempty`, gelesen aus `accounts.code`. Das Kürzel ist ein Vereinsdatum und kein Personenbezug. Die Karte und die Benachrichtigung nutzen es.
- **Hilfe:** je ≤ 60 Zeilen (48/48 und 36/36).

Merge-Konflikte (`git merge-tree` gegen die jetzigen Stände):
- gegen main (F8-ii): `docs/finanzen-verfahren.md`, `modules/finanzen/README.md`, `module.json` (Version und Verzeichnis, rein textlich). Code, `server.go`, `records.go` und `store_test.go` mergen automatisch.
- gegen F6-iii (`b8c5`): dieselben drei Dateien. `locales`, `types.ts`, `fake-server.ts`, `api.ts` und `server.go` mergen automatisch. Es bringt keine Migration mit.
- gegen F8-iii (`6d63`): dieselben drei Dateien, sonst automatisch.
- Migrationsnummer: main hat jetzt `0019_ledger_inbox.sql` und `0020_ledger_inbox_decisions.sql`. Diese Migration muss beim Merge `0021` werden. Wer sie umbenennt, sollte danach `TestSchema` und die Migrationstests neu laufen lassen. Mergt F6-iii vorher und bringt dort doch eine Migration mit, wird es 0022.
- Die Versionsnummer 2026.11.55 muss beim Rebase zur Reihenfolge der Merges passen.

Urteil: ÄNDERUNGEN
