# Code-Review Runde 1
Prüfungen: ./scripts/check – grün
## Befunde
1. [niedrig] core/internal/modules/jobs.go (catalogLedger) – `*w.Personal` setzt voraus, dass `ValidLedgerKinds` vorher lief (Pointer nie nil). Das gilt im einzigen Aufrufer (Prüfung im switch davor, `problem=ledger` verwirft den Eintrag), ist aber implizit; der Kommentar nennt es bereits. → Kein Handlungsbedarf, optional `w.Personal != nil &&` wie im Supervisor.
2. [niedrig] web/app/src/lib/modules.ts (`ledgerChanges`) – Arten, die wegfallen oder aufhören personenbezogen zu sein, werden bewusst nicht genannt (Kommentar erklärt es; `consent` enthält `provides` trotzdem). → Passt zur Spec, nur zur Kenntnis.
## Bewertung
- Gemeinsamer Code: `validateLedgerKinds` wird von `validateLedger` und `ValidLedgerKinds` genutzt; `TestValidLedgerKinds` läuft über dieselbe Tabelle `ledgerCases`, leere Liste = kein Ledger ist begründet.
- Supervisor: `ledgerKinds` und `CatalogPrevious.Ledger` nie `null` (auch bei unlesbarem Manifest); Tests zu `consent_required` ergänzt.
- Kern: Lesen, Prüfen (`problem=ledger`, auch für `previous`), fehlendes Feld → `[]` in `catalogLedger`/`ledgerJSON`; Reihenfolge der Arten bleibt erhalten.
- Oberfläche: `toLedger` validiert streng, älterer Kern → `[]`; Namen nur als Text; Einbindung in beide Dialoge; vitest-Datei und E2E mit `page.route` decken Hinzufügen und Update (neu, neu personenbezogen, unverändert nicht genannt) ab.
- `scripts/check` prüft gofmt jetzt auch über `sdk`; läuft grün. `ledgerfwd`-Test HEAD ohne Rückweg prüft 404, keine Aufrufe, kein Audit. Paketkommentar umgestellt.
- Hilfe de/en bleibt bei je 60 Zeilen.
Urteil: OK
